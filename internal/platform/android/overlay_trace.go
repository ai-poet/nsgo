//go:build android || nsgoandroidhost

package android

import (
	"sync"
	"sync/atomic"

	"github.com/nsgo-dev/nsgo/internal/logging"
)

// Only a Java runtime with explicit debug logging enabled sends this op.
// Overlay IDs are single use, so the ID also identifies the window epoch.
const surfaceTrace = 126

type inputTrace struct {
	enabled atomic.Bool
	mu      sync.Mutex
	rows    [16]*gestureCounts
	next    int
}
type gestureCounts struct {
	mu      sync.Mutex
	run     uint64
	id, seq uint32
	counts  map[string]int
}

func (t *inputTrace) begin(id uint32, run uint64, seq uint32) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.rows[t.next%len(t.rows)] = &gestureCounts{run: run, id: id, seq: seq, counts: make(map[string]int)}
	t.next++
	t.enabled.Store(true)
}
func (t *inputTrace) current(id uint32) *gestureCounts {
	if !t.enabled.Load() {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := t.next - 1; i >= max(0, t.next-len(t.rows)); i-- {
		if r := t.rows[i%len(t.rows)]; r.id == id {
			return r
		}
	}
	return nil
}
func (t *inputTrace) add(id uint32, key string, report bool) {
	if r := t.current(id); r != nil {
		r.add(key, report)
	}
}
func (r *gestureCounts) InputHandled(key string) { r.add(key, true) }
func (r *gestureCounts) add(key string, report bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.counts[key]++
	if report && (r.counts[key] == 1 || key == "dispatch") {
		logging.Infof("overlay runId=%d surfaceId=%d epoch=%d gestureSeq=%d %v", r.run, r.id, r.id, r.seq, r.counts)
	}
}
