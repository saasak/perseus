package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbeddedIngress(t *testing.T) {
	source, err := os.ReadFile("../../../deploy/caddy/global.Caddyfile")
	if err != nil {
		t.Fatal(err)
	}
	if string(source) != string(globalCaddyfile) {
		t.Fatal("sync the embedded global.Caddyfile with the tested ingress configuration")
	}
}

func TestBootstrapRecovery(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("UNCLOUD_CONNECT", "")
	t.Setenv("TMPDIR", dir)
	path := filepath.Join(dir, "uc")
	script := `#!/bin/sh
[ "$1" = --context ] && [ "$2" = lab ] || exit 91
shift 2
case "$1" in
 deploy) if grep -q 'mode: global' "$3"; then
    case "$PK_IAM_IMAGE" in ghcr.io/saasak/perseus-iam@sha256:*) ;; *) exit 96 ;; esac
    grep -q 'PK_STATE_SOCKET' "$3" || exit 97
  else grep -q 'perseus-iam@sha256:' "$3" || exit 94; fi; echo "deploy -f compose.yaml $4" >> calls ;;
 caddy) grep -q 'forward_auth perseus-iam.internal' "$6" || exit 95; echo "caddy deploy --image $4 --caddyfile global.Caddyfile" >> calls ;;
 *) echo "$*" >> calls ;;
esac
case "$1" in
 "machine") if [ "$2" = init ]; then [ "$UNCLOUD_AUTO_CONFIRM" = false ] || exit 4; exit 0; fi; echo '[{"Name":"alpha","State":"Up"}]' ;;
 caddy) exit 0 ;;
 volume) echo "$DISK" ;;
 deploy) [ "$PK_MACHINE" = alpha ] && [ "$PK_DOMAIN" = lab.test ] && [ "$UNCLOUD_AUTO_CONFIRM" = false ] || exit 92 ;;
 exec) [ "$*" = "exec -T perseus-iam node health.js" ] && [ "$HEALTH" = up ] ;;
 *) exit 93 ;;
esac`
	if err := os.WriteFile(path, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	args := []string{"bootstrap", "alpha", "lab.test"}
	t.Setenv("DISK", "different-volume")
	if cluster(path, []string{"--context", "lab"}, args) == nil {
		t.Fatal("missing volume accepted")
	}
	calls, _ := os.ReadFile("calls")
	if strings.Contains(string(calls), "deploy") {
		t.Fatal("attempted deployment without disk")
	}
	t.Setenv("DISK", volume)
	t.Setenv("HEALTH", "down")
	if cluster(path, []string{"--context", "lab"}, args) == nil {
		t.Fatal("ignored failed health check")
	}
	t.Setenv("HEALTH", "up")
	if err := cluster(path, []string{"--context", "lab"}, args); err != nil {
		t.Fatal(err)
	}
	calls, _ = os.ReadFile("calls")
	log := string(calls)
	if strings.Count(log, "machine ls") != 3 || strings.Count(log, "volume ls") != 3 || strings.Count(log, "deploy -f") != 2 ||
		strings.Contains(log, "init") || strings.Contains(log, "reset") || strings.Contains(log, "--yes") {
		t.Fatalf("unsafe retry: %s", log)
	}

	image := "ghcr.io/saasak/perseus-caddy@sha256:" + strings.Repeat("a", 64)
	first := []string{"init", "user@host", "alpha", "lab.test", "--caddy-image", image}
	base := []string{"--context", "lab"}
	t.Setenv("DISK", "")
	t.Setenv("UNCLOUD_AUTO_CONFIRM", "true")
	if err := cluster(path, base, first); err != nil {
		t.Fatal(err)
	}
	calls, _ = os.ReadFile("calls")
	want := "machine init user@host --name alpha --no-caddy --no-dns --version " + version + "\nmachine ls -o json\nvolume ls -q --machine alpha\nvolume create " + volume + " --machine alpha\ndeploy -f compose.yaml perseus-iam\nexec -T perseus-iam node health.js\ncaddy deploy --image " + image + " --caddyfile global.Caddyfile\n"
	if !strings.HasSuffix(string(calls), want) {
		t.Fatalf("unexpected init calls: %s", calls)
	}
	if err := cluster(path, base, first[:4]); err != nil {
		t.Fatal(err)
	}
	calls, _ = os.ReadFile("calls")
	if !imagePattern.MatchString(defaultCaddyImage) || !strings.HasSuffix(string(calls), strings.Replace(want, image, defaultCaddyImage, 1)) {
		t.Fatal("default init did not use the pinned multi-platform image")
	}
	if files, err := filepath.Glob(filepath.Join(dir, "perseus-bootstrap-*")); err != nil || len(files) != 0 {
		t.Fatalf("temporary deployment files remain: %v %v", files, err)
	}
	if err := cluster(path, base, []string{"init", "user@host", "alpha", "lab.test", "--global"}); err != nil {
		t.Fatal(err)
	}
	afterGlobal, _ := os.ReadFile("calls")
	globalCalls := strings.TrimPrefix(string(afterGlobal), string(calls))
	if strings.Contains(globalCalls, "volume ") || !strings.Contains(globalCalls, "caddy deploy --image "+defaultCaddyImage+" --caddyfile global.Caddyfile\ndeploy -f compose.yaml perseus-iam\nexec -T perseus-iam node health.js") {
		t.Fatalf("incorrect global bootstrap: %s", globalCalls)
	}
	calls = afterGlobal
	first[5] = "unversioned:latest"
	if cluster(path, base, first) == nil {
		t.Fatal("accepted unpinned image")
	}
	after, _ := os.ReadFile("calls")
	if string(after) != string(calls) {
		t.Fatal("init ran before image validation")
	}
}
