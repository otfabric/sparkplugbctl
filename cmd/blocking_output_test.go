// SPDX-License-Identifier: MIT

package cmd

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/otfabric/go-sparkplugb/payload"
	pb "github.com/otfabric/go-sparkplugb/proto"
)

// gatedStdout is a standard output whose writes wait until release is
// closed; blocked is closed when the first write starts waiting.
type gatedStdout struct {
	once     sync.Once
	blocked  chan struct{}
	release  chan struct{}
	mu       sync.Mutex
	buf      strings.Builder
	released sync.Once
}

func newGatedStdout() *gatedStdout {
	return &gatedStdout{blocked: make(chan struct{}), release: make(chan struct{})}
}

func (g *gatedStdout) Write(p []byte) (int, error) {
	g.once.Do(func() { close(g.blocked) })
	<-g.release
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.buf.Write(p)
}

func (g *gatedStdout) open() { g.released.Do(func() { close(g.release) }) }

func (g *gatedStdout) String() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.buf.String()
}

// sparkplugMessage encodes a birth (with its bdSeq) or a data message.
func sparkplugMessage(t *testing.T, seq uint64, birth bool) []byte {
	t.Helper()
	m, _ := payload.NewMetric("m", pb.DataType_Int32, int32(seq))
	metrics := []*pb.Payload_Metric{m}
	if birth {
		metrics = append(metrics, payload.BdSeqMetric(0))
	}
	b, err := payload.Encode(payload.NewPayload(seq%256, metrics...))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestC08BlockingStandardOutput: host and app print every message they
// handle while standard output takes nothing. The transport's goroutine,
// which handles the messages of every edge node (and, with a real broker,
// reads the keepalive answers too), does not wait for it: a flood of NDATA
// from edge node A is handled, and edge node B's birth and data after it as
// well. Once standard output takes the output again, the events that did not
// fit in the queue are reported as dropped, edge node B's next data is
// printed, and the command stops within its bounds.
func TestC08BlockingStandardOutput(t *testing.T) {
	for _, c := range []struct {
		name  string
		args  []string
		bData string
	}{
		{"host", []string{"host", "--host-id", "h"}, "[NDATA]  g/B (1 metrics)"},
		{"app", []string{"app"}, "[NDATA]  g/B (1 metrics)"},
		{"app json", []string{"app", "--json"}, `"type":"NDATA","group_id":"g","node_id":"B"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			tr := &recTransport{}
			injectTransport(t, tr)
			stdout := newGatedStdout()
			t.Cleanup(stdout.open)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r := startOut(ctx, nil, stdout, c.args...)
			eventually(t, "listening", contains(r.stderr, "Listening for edge activity"))

			const flood = 2000
			handled := make(chan struct{})
			go func() {
				defer close(handled)
				tr.deliver(t, "spBv1.0/#", "spBv1.0/g/NBIRTH/A", sparkplugMessage(t, 0, true))
				for i := uint64(1); i <= flood; i++ {
					tr.deliver(t, "spBv1.0/#", "spBv1.0/g/NDATA/A", sparkplugMessage(t, i, false))
				}
				tr.deliver(t, "spBv1.0/#", "spBv1.0/g/NBIRTH/B", sparkplugMessage(t, 0, true))
				tr.deliver(t, "spBv1.0/#", "spBv1.0/g/NDATA/B", sparkplugMessage(t, 1, false))
			}()
			select {
			case <-handled:
			case <-time.After(5 * time.Second):
				t.Fatal("the transport's goroutine waits for standard output")
			}
			select {
			case <-stdout.blocked:
			default:
				t.Fatal("nothing was written to standard output")
			}

			// Once standard output takes the output again, the record that
			// waited and the 1024 queued are written; then edge node B's next
			// data is printed, after the notice of the events dropped before it.
			stdout.open()
			eventually(t, "the queue to be written", func() bool { return strings.Count(stdout.String(), "\n") >= 1025 })
			tr.deliver(t, "spBv1.0/#", "spBv1.0/g/NDATA/B", sparkplugMessage(t, 2, false))
			eventually(t, "edge node B's data", func() bool { return strings.Contains(stdout.String(), c.bData) })
			cancel()
			if err := r.wait(t); err != nil {
				t.Fatal(err)
			}
			out := stdout.String()
			if !strings.Contains(out, "dropped") {
				t.Errorf("the events that did not fit are not reported as dropped:\n%s", out[max(0, len(out)-400):])
			}
		})
	}
}
