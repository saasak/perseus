package main

import (
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Run inside the selected IAM container. No new HTTP endpoint or cluster
// credentials are needed, even if the administrator cannot log in.
//
//go:embed recovery.mjs
var recoveryScript string

const snapshotPrefix = "PK-IAM-1 "

func verifySnapshot(f *os.File) error {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	header := make([]byte, len(snapshotPrefix)+sha256.Size*2+1)
	if _, err := io.ReadFull(f, header); err != nil {
		return fmt.Errorf("incomplete IAM backup: %w", err)
	}
	hash := sha256.New()
	n, err := io.Copy(hash, f)
	if err != nil {
		return err
	}
	if n < 512 || string(header) != fmt.Sprintf("%s%x\n", snapshotPrefix, hash.Sum(nil)) {
		return errors.New("invalid or damaged IAM backup")
	}
	_, err = f.Seek(0, io.SeekStart)
	return err
}

func (u upgrader) recovery(args []string) error {
	restore := args[0] == "restore"
	if restore {
		if len(args) != 4 || args[2] != "--confirm" || !domainPattern.MatchString(args[3]) {
			return errors.New("restore replaces IAM accounts, passwords, grants and policies and signs everyone out. Use restore FILE --confirm IAM_HOST")
		}
	} else if len(args) != 2 {
		return errors.New("expected backup FILE")
	}
	name := args[1]
	if name == "" || strings.HasPrefix(name, "-") {
		return errors.New("provide a local backup file path")
	}
	argv := []string{"exec", "-T", "perseus-iam", "node", "--input-type=module", "-e", recoveryScript, args[0]}
	if restore {
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		if err := verifySnapshot(f); err != nil {
			return err
		}
		if _, err := u.inspect("iam"); err != nil {
			return err
		}
		// Check the selected cluster before sending any backup bytes. The
		// receiving process checks the hostname again before opening SQLite.
		origin, err := u.command("exec", "-T", "perseus-iam", "node", "-p", "process.env.ORIGIN").Output()
		if err != nil || strings.TrimSpace(string(origin)) != "https://"+args[3] {
			return errors.New("cannot confirm the selected IAM hostname")
		}
		cmd := u.command(append(argv, args[3])...)
		cmd.Stdin = f
		out, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("restore not confirmed. Inspect IAM before retrying: %w", err)
		}
		if strings.TrimSpace(string(out)) != "https://"+args[3] {
			return errors.New("unexpected restore response. Inspect IAM before retrying")
		}
		fmt.Printf("Restored IAM for %s\n", args[3])
		if err := u.command("exec", "-T", "perseus-iam", "node", "health.js").Run(); err != nil {
			return fmt.Errorf("restore committed but IAM health check failed: %w", err)
		}
		fmt.Println("IAM healthy. Sign in again with the restored credentials.")
		return nil
	}
	if _, err := os.Lstat(name); err == nil {
		return fmt.Errorf("refusing to overwrite %s", name)
	} else if !os.IsNotExist(err) {
		return err
	}
	if _, err := u.inspect("iam"); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(name), ".pk-backup-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	cmd := u.command(argv...)
	cmd.Stdout = f
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("backup failed: %w", err)
	}
	if err := verifySnapshot(f); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	// Publish only a verified file, without replacing a concurrent backup.
	if err := os.Link(f.Name(), name); err != nil {
		return err
	}
	fmt.Printf("Saved IAM backup to %s. Keep this unencrypted file private.\n", name)
	return nil
}
