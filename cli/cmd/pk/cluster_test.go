package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBootstrapRecovery(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("UNCLOUD_CONNECT", "")
	if err := os.MkdirAll(filepath.Dir(bundle), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bundle, nil, 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "uc")
	script := `#!/bin/sh
[ "$1" = --context ] && [ "$2" = lab ] || exit 91
shift 2
echo "$*" >> calls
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
	if err := os.MkdirAll(filepath.Dir(globalConfig), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(globalConfig, nil, 0600); err != nil {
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
	want := "machine init user@host --name alpha --no-caddy --no-dns --version " + version + "\nmachine ls -o json\nvolume ls -q --machine alpha\nvolume create " + volume + " --machine alpha\ndeploy -f " + bundle + " perseus-iam\nexec -T perseus-iam node health.js\ncaddy deploy --image " + image + " --caddyfile " + globalConfig + "\n"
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
	first[5] = "unversioned:latest"
	if cluster(path, base, first) == nil {
		t.Fatal("accepted unpinned image")
	}
	after, _ := os.ReadFile("calls")
	if string(after) != string(calls) {
		t.Fatal("init ran before image validation")
	}
}
