package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/caddyserver/certmagic"
)

// The only storage operation available to IAM. Keep Caddy's admin socket,
// TLS keys and the Uncloud API out of the application container.
const stateKey = "perseus/v1/state"
const maxState = 2 << 20

// HTTP and HTTPS servers, and old/new configs during a reload, share one
// listener. Retire the previous storage instance when its handler unloads.
var bridge struct {
	sync.Mutex
	listener net.Listener
	users    []*verifier
}

func (v *verifier) attach(s certmagic.Storage) error {
	bridge.Lock()
	defer bridge.Unlock()
	if bridge.listener == nil {
		dir := "/run/caddy/perseus"
		if err := os.MkdirAll(dir, 0750); err != nil {
			return err
		}
		if err := os.Chown(dir, 0, 65532); err != nil {
			return err
		}
		if err := os.Chmod(dir, 0750); err != nil {
			return err
		}
		path := filepath.Join(dir, "state.sock")
		if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSocket != 0 {
			if err = os.Remove(path); err != nil {
				return err
			}
		}
		ln, err := net.Listen("unix", path)
		if err != nil {
			return err
		}
		if err = os.Chown(path, 0, 65532); err == nil {
			err = os.Chmod(path, 0660)
		}
		if err != nil {
			ln.Close()
			return err
		}
		bridge.listener = ln
		go serve(ln)
	}
	v.storage = s
	bridge.users = append(bridge.users, v)
	return nil
}

func (v *verifier) detach() {
	bridge.Lock()
	defer bridge.Unlock()
	for i, h := range bridge.users {
		if h == v {
			bridge.users = append(bridge.users[:i], bridge.users[i+1:]...)
			if len(bridge.users) == 0 {
				bridge.listener.Close()
				bridge.listener = nil
			}
			return
		}
	}
}

func serve(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		bridge.Lock()
		if bridge.listener != ln {
			bridge.Unlock()
			conn.Close()
			return
		}
		s := bridge.users[len(bridge.users)-1].storage
		bridge.Unlock()
		go transaction(conn, s)
	}
}

// One connection holds one short storage lease. Disconnect aborts; a successful
// write is acknowledged only after Store. Empty state is reserved for bootstrap.
func transaction(conn net.Conn, s certmagic.Storage) {
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	if err := s.Lock(ctx, stateKey); err != nil {
		return
	}
	defer s.Unlock(context.Background(), stateKey)
	data, err := s.Load(ctx, stateKey)
	if errors.Is(err, fs.ErrNotExist) {
		data = nil
	} else if err != nil || len(data) == 0 || len(data) > maxState {
		return
	}
	confirm := func(value []byte) bool {
		if db, ok := s.(interface {
			ConfirmState(context.Context, string, []byte) bool
		}); ok {
			return db.ConfirmState(ctx, stateKey, value)
		}
		_, local := s.(*certmagic.FileStorage)
		return local && os.Getenv("PK_TEST_FILE_STORAGE") == "1"
	}
	if !confirm(data) {
		return
	}
	if data == nil {
		data = []byte("null")
	}
	if _, err = conn.Write(append(data, '\n')); err != nil {
		return
	}
	line, err := bufio.NewReader(io.LimitReader(conn, maxState+1)).ReadBytes('\n')
	if err != nil || ctx.Err() != nil {
		return
	}
	// Renewal can fail while IAM is computing its response.
	if db, ok := s.(interface{ LeaseActive(string) bool }); ok && !db.LeaseActive(stateKey) {
		return
	}
	if len(line) > 1 {
		if err = s.Store(ctx, stateKey, line[:len(line)-1]); err != nil || !confirm(line[:len(line)-1]) {
			return
		}
	}
	io.WriteString(conn, "ok\n")
}
