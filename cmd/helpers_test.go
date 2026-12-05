// SPDX-License-Identifier: MIT

package cmd

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	mochi "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"
	"github.com/mochi-mqtt/server/v2/packets"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// closeBroker stops srv. mochi 2.7.9 can deadlock in Close when a client leaves
// at that moment (GetByListener takes the read lock twice while Delete waits
// for the write lock), and it is the end of the test either way.
func closeBroker(srv *mochi.Server) {
	done := make(chan struct{})
	go func() { defer close(done); _ = srv.Close() }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
}

func startBroker(t *testing.T) string {
	t.Helper()
	return startBrokerWith(t, new(auth.AllowHook))
}

// startBrokerWith starts a broker on loopback with hook deciding logins and
// access, and returns its tcp:// URL.
func startBrokerWith(t *testing.T, hook mochi.Hook) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	srv := mochi.New(&mochi.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err := srv.AddHook(hook, nil); err != nil {
		t.Fatal(err)
	}
	if err := srv.AddListener(listeners.NewTCP(listeners.Config{ID: "test", Address: addr})); err != nil {
		t.Fatal(err)
	}
	if err := srv.Serve(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeBroker(srv) })
	return "tcp://" + addr
}

func resetFlags(c *cobra.Command) {
	reset := func(f *pflag.Flag) {
		if sv, ok := f.Value.(pflag.SliceValue); ok {
			_ = sv.Replace(nil)
		} else {
			_ = f.Value.Set(f.DefValue)
		}
		f.Changed = false
	}
	c.Flags().VisitAll(reset)
	c.PersistentFlags().VisitAll(reset)
	for _, sub := range c.Commands() {
		resetFlags(sub)
	}
}

// loginHook admits only the client that logs in with user and pass, and
// records the user name of every CONNECT.
type loginHook struct {
	mochi.HookBase
	user, pass string

	mu    sync.Mutex
	users []string
}

func (h *loginHook) ID() string { return "test-login" }

func (h *loginHook) Provides(b byte) bool {
	return b == mochi.OnConnectAuthenticate || b == mochi.OnACLCheck
}

func (h *loginHook) OnConnectAuthenticate(_ *mochi.Client, pk packets.Packet) bool {
	h.mu.Lock()
	h.users = append(h.users, string(pk.Connect.Username))
	h.mu.Unlock()
	return string(pk.Connect.Username) == h.user && string(pk.Connect.Password) == h.pass
}

func (h *loginHook) OnACLCheck(*mochi.Client, string, bool) bool { return true }

// logins returns the user names of the CONNECTs so far and forgets them.
func (h *loginHook) logins() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	u := h.users
	h.users = nil
	return u
}

// startAuthBroker starts a broker that admits only user with pass.
func startAuthBroker(t *testing.T, user, pass string) (string, *loginHook) {
	t.Helper()
	h := &loginHook{user: user, pass: pass}
	return startBrokerWith(t, h), h
}

type result struct {
	stdout *syncBuffer
	stderr *syncBuffer
	done   chan error
}

func (r *result) wait(t *testing.T) error {
	t.Helper()
	select {
	case err := <-r.done:
		return err
	case <-time.After(15 * time.Second):
		t.Fatal("command did not return")
		return nil
	}
}

func start(ctx context.Context, stdin io.Reader, args ...string) *result {
	return startOut(ctx, stdin, nil, args...)
}

// startOut starts the command line with stdout written to out, or to the
// result's buffer when out is nil.
func startOut(ctx context.Context, stdin io.Reader, out io.Writer, args ...string) *result {
	return startStreams(ctx, stdin, out, nil, args...)
}

// startStreams starts the command line with stdout written to out and
// stderr to errOut, or to the result's buffers when they are nil.
func startStreams(ctx context.Context, stdin io.Reader, out, errOut io.Writer, args ...string) *result {
	resetFlags(rootCmd)
	r := &result{stdout: &syncBuffer{}, stderr: &syncBuffer{}, done: make(chan error, 1)}
	rootCmd.SetArgs(args)
	if out == nil {
		out = r.stdout
	}
	if errOut == nil {
		errOut = r.stderr
	}
	rootCmd.SetOut(out)
	rootCmd.SetErr(errOut)
	if stdin == nil {
		stdin = strings.NewReader("")
	}
	rootCmd.SetIn(stdin)
	for _, sub := range rootCmd.Commands() {
		sub.SetContext(ctx)
	}
	go func() { r.done <- rootCmd.ExecuteContext(ctx) }()
	return r
}

func run(t *testing.T, stdin io.Reader, args ...string) (string, string, error) {
	t.Helper()
	r := start(context.Background(), stdin, args...)
	err := r.wait(t)
	return r.stdout.String(), r.stderr.String(), err
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func contains(b *syncBuffer, s string) func() bool {
	return func() bool { return strings.Contains(b.String(), s) }
}
