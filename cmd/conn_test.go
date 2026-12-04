// SPDX-License-Identifier: MIT

package cmd

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
)

// TestTLSFlagsWithoutTLSScheme: a --tls-* flag with a broker URL whose
// scheme connects without TLS is refused, naming the flags, the URL and its
// TLS form; with a TLS scheme, or without a --tls-* flag, nothing is refused.
func TestTLSFlagsWithoutTLSScheme(t *testing.T) {
	defer func(b, c, k, a string) { brokerURL, tlsCert, tlsKey, tlsCA = b, c, k, a }(brokerURL, tlsCert, tlsKey, tlsCA)
	for _, c := range []struct {
		url  string
		want string // the error for --tls-ca, empty for none
	}{
		{"tcp://broker:1883", "--tls-ca cannot be used with the URL tcp://broker:1883: a tcp:// URL connects without TLS; give a tls:// URL (tls://broker:1883) to connect with TLS"},
		{"mqtt://broker:1883", "--tls-ca cannot be used with the URL mqtt://broker:1883: a mqtt:// URL connects without TLS; give a tls:// URL (tls://broker:1883) to connect with TLS"},
		{"TCP://broker:1883", "--tls-ca cannot be used with the URL TCP://broker:1883: a tcp:// URL connects without TLS; give a tls:// URL (tls://broker:1883) to connect with TLS"},
		{"broker:1883", "--tls-ca cannot be used with the URL broker:1883: a tcp:// URL connects without TLS; give a tls:// URL (tls://broker:1883) to connect with TLS"},
		{":1883", "--tls-ca cannot be used with the URL :1883: a tcp:// URL connects without TLS; give a tls:// URL (tls://127.0.0.1:1883) to connect with TLS"},
		{"ws://broker:9001/mqtt", "--tls-ca cannot be used with the URL ws://broker:9001/mqtt: a ws:// URL connects without TLS; give a wss:// URL (wss://broker:9001/mqtt) to connect with TLS"},
		{"unix:///run/mqtt.sock", "--tls-ca cannot be used with the URL unix:///run/mqtt.sock: a unix:// URL connects without TLS; give a tls:// URL to connect with TLS"},
		{"tcp://u:secret@broker:1883", "--tls-ca cannot be used with the URL tcp://u:xxxxx@broker:1883: a tcp:// URL connects without TLS; give a tls:// URL (tls://u:xxxxx@broker:1883) to connect with TLS"},
		{"tls://broker:8883", ""},
		{"ssl://broker:8883", ""},
		{"mqtts://broker:8883", ""},
		{"mqtt+ssl://broker:8883", ""},
		{"tcps://broker:8883", ""},
		{"wss://broker:443/mqtt", ""},
		{"tcp://u:s%zz@broker", ""}, // does not parse: the MQTT client refuses it
	} {
		brokerURL, tlsCert, tlsKey, tlsCA = c.url, "", "", "ca.pem"
		err := checkTLSScheme()
		if got := fmt.Sprint(err); (c.want == "" && err != nil) || (c.want != "" && got != c.want) {
			t.Errorf("%s: %v, want %q", c.url, err, c.want)
		}
		brokerURL, tlsCA = c.url, ""
		if err := checkTLSScheme(); err != nil {
			t.Errorf("%s without --tls-*: %v", c.url, err)
		}
	}
	brokerURL, tlsCert, tlsKey, tlsCA = "tcp://broker:1883", "c.pem", "c.key", "ca.pem"
	if err := checkTLSScheme(); err == nil || !strings.HasPrefix(err.Error(), "--tls-ca, --tls-cert, --tls-key cannot be used") {
		t.Errorf("every --tls-* flag: %v", err)
	}
}

// recordingListener is a TCP listener that records the connections made to
// it, and closes them. connected reports whether one was made before it is
// called: the listener accepts them in order, so every connection made
// before the barrier connection of connected is reported first.
func recordingListener(t *testing.T) (addr string, connected func() bool) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	accepted := make(chan string, 64)
	go func() {
		defer close(accepted)
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			accepted <- c.RemoteAddr().String()
			_ = c.Close()
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return ln.Addr().String(), func() bool {
		barrier, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = barrier.Close() }()
		any := false
		for remote := range accepted {
			if remote == barrier.LocalAddr().String() {
				return any
			}
			any = true
		}
		return any
	}
}

