// SPDX-License-Identifier: MIT

package cmd

import (
	"context"
	"strings"
	"sync"
	"testing"
)

// TestSecondNDEATHPrintedOnce: an edge node over MQTT 5.0 publishes its
// NDEATH and then disconnects with reason code 0x04, so the broker publishes
// its will, the same NDEATH, a second time (Sparkplug B 3.0, 6.4.25). host and
// app print one death for it: go-sparkplugb v0.10.0 ignores an NDEATH of an
// edge node that is already offline. The test publishes the edge node's own
// NDEATH again, as the broker does with the will.
func TestSecondNDEATHPrintedOnce(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		death string // one printed death of g/n, matched whole
		later string // the death of g/n2
	}{
		{"host", []string{"host", "--host-id", "h1"}, "[NDEATH] g/n\n", "[NDEATH] g/n2\n"},
		{"app", []string{"app"}, "[NDEATH] g/n\n", "[NDEATH] g/n2\n"},
		{"app json", []string{"app", "--json"}, `"type":"NDEATH","group_id":"g","node_id":"n"}`, `"type":"NDEATH","group_id":"g","node_id":"n2"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			url := startBroker(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			// The NDEATH the edge node publishes, kept to publish it again.
			var mu sync.Mutex
			var ndeath []byte
			sub := rawClient(t, url, "ndeath-sub")
			if err := sub.Subscribe(ctx, "spBv1.0/g/NDEATH/n", 1, func(_ string, p []byte) {
				mu.Lock()
				defer mu.Unlock()
				if ndeath == nil {
					ndeath = append([]byte(nil), p...)
				}
			}); err != nil {
				t.Fatal(err)
			}

			r := start(ctx, nil, append(c.args, "--broker", url)...)
			eventually(t, "listening", contains(r.stderr, "Listening for edge activity"))

			driveEdgeLifecycle(t, url, "g", "n")
			eventually(t, "first NDEATH", contains(r.stdout, c.death))
			eventually(t, "NDEATH captured", func() bool {
				mu.Lock()
				defer mu.Unlock()
				return ndeath != nil
			})

			// The will, then a later edge node whose death shows that the
			// command has handled the will before it.
			mu.Lock()
			will := ndeath
			mu.Unlock()
			if err := rawClient(t, url, "will").Publish(ctx, "spBv1.0/g/NDEATH/n", 1, false, will); err != nil {
				t.Fatal(err)
			}
			driveEdgeLifecycle(t, url, "g", "n2")
			eventually(t, "later NDEATH", contains(r.stdout, c.later))

			cancel()
			if err := r.wait(t); err != nil {
				t.Fatal(err)
			}
			if got := strings.Count(r.stdout.String(), c.death); got != 1 {
				t.Errorf("deaths of g/n printed %d times, want 1:\n%s", got, r.stdout.String())
			}
		})
	}
}
