package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpgrade(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	write := func(path, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(s), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TESTDIR", dir)
	old := "v1/perseus-iam:global-123"
	digest := "sha256:" + strings.Repeat("b", 64)
	target := registry + "iam@" + digest
	write("docker", `#!/bin/sh
[ "$4" = ghcr.io/saasak/perseus-iam:stable ] || exit 99
echo '{"digest":"`+digest+`","manifests":[{"platform":{"os":"linux","architecture":"arm64"}},{"platform":{"os":"linux","architecture":"amd64"}}]}'
`)
	write("uc", `#!/bin/sh
[ "$1" = -c ] && [ "$2" = lab ] || exit 41
shift 2
case "$*" in
 "service inspect perseus-iam")
  echo 'CONTAINER ID   IMAGE    CREATED   STATUS    IP ADDRESS   MACHINE'
  echo "0123456789ab $(cat state) 1 hour ago Up 1 hour (healthy) 10.1.1.1 first";;
 "exec -T perseus-iam node health.js")
  [ "$FAIL" != health ] || [ "$(cat state)" = "`+old+`" ];;
 "exec -T perseus-iam node -p process.env.ORIGIN") echo https://iam.lab.test;;
 "volume ls -q --machine first") echo perseus-iam-data;;
 "exec -T perseus-iam node --input-type=module -e "*)
  echo backup >>changes
  [ "$FAIL" != backup ] || exit 22
  echo /data/pre-upgrade-test.sqlite;;
 "deploy --no-build -y -f "*"/compose.yaml perseus-iam")
  grep -q 'PK_IAM_IMAGE' "$5" || exit 46
  cd "$TESTDIR" || exit 47
  [ "$PK_MACHINE" = first ] && [ "$PK_DOMAIN" = lab.test ] || exit 42
  echo "$PK_IAM_IMAGE" >>changes
  echo "$PK_IAM_IMAGE" >state;;
 *) exit 43;;
esac
`)
	u := upgrader{filepath.Join(dir, "uc"), []string{"-c", "lab"}}
	for _, tc := range []struct {
		name, initial, fail, changes, final string
		args                                []string
	}{
		{"read only", old, "", "", old, []string{"--check", "iam"}},
		{"already current", target, "", "", target, []string{"iam"}},
		{"failed backup", old, "backup", "backup\n", old, []string{"iam"}},
		{"rollback", old, "health", "backup\n" + target + "\n" + old + "\n", old, []string{"iam"}},
		{"healthy", old, "", "backup\n" + target + "\n", target, []string{"iam"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			write("state", tc.initial)
			write("changes", "")
			t.Setenv("FAIL", tc.fail)
			err := u.run(tc.args)
			changes, _ := os.ReadFile("changes")
			final, _ := os.ReadFile("state")
			if (err != nil) != (tc.fail != "") || string(changes) != tc.changes || strings.TrimSpace(string(final)) != tc.final {
				t.Fatalf("err=%v, changes=%q, final=%q", err, changes, final)
			}
		})
	}
}

func TestInspectRefusesAmbiguousState(t *testing.T) {
	header := "CONTAINER ID IMAGE CREATED STATUS IP ADDRESS MACHINE\n"
	row := "0123456789ab v1/perseus-iam:old 1 hour ago Up (healthy) 10.0.0.1 first\n"
	for _, s := range []string{row, header, header + row + row, header + strings.Replace(row, "(healthy)", "(unhealthy)", 1), header + strings.Replace(row, "v1/perseus-iam:old", "other:latest", 1)} {
		if _, err := parseInstallation("iam", s); err == nil {
			t.Fatalf("accepted %q", s)
		}
	}
}

func TestCaddyRollback(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	old := defaultCaddyImage
	next := registry + "caddy@sha256:" + strings.Repeat("c", 64)
	gate := `{"http":{"routes":[{"handle":[{"handler":"subroute","routes":[{"handle":[{"handler":"headers"},{"handler":"reverse_proxy","rewrite":{"method":"GET","uri":"/verify"},"upstreams":[{"dial":"perseus-iam.internal:3000"}]}]}]}]}]}}`
	if !hasGlobalGate([]byte(gate)) || hasGlobalGate([]byte(strings.Replace(gate, `"routes":[{`, `"routes":[{"match":[{"host":["test"]}],`, 1))) {
		t.Fatal("wrong gate scope")
	}
	script := `#!/bin/sh
case "$*" in
 "service inspect caddy")
  echo 'CONTAINER ID IMAGE CREATED STATUS IP ADDRESS MACHINE'
  echo "0123456789ab $(cat state) 1 hour ago Up (healthy) 10.1.1.1 first";;
 "caddy deploy --image "*)
  [ "$#" = 4 ] || exit 8
  read -r answer
  [ "$answer" = y ] || exit 9
  echo "$4" >>changes
  echo "$4" > state;;
 "exec -T --container 0123456789ab caddy curl "*)
  if [ "$(cat state)" = "` + old + `" ]; then echo '` + gate + `'; else echo '{"http":{"routes":[]}}'; fi;;
 *) exit 5;;
esac`
	path := filepath.Join(dir, "uc")
	if err := os.WriteFile(path, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("state", []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	u := upgrader{path: path}
	current, err := u.inspect("caddy")
	if err != nil {
		t.Fatal(err)
	}
	err = u.apply(update{"caddy", next, current})
	changes, _ := os.ReadFile("changes")
	if err == nil || !strings.Contains(err.Error(), "previous image restored") || string(changes) != next+"\n"+old+"\n" {
		t.Fatalf("err=%v, changes=%q", err, changes)
	}
}

func TestGlobalStateInspection(t *testing.T) {
	header := "Mode: global\nCONTAINER ID IMAGE CREATED STATUS IP ADDRESS MACHINE\n"
	row := "0123456789ab v1/perseus-iam:old 1 hour ago Up (healthy) 10.0.0.1 first\n"
	second := strings.NewReplacer("first", "second", "0123456789ab", "abcdef123456").Replace(row)
	state, err := parseInstallation("iam", header+row+second)
	if err != nil || !state.global || len(state.ids) != 2 {
		t.Fatalf("global replicas: %+v %v", state, err)
	}
	if _, err = parseInstallation("iam", strings.Replace(header, "global", "replicated", 1)+row+second); err == nil {
		t.Fatal("accepted two pinned IAM instances")
	}
}
