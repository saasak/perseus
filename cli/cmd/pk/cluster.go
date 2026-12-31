package main

import (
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
	"syscall"
)

// Both installation modes use the same tested multi-platform images.
const defaultCaddyImage = "ghcr.io/saasak/perseus-caddy@sha256:7668901d39a370844858d577e3abac7725223ce14c8034e5ade1d86bc857ac5c"

//go:embed global.Caddyfile
var globalCaddyfile []byte

//go:embed global.yaml
var globalIAM []byte

var imagePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.:/_-]*@sha256:[0-9a-f]{64}$`)

const volume = "perseus-iam-data"

var namePattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]*$")
var domainPattern = regexp.MustCompile("^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?[.])+[a-z]{2,63}$")

func cluster(path string, base, args []string) error {
	if args[0] == "latency" {
		return (upgrader{path, base}).latency()
	}
	if args[0] == "backup" || args[0] == "restore" {
		return (upgrader{path, base}).recovery(args)
	}
	if args[0] == "upgrade" {
		return (upgrader{path, base}).run(args[1:])
	}
	if args[0] == "protect" || args[0] == "allow" {
		mode := map[string]string{"allow": "allowed", "protect": "protected"}[args[0]]
		switch {
		case len(args) == 2:
			args = []string{"admin", "policy", args[1], mode}
		case args[0] == "protect" && len(args) == 4 && args[2] == "--service":
			args = []string{"admin", "register-protected", args[3], args[1]}
		default:
			return errors.New("expected protect HOST|SERVICE [--service ID] or allow HOST|SERVICE")
		}
	}
	if args[0] == "apps" {
		return syscall.Exec(path, append(append([]string{"uc"}, base...), "exec", "-T", "perseus-iam", "node", "admin.js", "apps"), os.Environ())
	}
	if args[0] == "admin" {
		if len(args) < 3 || !slices.Contains([]string{"bootstrap", "add", "reset", "register", "register-protected", "policy", "listing", "grant", "revoke", "suspend", "resume", "signout"}, args[1]) {
			return errors.New("expected admin bootstrap|add|reset|register|register-protected|policy|listing|grant|revoke|suspend|resume|signout and arguments")
		}
		for _, arg := range args[2:] {
			if strings.HasPrefix(arg, "-") {
				return errors.New("unexpected admin flag")
			}
		}
		if slices.Contains([]string{"bootstrap", "add", "reset"}, args[1]) {
			if len(args) != 3 {
				return errors.New("expected a single email argument and the password on stdin")
			}
			if terminal() {
				return promptOperator(upgrader{path, base}, args[1], args[2])
			}
			if info, err := os.Stdin.Stat(); err != nil || info.Mode()&os.ModeCharDevice != 0 {
				return errors.New("supply the password through a pipe, never as an argument")
			}
		}
		argv := append(base, "exec", "-T", "perseus-iam", "node", "admin.js")
		return syscall.Exec(path, append(append([]string{"uc"}, argv...), args[1:]...), os.Environ())
	}
	fresh := args[0] == "init"
	var target, image string
	if fresh {
		if len(args) < 2 || args[1] == "" || strings.HasPrefix(args[1], "-") {
			return errors.New("expected init USER@HOST MACHINE BASE_DOMAIN [--caddy-image IMAGE@sha256:DIGEST]")
		}
		target, args = args[1], args[1:]
		// machine init uses a local context flag. Avoid falling through to an
		// unrelated current context on the following volume and deploy calls.
		if !slices.ContainsFunc(base, func(s string) bool {
			return s == "--context" || strings.HasPrefix(s, "--context=") || strings.HasPrefix(s, "-c")
		}) {
			return errors.New("use -c NAME to select the new cluster context")
		}
	}
	var iamImage string
	if len(args) == 4 && args[3] == "--global" {
		pinned := regexp.MustCompile(regexp.QuoteMeta(registry) + "iam@sha256:[0-9a-f]{64}").FindString(string(iamManifest))
		args = append(args, "--caddy-image", defaultCaddyImage, "--iam-image", pinned)
	}
	manifest := iamManifest
	if len(args) == 8 && args[3] == "--global" && args[4] == "--caddy-image" && args[6] == "--iam-image" {
		image, iamImage, args = args[5], args[7], args[:3]
		if !imagePattern.MatchString(image) || !imagePattern.MatchString(iamImage) {
			return errors.New("pin both global images by SHA-256 digest")
		}
		manifest = globalIAM
	} else if fresh && len(args) == 3 {
		image = defaultCaddyImage
	} else if len(args) == 5 && args[3] == "--caddy-image" {
		image, args = args[4], args[:3]
		if !imagePattern.MatchString(image) {
			return errors.New("pin the Caddy image by SHA-256 digest")
		}
	}
	if len(args) != 3 || !namePattern.MatchString(args[1]) || !domainPattern.MatchString(args[2]) || len(args[2]) > 248 {
		return errors.New("expected bootstrap MACHINE BASE_DOMAIN")
	}
	// Materialize trusted release assets before making any cluster changes.
	dir, err := os.MkdirTemp("", "perseus-bootstrap-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	bundle := filepath.Join(dir, "compose.yaml")
	globalConfig := filepath.Join(dir, "global.Caddyfile")
	if err := os.WriteFile(bundle, manifest, 0600); err != nil {
		return err
	}
	if image != "" {
		if err := os.WriteFile(globalConfig, globalCaddyfile, 0600); err != nil {
			return err
		}
	}
	machine, domain := args[1], args[2]
	command := func(a ...string) *exec.Cmd {
		cmd := exec.Command(path, append(base, a...)...)
		cmd.Stderr = os.Stderr
		return cmd
	}
	interactive := func(a ...string) error {
		cmd := command(a...)
		cmd.Env = append(os.Environ(), "UNCLOUD_AUTO_CONFIRM=false")
		cmd.Stdin, cmd.Stdout = os.Stdin, os.Stdout
		return cmd.Run()
	}
	if fresh {
		if err := interactive("machine", "init", target, "--name", machine, "--no-caddy", "--no-dns", "--version", version); err != nil {
			return fmt.Errorf("machine init: %w", err)
		}
		fmt.Println("Machine initialised. For recovery, inspect storage and use perseus bootstrap instead of repeating init.")
	}
	raw, err := command("machine", "ls", "-o", "json").Output()
	if err != nil {
		return fmt.Errorf("read machines: %w", err)
	}
	var machines []struct{ Name, State string }
	if err = json.Unmarshal(raw, &machines); err != nil {
		return err
	}
	if !slices.ContainsFunc(machines, func(m struct{ Name, State string }) bool { return m.Name == machine && m.State == "Up" }) {
		return errors.New("selected machine is missing or unavailable")
	}
	if iamImage != "" {
		// Caddy owns the scoped storage socket. Bootstrap never initializes
		// missing state by serving requests from a fresh database.
		if err := interactive("caddy", "deploy", "--image", image, "--caddyfile", globalConfig); err != nil {
			return fmt.Errorf("global Caddy: %w", err)
		}
	} else {
		// A missing disk may mean data loss. Creation is a separate first-run action.
		names, err := command("volume", "ls", "-q", "--machine", machine).Output()
		if err != nil {
			return fmt.Errorf("inspect IAM volume: %w", err)
		}
		if !slices.Contains(strings.Fields(string(names)), volume) {
			if !fresh {
				return fmt.Errorf("missing %s on %s. Verify storage before creating a new volume", volume, machine)
			}
			if err := interactive("volume", "create", volume, "--machine", machine); err != nil {
				return fmt.Errorf("create IAM volume: %w", err)
			}
		}
	}
	deploy := command("deploy", "-f", bundle, "perseus-iam")
	deploy.Env = append(os.Environ(), "PK_MACHINE="+machine, "PK_DOMAIN="+domain, "UNCLOUD_AUTO_CONFIRM=false")
	if iamImage != "" {
		deploy.Env = append(deploy.Env, "PK_IAM_IMAGE="+iamImage)
	}
	deploy.Stdin, deploy.Stdout = os.Stdin, os.Stdout
	if err := deploy.Run(); err != nil {
		return fmt.Errorf("deploy IAM: %w", err)
	}
	if err := command("exec", "-T", "perseus-iam", "node", "health.js").Run(); err != nil {
		return fmt.Errorf("IAM health check failed: %w", err)
	}
	if image != "" && iamImage == "" {
		if err := interactive("caddy", "deploy", "--image", image, "--caddyfile", globalConfig); err != nil {
			return fmt.Errorf("IAM healthy but global ingress deployment failed: %w", err)
		}
	}
	if iamImage != "" && !fresh {
		fmt.Println("Global IAM deployed. Restore the original backup before allowing traffic on a migrated cluster.")
		return nil
	}
	if fresh && terminal() {
		if err := firstOperator(upgrader{path, base}, domain); err != nil {
			return fmt.Errorf("IAM is running. Retry with pk perseus admin bootstrap EMAIL using the same cluster options: %w", err)
		}
		return nil
	}
	fmt.Println("IAM healthy. To create the first operator, run pk perseus admin bootstrap EMAIL with the same cluster options.")
	return nil
}
