//go:build android || nsgoandroidhost

package android

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestWriteWebSnapshotCommand writes a WebSnapshot command's request, its count and FullPage flag, after the command's value, which is its Width, where WebNode.snapshot reads them. writeWebCommand is built only with the web view feature, so this test is too.
func TestWriteWebSnapshotCommand(t *testing.T) {
	for _, c := range []struct {
		opts  driver.WebSnapshot
		value string
		flags byte
	}{
		{driver.WebSnapshot{FullPage: true}, "", 1},
		{driver.WebSnapshot{Width: 248.5}, "248.5", 0},
		{driver.WebSnapshot{Width: -1}, "", 0},
		{driver.WebSnapshot{Width: driver.Points(math.Inf(1))}, "", 0},
	} {
		snapshot := driver.MountItem{Kind: driver.ItemWebCommand, ID: 3, WebCommand: driver.WebSnapshotPage, Count: 9, Payload: &c.opts}
		var w writer
		writeWebCommand(&w, &snapshot)
		r := reader{w.buf}
		if command, value, count, flags := r.byte(), r.str(), r.u32(), r.byte(); command != byte(driver.WebSnapshotPage) || value != c.value || count != 9 || flags != c.flags || len(r.buf) != 0 {
			t.Errorf("%+v: wrote command %d, value %q, count %d, flags %d with %d bytes left", c.opts, command, value, count, flags, len(r.buf))
		}
	}
}
