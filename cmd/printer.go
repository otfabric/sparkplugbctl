// SPDX-License-Identifier: MIT

package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"sync/atomic"
	"time"
)

// What host and app print waits for its output in a queue of printQueueSize
// records; when the command stops, it waits at most printDrainTimeout for
// each queue to be written. Variables for the tests.
var (
	printQueueSize    = 1024
	printDrainTimeout = 2 * time.Second
)

// printer writes the records of host and app on a goroutine of its own.
// go-sparkplugb calls the event callbacks and the logger on the transport's
// goroutine, the one that handles the messages of every edge node, and the
// MQTT client reads nothing more (not even the answer to its keepalive)
// while it waits: a standard output that does not take the output (a pipe
// whose reader stopped, a paused terminal) must not hold it up. A record that
// finds the queue full is dropped and counted; the next record queued carries
// the count, and the writer writes the notice gap returns for it first.
type printer struct {
	w      io.Writer
	gap    func(n int64) []byte // the notice of n dropped records
	failed func(error)          // a write that failed; may be nil
	items  chan printItem
	stop   chan struct{} // closed by close: write what is queued, then end
	done   chan struct{} // closed when the writer has ended

	pending   atomic.Int64 // dropped since the last record queued
	dropped   atomic.Int64 // dropped in all
	queued    atomic.Int64 // records queued
	written   atomic.Int64 // records written
	abandoned atomic.Bool  // close gave up waiting: write nothing more
}

// printItem is a record and the number of records dropped just before it.
type printItem struct {
	data    []byte
	dropped int64
}

func newPrinter(w io.Writer, gap func(int64) []byte, failed func(error)) *printer {
	p := &printer{w: w, gap: gap, failed: failed, items: make(chan printItem, printQueueSize), stop: make(chan struct{}), done: make(chan struct{})}
	go p.run()
	return p
}

// Write queues a copy of data as one record, without blocking, and never
// fails. Several goroutines may call it at once.
func (p *printer) Write(data []byte) (int, error) {
	n := p.pending.Swap(0)
	select {
	case p.items <- printItem{data: append([]byte(nil), data...), dropped: n}:
		p.queued.Add(1)
	default:
		p.pending.Add(n + 1)
		p.dropped.Add(1)
	}
	return len(data), nil
}

func (p *printer) run() {
	defer close(p.done)
	for {
		var item printItem
		select {
		case item = <-p.items:
		case <-p.stop:
			select {
			case item = <-p.items:
			default:
				if n := p.pending.Swap(0); n > 0 && !p.abandoned.Load() {
					p.write(p.gap(n))
				}
				return
			}
		}
		if p.abandoned.Load() {
			return
		}
		if item.dropped > 0 {
			p.write(p.gap(item.dropped))
		}
		p.write(item.data)
		p.written.Add(1)
	}
}

// write writes data and reports a write that fails, or does not return
// normally, to failed.
func (p *printer) write(data []byte) {
	err := func() (err error) {
		defer func() {
			if v := recover(); v != nil {
				err = fmt.Errorf("write: %v", v)
			}
		}()
		_, err = p.w.Write(data)
		return err
	}()
	if err != nil && p.failed != nil {
		p.failed(err)
	}
}

// close writes the queued records, waiting at most timeout, and returns the
// number of records not written: dropped, or still queued when the wait
// ended. Call it once no more records are added.
func (p *printer) close(timeout time.Duration) int64 {
	close(p.stop)
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case <-p.done:
	case <-t.C:
		p.abandoned.Store(true)
	}
	return p.dropped.Load() + p.queued.Load() - p.written.Load()
}

// stdoutGap returns the record of n events that were not printed, as text
// or, with --json, as a JSON line.
func stdoutGap(asJSON bool) func(n int64) []byte {
	return func(n int64) []byte {
		if asJSON {
			b, _ := json.Marshal(droppedEvent{Timestamp: time.Now().Format(time.RFC3339), Type: "DROPPED", Dropped: n}) // strings and integers only
			return append(b, '\n')
		}
		return fmt.Appendf(nil, "dropped %d events: standard output did not keep up\n", n)
	}
}

// droppedEvent is what app --json prints for events it did not print.
type droppedEvent struct {
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`
	Dropped   int64  `json:"dropped"`
}

// stderrGap is the line of n lines of standard error that were not printed.
func stderrGap(n int64) []byte {
	return fmt.Appendf(nil, "[WARN]  dropped %d lines: standard error did not keep up\n", n)
}

// closeStreams ends the printers of a command, each within printDrainTimeout,
// and names the events that were not printed on stderr.
func closeStreams(out *eventWriter, stderr *printer) {
	if n := out.p.close(printDrainTimeout); n > 0 {
		_, _ = fmt.Fprintf(stderr, "%d events not printed: standard output did not keep up\n", n)
	}
	stderr.close(printDrainTimeout)
}
