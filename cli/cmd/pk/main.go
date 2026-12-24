package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "pk:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	owned := len(args) > 0 && args[0] == "perseus"
	if owned {
		switch {
		case len(args) == 1, len(args) == 2 && (args[1] == "help" || args[1] == "--help" || args[1] == "-h"):
			fmt.Println("Perseus Kluster\n\n  pk perseus doctor    Locate or install uc and check compatibility\n  pk [arguments...]    Run uc unchanged")
			return nil
		case len(args) == 2 && args[1] == "doctor":
		default:
			return errors.New("unknown Perseus command or arguments, see pk perseus help")
		}
	}
	path, err := resolve()
	if err != nil {
		return err
	}
	if owned {
		if err := checkVersion(path); err != nil {
			return err
		}
		fmt.Printf("uc %s compatible (%s)\n", version, path)
		return nil
	}
	// Replace this process so terminal state, signals and status belong to uc.
	return syscall.Exec(path, append([]string{"uc"}, args...), os.Environ())
}

func resolve() (string, error) {
	path, err := exec.LookPath("uc")
	if errors.Is(err, exec.ErrNotFound) {
		path, err = privateUC()
	}
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	current, err := os.Stat(self)
	if err != nil {
		return "", err
	}
	if os.SameFile(info, current) {
		return "", errors.New("uc resolves to pk itself, check PATH")
	}
	return path, nil
}

func privateUC() (string, error) {
	root := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(root) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(home) {
			return "", errors.New("need an absolute home directory")
		}
		root = filepath.Join(home, ".local", "share")
	}
	path := filepath.Join(root, "perseus", "uc", version, "uc")
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		if err := install(path); err != nil {
			return "", fmt.Errorf("install uc %s: %w", version, err)
		}
	} else if err != nil {
		return "", err
	}
	return exec.LookPath(path)
}

func checkVersion(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path, "version", "-o", "json").Output()
	var info struct{ Version string }
	if err == nil && json.Unmarshal(output, &info) == nil && info.Version == version {
		return nil
	}
	// Older releases only expose a human-readable flag. Use it for diagnostics only.
	if err != nil {
		if legacy, e := exec.CommandContext(ctx, path, "--version").Output(); e == nil {
			if v, ok := strings.CutPrefix(strings.TrimSpace(string(legacy)), "uc version "); ok {
				info.Version = v
			}
		}
	}
	if info.Version == "" {
		info.Version = "unverified"
	}
	return fmt.Errorf("warning: uc at %s (%q) failed compatibility check. Put uc %s on PATH for Perseus operations. Passthrough remains available", path, info.Version, version)
}
