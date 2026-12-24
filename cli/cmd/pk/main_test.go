package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestCLI(t *testing.T) {
	dir := t.TempDir()
	pk := filepath.Join(dir, "pk")
	if out, err := exec.Command("go", "build", "-o", pk, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	uc := filepath.Join(dir, "uc")
	write := func(script string) {
		t.Helper()
		if err := os.WriteFile(uc, []byte("#!/bin/sh\n"+script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	command := func(args ...string) *exec.Cmd {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		t.Cleanup(cancel)
		cmd := exec.CommandContext(ctx, pk, args...)
		cmd.Env = []string{"PATH=" + dir, "XDG_DATA_HOME=" + dir}
		return cmd
	}
	t.Run("interactive", func(t *testing.T) {
		write(`printf 'ready\n'
IFS= read -r line
printf '<%s>' "$@" "$line"
printf diagnostic >&2
exit 37`)
		cmd := command("exec", "--", "perseus", "", "a b", "$(echo x)", "*")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		input, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		output, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		reader := bufio.NewReader(output)
		if line, err := reader.ReadString('\n'); err != nil || line != "ready\n" {
			t.Fatalf("prompt %q: %v", line, err)
		}
		fmt.Fprintln(input, "hello world")
		input.Close()
		var body bytes.Buffer
		if _, err := body.ReadFrom(reader); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != 37 || stderr.String() != "diagnostic" || body.String() != "<exec><--><perseus><><a b><$(echo x)><*><hello world>" {
			t.Fatalf("%v stdout=%q stderr=%q", err, body.String(), stderr.String())
		}
	})
	t.Run("signal", func(t *testing.T) {
		write("kill -TERM $$")
		cmd := command()
		if err := cmd.Run(); err == nil || cmd.ProcessState == nil || cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGTERM {
			t.Fatalf("expected SIGTERM, got %v", err)
		}
	})
	t.Run("compatibility", func(t *testing.T) {
		for _, v := range []string{"0.19.0", "0.22.0", "0.22.0-dev", "0.23.0", ""} {
			write(`[ "$*" = "version -o json" ] || exit 2
echo '{"Version":"` + v + `"}'`)
			before, _ := os.ReadFile(uc)
			out, err := command("perseus", "doctor").CombinedOutput()
			if (err == nil) != (v == "0.22.0") || (err != nil && !strings.Contains(string(out), "warning")) {
				t.Fatalf("%q: %v %s", v, err, out)
			}
			if after, err := os.ReadFile(uc); err != nil || !bytes.Equal(before, after) {
				t.Fatal("changed existing uc")
			}
		}
	})
	t.Run("private fallback", func(t *testing.T) {
		path := filepath.Join(dir, "perseus", "uc", version, "uc")
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		write("echo private")
		if err := os.Rename(uc, path); err != nil {
			t.Fatal(err)
		}
		out, err := command("ls").CombinedOutput()
		if err != nil || string(out) != "private\n" {
			t.Fatalf("%v %s", err, out)
		}
		write("echo system")
		out, err = command("ls").CombinedOutput()
		if err != nil || string(out) != "system\n" {
			t.Fatalf("%v %s", err, out)
		}
	})
}

func TestInstall(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "uc", Size: 3, Mode: 0755}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("new")); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(buf.Bytes()))
	dir := t.TempDir()
	path := filepath.Join(dir, "uc")
	if err := unpack(path, bytes.NewReader(buf.Bytes()), "wrong"); err == nil {
		t.Fatal("accepted wrong checksum")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("partial installation")
	}
	for _, want := range []string{"new", "existing"} {
		if err := unpack(path, bytes.NewReader(buf.Bytes()), digest); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("got %q, %v", got, err)
		}
		if err := os.WriteFile(path, []byte("existing"), 0700); err != nil {
			t.Fatal(err)
		}
	}
}
