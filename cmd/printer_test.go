// SPDX-License-Identifier: MIT

package cmd

import (
	"context"

	"strings"
	"testing"
	"time"
)

// A record that finds the queue full is dropped and counted; the drops after
// the last record queued are reported when the printer closes.
func TestPrinterDropsAfterTheLastRecord(t *testing.T) {
	var out syncBuffer
	p := newPrinter(&out, stderrGap, nil)
	_, _ = p.Write([]byte("a\n"))
	p.pending.Store(2) // dropped after the last record queued
	p.dropped.Add(2)
	if n := p.close(time.Second); n != 2 {
		t.Errorf("not written: %d, want 2", n)
	}
	if got := out.String(); got != "a\n[WARN]  dropped 2 lines: standard error did not keep up\n" {
		t.Errorf("got %q", got)
	}
	if got := string(stdoutGap(true)(3)); !strings.Contains(got, `"type":"DROPPED","dropped":3}`) {
		t.Errorf("JSON gap: %q", got)
	}
}

// panicStdout is a standard output whose write does not return normally.
type panicStdout struct{}

func (panicStdout) Write([]byte) (int, error) { panic("stdout gone") }

// A write that fails, or does not return normally, is reported to failed.
func TestPrinterWriteFailure(t *testing.T) {
	var errs []error
	p := newPrinter(panicStdout{}, stderrGap, func(err error) { errs = append(errs, err) })
	_, _ = p.Write([]byte("a"))
	p.close(time.Second)
	if len(errs) != 1 || errs[0].Error() != "write: stdout gone" {
		t.Errorf("errors %v", errs)
	}
	q := newPrinter(fullStdout{}, stderrGap, nil) // nothing to report to
	_, _ = q.Write([]byte("a"))
	q.close(time.Second)
}

// TestC11BoundedShutdown: host and app stop within their bounds while
// standard output takes nothing, and name on stderr the events they did not
// print.
func TestC11BoundedShutdown(t *testing.T) {
	old := printDrainTimeout
	printDrainTimeout = 100 * time.Millisecond
	t.Cleanup(func() { printDrainTimeout = old })
	for _, args := range [][]string{{"host", "--host-id", "h"}, {"app"}} {
		t.Run(args[0], func(t *testing.T) {
			tr := &recTransport{}
			injectTransport(t, tr)
			stdout := newGatedStdout()
			t.Cleanup(stdout.open)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r := startOut(ctx, nil, stdout, args...)
			eventually(t, "listening", contains(r.stderr, "Listening for edge activity"))
			tr.deliver(t, "spBv1.0/#", "spBv1.0/g/NBIRTH/A", sparkplugMessage(t, 0, true))
			tr.deliver(t, "spBv1.0/#", "spBv1.0/g/NDATA/A", sparkplugMessage(t, 1, false))
			<-stdout.blocked
			cancel()
			select {
			case err := <-r.done:
				if err != nil {
					t.Errorf("%s: %v", args[0], err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("the command did not stop while standard output takes nothing")
			}
			if !strings.Contains(r.stderr.String(), "2 events not printed: standard output did not keep up") {
				t.Errorf("stderr = %q", r.stderr.String())
			}
		})
	}
}
