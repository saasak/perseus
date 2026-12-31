package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Use the shipped manifest even when invoked outside the repository.
//
//go:embed iam.yaml
var iamManifest []byte

const registry = "ghcr.io/saasak/perseus-"

// Last pre-global stable images. Keep these independent of new install pins.
const legacyIAM = registry + "iam@sha256:db6e4efa1cbe2679f7f51424b5d53e1412625a1ef07c9e1d324468ed4de56290"
const legacyCaddy = registry + "caddy@sha256:d0642b9c5d35bf48a7530ad919636a790cf64d6413ce047015af13b4e36a30f2"

type installation struct {
	global         bool
	image, machine string
	ids            []string
}
type update struct {
	component, target string
	current           installation
}
type upgrader struct {
	path  string
	flags []string
}

func (u upgrader) command(args ...string) *exec.Cmd {
	c := exec.Command(u.path, append(slices.Clone(u.flags), args...)...)
	c.Stderr = os.Stderr
	c.Env = append(os.Environ(), "NO_COLOR=1")
	return c
}

// uc 0.22.0 inspect has no structured output. Only accept its known table
// shape and homogeneous, healthy deployments that we can roll back.
var containerID = regexp.MustCompile("^[0-9a-f]{12}$")
var oldLocal = regexp.MustCompile(`^v1/perseus-iam:[A-Za-z0-9_.-]+$`)

func parseInstallation(component string, raw string) (installation, error) {
	var current installation
	seen := map[string]bool{}
	table := false
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if !table {
			if len(fields) == 2 && fields[0] == "Mode:" {
				current.global = fields[1] == "global"
			}
			table = strings.Join(fields, " ") == "CONTAINER ID IMAGE CREATED STATUS IP ADDRESS MACHINE"
			continue
		}
		if len(fields) == 0 {
			continue
		}
		if len(fields) < 7 || !containerID.MatchString(fields[0]) || !slices.Contains(fields, "(healthy)") || !namePattern.MatchString(fields[len(fields)-1]) {
			return current, fmt.Errorf("%s inspection failed or container is unhealthy", component)
		}
		image := fields[1]
		published := strings.HasPrefix(image, registry+component+"@") && imagePattern.MatchString(image)
		local := component == "iam" && oldLocal.MatchString(image)
		if !published && !local {
			return current, fmt.Errorf("cannot safely upgrade unmanaged %s image %q", component, image)
		}
		if (component == "iam" && len(current.ids) > 0 && !current.global) || slices.Contains(current.ids, fields[0]) || (component == "iam" && seen[fields[len(fields)-1]]) ||
			(len(current.ids) > 0 && current.image != image) {
			return current, errors.New("mixed images or ambiguous replicas, inspect deployment first")
		}
		current.image, current.machine = image, fields[len(fields)-1]
		seen[current.machine] = true
		current.ids = append(current.ids, fields[0])
	}
	if len(current.ids) == 0 {
		return current, fmt.Errorf("cannot identify running %s", component)
	}
	return current, nil
}

func (u upgrader) inspect(component string) (installation, error) {
	service := map[string]string{"iam": "perseus-iam", "caddy": "caddy"}[component]
	out, err := u.command("service", "inspect", service).Output()
	if err != nil {
		return installation{}, err
	}
	return parseInstallation(component, string(out))
}

func release(component string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	repo := registry + component
	cmd := exec.CommandContext(ctx, "docker", "buildx", "imagetools", "inspect", repo+":stable", "--format", "{{json .Manifest}}")
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", repo, err)
	}
	var index struct {
		Digest    string
		Manifests []struct {
			Platform struct{ OS, Architecture string }
		}
	}
	if err = json.Unmarshal(data, &index); err != nil {
		return "", err
	}
	image := repo + "@" + index.Digest
	platforms := map[string]bool{}
	for _, m := range index.Manifests {
		if m.Platform.OS == "linux" {
			platforms[m.Platform.Architecture] = true
		}
	}
	if !imagePattern.MatchString(image) || !platforms["arm64"] || !platforms["amd64"] {
		return "", errors.New("expected a SHA-256 index for Linux arm64 and amd64")
	}
	return image, nil
}

