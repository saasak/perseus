package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPolicyDeadlineAndRevocation(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signed := func(v any) string {
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		msg := raw.EncodeToString(b)
		return msg + "." + raw.EncodeToString(ed25519.Sign(priv, []byte(msg)))
	}
	var cache policyCache
	r := httptest.NewRequest("GET", "/", nil)
	r.Host = "APP.test.:443"
	check := func(now int64, user string, local bool) {
		t.Helper()
		if got, ok := cache.authorize(r, now); got != user || ok != local {
			t.Fatalf("got %q %v, expected %q %v", got, ok, user, local)
		}
	}
	check(1000, "", false)
	p := policy{Origin: "https://iam.test", Issued: 1000, Expires: 31000, Protected: map[string][]string{}, Sessions: []string{"abc"}}
	initial := signed(p)
	if !cache.install(pub, initial, 1000) {
		t.Fatal("first load")
	}
	check(1000, "", true)
	r.RequestURI = "/?__pk_code=old"
	check(1000, "", false)
	r.RequestURI = "/"
	p.Issued++
	p.Expires++
	p.Protected["app.test"] = []string{"user"}
	if !cache.install(pub, signed(p), 1001) || cache.install(pub, initial, 1001) {
		t.Fatal("rollback")
	}
	check(1001, "", false)
	token := signed(access{"app.test", "user", "abc", 90000})
	r.AddCookie(&http.Cookie{Name: "__Host-pk-access", Value: token + "A"})
	check(1010, "", false)
	r.Header.Del("Cookie")
	r.AddCookie(&http.Cookie{Name: "__Host-pk-access", Value: token})
	check(1100, "user", true)
	check(p.Expires, "", false)
	p.Issued++
	p.Expires++
	p.Sessions = []string{}
	if !cache.install(pub, signed(p), 1101) {
		t.Fatal("revocation")
	}
	check(1101, "", false)
}
func TestLatencyNearestRank(t *testing.T) {
	var s samples
	for i := range 100 {
		s.ns[i] = int64(i + 1)
	}
	s.count = 100
	stats := s.summary()
	if stats["p50_ns"] != int64(50) || stats["p95_ns"] != int64(95) || stats["mean_ns"] != 50.5 {
		t.Fatal(stats)
	}
}
