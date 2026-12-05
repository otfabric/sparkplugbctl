// SPDX-License-Identifier: MIT

package cmd

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sparkplugb "github.com/otfabric/go-sparkplugb"
	"github.com/otfabric/go-sparkplugb/payload"
	pb "github.com/otfabric/go-sparkplugb/proto"
)

// heldWriter is a standard error that writes through until hold is called;
// from then on a write waits until release is called. blocked is closed when
// the first write starts waiting.
type heldWriter struct {
	held        atomic.Bool
	blockedOnce sync.Once
	blocked     chan struct{}
	releaseOnce sync.Once
	release     chan struct{}
	buf         syncBuffer
}

func newHeldWriter() *heldWriter {
	return &heldWriter{blocked: make(chan struct{}), release: make(chan struct{})}
}

func (h *heldWriter) Write(p []byte) (int, error) {
	if h.held.Load() {
		h.blockedOnce.Do(func() { close(h.blocked) })
		<-h.release
	}
	return h.buf.Write(p)
}

func (h *heldWriter) hold() { h.held.Store(true) }

func (h *heldWriter) open() { h.releaseOnce.Do(func() { close(h.release) }) }

// nodeCommand encodes an NCMD with metrics.
func nodeCommand(t *testing.T, metrics ...*pb.Payload_Metric) []byte {
	t.Helper()
	b, err := payload.Encode(&pb.Payload{Metrics: metrics})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestC05EdgeCommandsBoundedByBytes: edge prints each NCMD it receives to
// standard error, on the library's delivery worker. While standard error
// takes nothing, the commands behind the one being printed wait for the
// worker up to sparkplugb.MaxQueuedNotificationBytes of payload; the commands
// beyond that are dropped and not printed. Once standard error takes the
// output again, exactly the commands that fit are printed, in order, and the
// command after them. On go-sparkplugb v0.12.0, bounded by count only, all of
// them are kept.
func TestC05EdgeCommandsBoundedByBytes(t *testing.T) {
	tr := &recTransport{}
	injectTransport(t, tr)
	injectTicker(t) // no data messages: nothing but the commands writes to standard error
	stderr := newHeldWriter()
	t.Cleanup(stderr.open)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := startStreams(ctx, nil, nil, stderr, "edge", "--group", "g", "--node", "n")
	eventually(t, "publishing", func() bool { return strings.Contains(stderr.buf.String(), "Publishing data every") })

	const topic = "spBv1.0/g/NCMD/n"
	small, _ := payload.NewMetric("x", pb.DataType_Boolean, true)
	pad, err := payload.NewMetric("pad", pb.DataType_String, strings.Repeat("x", 256<<10))
	if err != nil {
		t.Fatal(err)
	}
	big := nodeCommand(t, small, pad)

	stderr.hold()
	tr.deliver(t, topic, topic, nodeCommand(t, small))
	select {
	case <-stderr.blocked:
	case <-time.After(10 * time.Second):
		t.Fatal("the first command was not printed")
	}
	const sent = 100
	for range sent {
		tr.deliver(t, topic, topic, big)
	}
	kept := sparkplugb.MaxQueuedNotificationBytes / len(big)
	if kept >= sent {
		t.Fatalf("%d commands of %d bytes fit in the queue; send more", kept, len(big))
	}

	// The worker is FIFO: once the command sent after the release is
	// printed, every command kept before it has been printed.
	stderr.open()
	tr.deliver(t, topic, topic, nodeCommand(t, small))
	eventually(t, "the command after the release", func() bool {
		return strings.Count(stderr.buf.String(), "NCMD received: 1 metric(s)") == 2
	})
	if got := strings.Count(stderr.buf.String(), "NCMD received: 2 metric(s)"); got != kept {
		t.Errorf("printed %d of the %d large commands, want the %d that fit in %d bytes", got, sent, kept, sparkplugb.MaxQueuedNotificationBytes)
	}

	cancel()
	if err := r.wait(t); err != nil {
		t.Fatal(err)
	}
}