const backupScript = `
import { DatabaseSync, backup } from 'node:sqlite';
import { randomUUID } from 'node:crypto';
process.umask(0o077);
const db=new DatabaseSync(process.env.PK_DATABASE,{readOnly:true});
const path='/data/pre-upgrade-'+randomUUID()+'.sqlite';
await backup(db,path);
const snapshot=new DatabaseSync(path,{readOnly:true});
if(snapshot.prepare('PRAGMA integrity_check').get().integrity_check!=='ok') throw Error('backup failed integrity check');
console.log(path);`

func (u upgrader) verify(p update, image string) error {
	now, err := u.inspect(p.component)
	if err != nil {
		return err
	}
	if now.image != image || now.global != p.current.global || len(now.ids) != len(p.current.ids) {
		return errors.New("unexpected deployed image or replica count")
	}
	if p.component == "iam" {
		if len(now.ids) == 1 && now.machine != p.current.machine {
			return errors.New("IAM machine changed")
		}
		return u.command("exec", "-T", "perseus-iam", "node", "health.js").Run()
	}
	for _, id := range now.ids {
		raw, err := u.command("exec", "-T", "--container", id, "caddy", "curl", "-fsS", "--max-time", "5", "--unix-socket", "/run/caddy/admin.sock", "http://localhost/config/apps/http/servers/").Output()
		if err != nil {
			return err
		}
		if !hasGlobalGate(raw) {
			return fmt.Errorf("container %s is missing the global IAM check", id)
		}
	}
	return nil
}

// A later site-specific /verify handler does not establish a global gate.
func hasGlobalGate(raw []byte) bool {
	type handler struct {
		Handler   string
		Rewrite   struct{ Method, URI string }
		Upstreams []struct{ Dial string }
	}
	type route struct {
		Match  []json.RawMessage
		Handle []struct {
			Handler string
			Routes  []struct {
				Match  []json.RawMessage
				Handle []handler
			}
		}
	}
	var servers map[string]struct{ Routes []route }
	if json.Unmarshal(raw, &servers) != nil || len(servers) == 0 {
		return false
	}
	for _, s := range servers {
		if len(s.Routes) == 0 || len(s.Routes[0].Match) != 0 || len(s.Routes[0].Handle) == 0 {
			return false
		}
		first := s.Routes[0].Handle[0]
		if first.Handler != "subroute" || len(first.Routes) == 0 || len(first.Routes[0].Match) != 0 {
			return false
		}
		ok := false
		for _, h := range first.Routes[0].Handle {
			if h.Handler == "headers" {
				continue
			}
			ok = (h.Handler == "reverse_proxy" || h.Handler == "perseus_verify") && h.Rewrite.Method == "GET" && h.Rewrite.URI == "/verify" && len(h.Upstreams) == 1 && h.Upstreams[0].Dial == "perseus-iam.internal:3000"
			break
		}
		if !ok {
			return false
		}
	}
	return true
}

