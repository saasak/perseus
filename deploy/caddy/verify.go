package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp/reverseproxy"
	"github.com/caddyserver/certmagic"
	"go.uber.org/zap"
)

func init() { caddy.RegisterModule(new(verifier)) }

const policyPath = "perseus/v1/policy"
const policyURL = "http://perseus-iam.internal:3000/policy"

type verifier struct {
	reverseproxy.Handler
	storage certmagic.Storage
	cache   policyCache
	cancel  context.CancelFunc
	done    chan struct{}
}

func (*verifier) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{ID: "http.handlers.perseus_verify", New: func() caddy.Module { return new(verifier) }}
}

func (v *verifier) Provision(ctx caddy.Context) error {
	if err := v.Handler.Provision(ctx); err != nil {
		return err
	}
	storage, err := iamStorage(ctx)
	if err != nil {
		return err
	}
	if err := v.attach(storage); err != nil {
		return err
	}
	run, cancel := context.WithCancel(ctx)
	v.cancel = cancel
	v.done = make(chan struct{})
	log := ctx.Logger()
	go func() {
		defer close(v.done)
		timer := time.NewTicker(5 * time.Second)
		defer timer.Stop()
		for {
			attempt, stop := context.WithTimeout(run, 4*time.Second)
			err := v.cache.refresh(attempt, storage, policyURL)
			stop()
			if err != nil && run.Err() == nil {
				log.Warn("Perseus policy refresh failed", zap.Error(err))
			}
			select {
			case <-run.Done():
				return
			case <-timer.C:
			}
		}
	}()
	return nil
}

func (v *verifier) Cleanup() error {
	v.detach()
	if v.cancel != nil {
		v.cancel()
		<-v.done
	}
	return v.Handler.Cleanup()
}

type policyCache struct{ active atomic.Pointer[policy] }
type policy struct {
	Origin          string
	Issued, Expires int64
	Protected       map[string][]string
	Sessions        []string
	Renewed         map[string]int64
	key             ed25519.PublicKey
}
type access struct {
	Host, Operator, Session string
	Expires                 int64
}

var raw = base64.RawURLEncoding.Strict()

func verify(key ed25519.PublicKey, encoded string, out any) bool {
	body, sig, ok := strings.Cut(encoded, ".")
	if !ok || len(key) != ed25519.PublicKeySize {
		return false
	}
	signature, err := raw.DecodeString(sig)
	if err != nil || !ed25519.Verify(key, []byte(body), signature) {
		return false
	}
	data, err := raw.DecodeString(body)
	return err == nil && json.Unmarshal(data, out) == nil
}

// Only the private IAM upstream can establish trust. A stale storage replica
// cannot introduce a new key, extend a deadline or roll back a newer policy.
func (c *policyCache) install(key ed25519.PublicKey, signed string, now int64) bool {
	p := &policy{key: key}
	if !verify(key, signed, p) || p.Protected == nil || p.Sessions == nil || p.Issued > now+1000 ||
		p.Expires <= now || p.Expires-p.Issued != 30000 || !strings.HasPrefix(p.Origin, "https://") {
		return false
	}
	if last := c.active.Load(); last != nil && (last.Origin != p.Origin || last.Issued >= p.Issued) {
		return false
	}
	c.active.Store(p)
	return true
}

var internalClient = &http.Client{
	Transport:     &http.Transport{MaxIdleConnsPerHost: 2, IdleConnTimeout: 15 * time.Second},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (c *policyCache) refresh(ctx context.Context, s certmagic.Storage, url string) error {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	resp, err := internalClient.Do(req)
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == 200 {
			var wire struct{ Key, Policy string }
			if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&wire); err != nil {
				return err
			}
			key, err := raw.DecodeString(wire.Key)
			if err != nil || !c.install(key, wire.Policy, time.Now().UnixMilli()) {
				return errors.New("invalid or obsolete IAM snapshot")
			}
			return s.Store(ctx, policyPath, []byte(wire.Policy))
		}
		err = errors.New("IAM policy: " + resp.Status)
	}
	if last := c.active.Load(); last != nil {
		if blob, e := s.Load(ctx, policyPath); e == nil {
			c.install(last.key, string(blob), time.Now().UnixMilli())
		}
	}
	return err
}

var validHost = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

func (c *policyCache) authorize(r *http.Request, now int64) (string, bool) {
	p := c.active.Load()
	if p == nil || now >= p.Expires || now < p.Issued-1000 || strings.HasPrefix(r.RequestURI, "/?__pk_code=") || strings.HasPrefix(r.RequestURI, "/_pk/callback?") {
		return "", false
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if len(host) > 253 || !validHost.MatchString(host) {
		return "", false
	}
	grants, protected := p.Protected[host]
	if !protected {
		return "", true
	}
	cookie, err := r.Cookie("__Host-pk-access")
	if err != nil || len(cookie.Value) > 4096 {
		return "", false
	}
	var t access
	if !verify(p.key, cookie.Value, &t) || t.Host != host || t.Operator == "" ||
		!slices.Contains(grants, t.Operator) || !slices.Contains(p.Sessions, t.Session) {
		return "", false
	}
	if t.Expires <= now {
		hash := sha256.Sum256([]byte(cookie.Value))
		if p.Renewed[hex.EncodeToString(hash[:])] <= now {
			return "", false
		}
	}
	return t.Operator, true
}

func (v *verifier) ServeHTTP(w http.ResponseWriter, r *http.Request, next caddyhttp.Handler) error {
	start := time.Now()
	operator, ok := v.cache.authorize(r, start.UnixMilli())
	if !ok {
		continued := false
		err := v.Handler.ServeHTTP(w, r, caddyhttp.HandlerFunc(func(w http.ResponseWriter, r *http.Request) error {
			continued = true
			fallback.observe(start)
			return next.ServeHTTP(w, r)
		}))
		if !continued {
			fallback.observe(start)
		}
		return err
	}
	r.Header.Del("X-Perseus-Operator")
	if operator != "" {
		r.Header.Set("X-Perseus-Operator", operator)
		protected.observe(start)
	} else {
		public.observe(start)
	}
	return next.ServeHTTP(w, r)
}
