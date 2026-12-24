package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/term"
)

func terminal() bool { return term.IsTerminal(int(os.Stdin.Fd())) }

func firstOperator(u upgrader, domain string) error {
	fmt.Fprintln(os.Stderr, "Create the first IAM administrator.")
	fmt.Fprint(os.Stderr, "Email: ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return err
	}
	email := strings.TrimSpace(line)
	address, err := mail.ParseAddress(email)
	_, host, _ := strings.Cut(email, "@")
	if err != nil || address.Address != email || strings.HasPrefix(email, "-") || !strings.Contains(host, ".") {
		return errors.New("expected an email address")
	}
	if err := promptOperator(u, "bootstrap", email); err != nil {
		return err
	}
	fmt.Printf("Sign in at https://iam.%s\n", domain)
	return nil
}

func promptOperator(u upgrader, action, email string) error {
	fd := int(os.Stdin.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return err
	}
	// A signal during ReadPassword must not leave the operator's terminal muted.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer func() { signal.Stop(stop); close(stop) }()
	go func() {
		if sig := <-stop; sig != nil {
			term.Restore(fd, state)
			os.Exit(128 + int(sig.(syscall.Signal)))
		}
	}()
	read := func(label string) ([]byte, error) {
		fmt.Fprint(os.Stderr, label)
		password, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		return password, err
	}
	password, err := read("Password (12–128 characters): ")
	defer clear(password)
	if err != nil {
		return err
	}
	units := 0
	for remaining := password; len(remaining) > 0; {
		r, n := utf8.DecodeRune(remaining)
		units += utf16.RuneLen(r)
		remaining = remaining[n:]
	}
	if !utf8.Valid(password) || units < 12 || units > 128 {
		return errors.New("expected 12–128 characters")
	}
	confirmation, err := read("Confirm password: ")
	defer clear(confirmation)
	if err != nil {
		return err
	}
	if !bytes.Equal(password, confirmation) {
		return errors.New("passwords do not match")
	}
	cmd := u.command("exec", "-T", "perseus-iam", "node", "admin.js", action, email)
	cmd.Stdin = bytes.NewReader(password)
	return cmd.Run()
}
