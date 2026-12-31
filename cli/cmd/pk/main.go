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

// Set by the tagged release build.
var cliVersion = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "pk:", err)
		os.Exit(1)
	}
}

// Keep uc invocations intact, including flags belonging to a remote command.
func splitArgs(raw []string) (args, flags []string, err error) {
	for i := 0; i < len(raw); i++ {
		arg := raw[i]
		key, _, inline := strings.Cut(arg, "=")
		switch {
		case key == "--context" || key == "--connect" || key == "--uncloud-config" || key == "-c":
			flags = append(flags, arg)
			if !inline {
				i++
				if i == len(raw) {
					if len(args) == 0 {
						return nil, nil, nil
					}
					return nil, nil, fmt.Errorf("missing value for %s", key)
				}
				flags = append(flags, raw[i])
			}
		case strings.HasPrefix(arg, "-c"):
			flags = append(flags, arg)
		case len(args) == 0 && arg != "perseus" && arg != "proseus":
			return nil, nil, nil
		case arg == "--":
			return append(args, raw[i+1:]...), flags, nil
		default:
			args = append(args, arg)
		}
	}
	return args, flags, nil
}

func run(raw []string) error {
	if len(raw) == 1 && raw[0] == "--version" {
		fmt.Println("pk", cliVersion)
		return nil
	}
	args, flags, err := splitArgs(raw)
	if err != nil {
		return err
	}
	owned := len(args) > 0
	if owned {
		switch {
		case len(args) == 1, len(args) == 2 && (args[1] == "help" || args[1] == "--help" || args[1] == "-h"):
			fmt.Println(`Perseus Kluster

  Global options: -c, --context NAME or --connect ADDRESS (defaults to uc settings)
  pk --version    Show the Perseus CLI version
  pk perseus doctor    Locate or install uc and check compatibility
  pk perseus init USER@HOST MACHINE BASE_DOMAIN [--caddy-image IMAGE@sha256:DIGEST]    Create a cluster and prompt for the first operator
  pk perseus bootstrap MACHINE BASE_DOMAIN [--caddy-image IMAGE@sha256:DIGEST]    Deploy IAM and optionally global ingress
  Global init/bootstrap options: --global [--caddy-image IMAGE@sha256:DIGEST --iam-image IMAGE@sha256:DIGEST]
  pk perseus backup FILE    Save a private IAM snapshot locally
  pk perseus restore FILE --confirm IAM_HOST    Replace IAM data and sign everyone out
  pk perseus upgrade [iam|caddy] [--check]    Check or install stable images
  pk perseus protect HOST|SERVICE [--service ID]    Require sign-in and a grant
  pk perseus allow HOST|SERVICE      Allow anonymous access
  pk perseus latency    Show Caddy gate latency by container and request path
  pk perseus apps    List registered apps
  pk perseus admin listing SERVICE show|hide NAME    Edit launcher entry
  pk perseus admin bootstrap|add|reset EMAIL    Prompt for a password or read stdin
  pk perseus admin COMMAND ARGS...    Manage IAM over uc exec
  pk [arguments...]    Run uc unchanged`)
			return nil
		case len(args) == 2 && (args[1] == "doctor" || args[1] == "apps" || args[1] == "latency"):
		case args[1] == "backup", args[1] == "restore", args[1] == "upgrade",
			args[1] == "init", args[1] == "bootstrap", args[1] == "admin",
			args[1] == "protect", args[1] == "allow":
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
		if args[1] != "doctor" {
			return cluster(path, flags, args[1:])
		}
		fmt.Printf("uc %s compatible (%s)\n", version, path)
		return nil
	}
	// Replace this process so terminal state, signals and status belong to uc.
	return syscall.Exec(path, append([]string{"uc"}, raw...), os.Environ())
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