func (u upgrader) apply(p update) error {
	var domain, manifest string
	if p.component == "iam" {
		dir, err := os.MkdirTemp("", "perseus-upgrade-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		manifest = filepath.Join(dir, "compose.yaml")
		if err := os.WriteFile(manifest, iamManifest, 0600); err != nil {
			return err
		}
		out, err := u.command("exec", "-T", "perseus-iam", "node", "-p", "process.env.ORIGIN").Output()
		if err != nil {
			return err
		}
		var ok bool
		domain, ok = strings.CutPrefix(strings.TrimSpace(string(out)), "https://iam.")
		if !ok || !domainPattern.MatchString(domain) {
			return errors.New("invalid IAM origin")
		}
		if p.current.global {
			if err := os.WriteFile(manifest, globalIAM, 0600); err != nil {
				return err
			}
			path := "pre-upgrade-" + time.Now().UTC().Format("20060102T150405Z") + ".pk"
			if err := u.recovery([]string{"backup", path}); err != nil {
				return fmt.Errorf("global IAM backup: %w", err)
			}
		} else {
			volumes, err := u.command("volume", "ls", "-q", "--machine", p.current.machine).Output()
			if err != nil || !slices.Contains(strings.Fields(string(volumes)), volume) {
				return errors.New("cannot verify IAM data volume")
			}
			out, err = u.command("exec", "-T", "perseus-iam", "node", "--input-type=module", "-e", backupScript).Output()
			if err != nil {
				return fmt.Errorf("IAM backup: %w", err)
			}
			if !strings.HasPrefix(strings.TrimSpace(string(out)), "/data/pre-upgrade-") {
				return errors.New("IAM did not confirm the backup path")
			}
			fmt.Printf("Verified IAM backup %s\n", strings.TrimSpace(string(out)))
		}
	}
	deploy := func(image string) error {
		var cmd *exec.Cmd
		if p.component == "iam" {
			cmd = u.command("deploy", "--no-build", "-y", "-f", manifest, "perseus-iam")
			cmd.Env = append(cmd.Env, "PK_MACHINE="+p.current.machine, "PK_DOMAIN="+domain, "PK_IAM_IMAGE="+image)
		} else {
			// Preserve the saved global Caddyfile, certificate storage and placement.
			cmd = u.command("caddy", "deploy", "--image", image)
			cmd.Stdin = strings.NewReader("y\n")
		}
		cmd.Stdout = os.Stdout
		if err := cmd.Run(); err != nil {
			return err
		}
		return u.verify(p, image)
	}
	if err := deploy(p.target); err != nil {
		if u.verify(p, p.current.image) == nil {
			return fmt.Errorf("upgrade failed, original image healthy: %w", err)
		}
		fmt.Fprintln(os.Stderr, "Upgrade failed. Restoring", p.current.image)
		if rollback := deploy(p.current.image); rollback != nil {
			return fmt.Errorf("upgrade failed: %w, rollback failed: %v", err, rollback)
		}
		return fmt.Errorf("upgrade failed, previous image restored: %w", err)
	}
	return nil
}

func (u upgrader) run(args []string) error {
	check := false
	components := []string{"iam", "caddy"}
	for _, arg := range args {
		switch {
		case arg == "--check" && !check:
			check = true
		case (arg == "iam" || arg == "caddy") && len(components) == 2:
			components = []string{arg}
		default:
			return errors.New("expected upgrade [iam|caddy] [--check]")
		}
	}
	var changes []update
	for _, component := range components {
		current, err := u.inspect(component)
		if err != nil {
			return err
		}
		target, err := release(component)
		if err != nil {
			return err
		}
		// The legacy stable images have neither the state socket nor global IAM.
		if component == "iam" && current.global && target == legacyIAM {
			return errors.New("stable IAM predates global storage, refusing downgrade")
		}
		if component == "caddy" && target == legacyCaddy && current.image != target {
			iam, err := u.inspect("iam")
			if err != nil || iam.global {
				return errors.New("stable Caddy predates the IAM storage socket, refusing downgrade")
			}
		}
		if current.image == target {
			fmt.Println(component, "up to date", target)
			continue
		}
		fmt.Println(component, current.image, "->", target)
		changes = append(changes, update{component, target, current})
	}
	if check {
		return nil
	}
	for _, p := range changes {
		if err := u.verify(p, p.current.image); err != nil {
			return fmt.Errorf("%s preflight: %w", p.component, err)
		}
		if err := u.apply(p); err != nil {
			return fmt.Errorf("%s: %w", p.component, err)
		}
		fmt.Println(p.component, "healthy", p.target)
	}
	return nil
}