// TestTLSFlagsRefusedBeforeConnecting runs every command that connects with
// each --tls-* flag, given as a flag or by its variable, and a tcp:// or
// ws:// broker URL: each exits 2 with the error before it connects, and
// nothing connects to the broker's address. The flags name files that a
// TLS connection could use, so only the refusal keeps a command from
// connecting.
func TestTLSFlagsRefusedBeforeConnecting(t *testing.T) {
	addr, connected := recordingListener(t)
	files := startTLSBrokers(t)
	file := map[string]string{"tls-ca": files.ca, "tls-cert": files.cert, "tls-key": files.key}
	for _, scheme := range []string{"tcp", "ws"} {
		url := scheme + "://" + addr
		secure := map[string]string{"tcp": "tls", "ws": "wss"}[scheme]
		for _, flag := range []string{"tls-ca", "tls-cert", "tls-key"} {
			want := "--" + flag + " cannot be used with the URL " + url + ": a " + scheme + ":// URL connects without TLS; give a " + secure + ":// URL (" + secure + "://" + addr + ") to connect with TLS"
			for _, name := range []string{"listen", "publish", "edge", "host", "app"} {
				t.Run(scheme+"/"+flag+"/"+name, func(t *testing.T) {
					_, _, err := runNetwork(t, name, "--broker", url, "--"+flag, file[flag])
					if err == nil || err.Error() != want || ExitCode(err) != ExitUsage {
						t.Errorf("error %v (exit %d), want %q (exit %d)", err, ExitCode(err), want, ExitUsage)
					}
				})
			}
			t.Run(scheme+"/"+flag+"/variable", func(t *testing.T) {
				t.Setenv("SPARKPLUGBCTL_"+strings.ToUpper(strings.ReplaceAll(flag, "-", "_")), file[flag])
				_, _, err := runNetwork(t, "publish", "--broker", url)
				if err == nil || err.Error() != want || ExitCode(err) != ExitUsage {
					t.Errorf("error %v (exit %d), want %q", err, ExitCode(err), want)
				}
			})
		}
	}
	if connected() {
		t.Error("a command with a --tls-* flag connected to a broker URL without TLS")
	}
}

// TestTLSFlagsWithTLSURL: the --tls-* flags with a tls://, ssl:// or wss://
// broker URL are not refused; every command connects with TLS.
func TestTLSFlagsWithTLSURL(t *testing.T) {
	b := startTLSBrokers(t)
	for scheme, url := range map[string]string{"tls": "tls://" + b.tcpAddr, "ssl": "ssl://" + b.tcpAddr, "wss": "wss://" + b.wsAddr + "/mqtt"} {
		for _, name := range []string{"listen", "publish", "edge", "host", "app"} {
			t.Run(scheme+"/"+name, func(t *testing.T) {
				_, stderr, err := runNetwork(t, name, "--broker", url, "--tls-ca", b.ca, "--tls-cert", b.cert, "--tls-key", b.key)
				if err != nil {
					t.Fatalf("%v\n%s", err, stderr)
				}
			})
		}
	}
}

func TestRedactURL(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"tcp://localhost:1883", "tcp://localhost:1883"},
		{"localhost:1883", "localhost:1883"},
		{"tcp://user:secret@broker:1883", "tcp://user:xxxxx@broker:1883"},
		{"user:secret@broker:1883", "tcp://user:xxxxx@broker:1883"},
		{"tls://user@broker:8883", "tls://user@broker:8883"},
		{"ws://u:p%40ss@broker:9001/mqtt", "ws://u:xxxxx@broker:9001/mqtt"},
		{"tcp://u:s%zz@broker", "(broker URL that does not parse)"},
	} {
		if got := redactURL(c.in); got != c.want {
			t.Errorf("redactURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestBrokerURLPasswordNotPrinted runs the commands that print the broker
// URL with a password in its user information, which the MQTT client logs
// in with: stderr names the broker but not the password.
func TestBrokerURLPasswordNotPrinted(t *testing.T) {
	const user, pass = "operator", "url-secret-0815"
	url, hook := startAuthBroker(t, user, pass)
	withLogin := strings.Replace(url, "tcp://", "tcp://"+user+":"+pass+"@", 1)
	host := strings.TrimPrefix(url, "tcp://")
	for _, name := range []string{"listen", "app", "host", "edge"} {
		t.Run(name, func(t *testing.T) {
			hook.logins()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r := start(ctx, nil, append(networkCommands[name].args, "--broker", withLogin)...)
			eventually(t, "connected", contains(r.stderr, networkCommands[name].ready))
			cancel()
			if err := r.wait(t); err != nil {
				t.Fatal(err)
			}
			if logins := hook.logins(); len(logins) == 0 || logins[0] != user {
				t.Fatalf("broker saw logins %q: the URL's user information did not log in", logins)
			}
			out := r.stdout.String() + r.stderr.String()
			if strings.Contains(out, pass) {
				t.Errorf("the password is in the output:\n%s", out)
			}
			if !strings.Contains(out, "tcp://"+user+":xxxxx@"+host) {
				t.Errorf("the broker is not named:\n%s", out)
			}
		})
	}
}
