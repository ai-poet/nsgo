//go:build android || nsgoandroidhost

package android

import (
	"encoding/binary"
	"sync/atomic"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/engine"
)

func TestOverlayOneShot(t *testing.T) {
	s := newTestAndroidSurface(newFakeJavaTextRuntime(), true)
	defer s.textRPC.close()
	f := s.fence
	if !f.permits(0, 7, 0) || f.permits(1, 7, 0) || f.permits(99, 0, 0) {
		t.Fatal("initial permits")
	}
	item := func(id uint32) driver.MountItem {
		return driver.NewOpenSurfaceItem(&driver.SurfaceConfig{Kind: driver.SurfaceOverlay, ID: id})
	}
	b := &driver.MountBatch{Items: []driver.MountItem{item(0), item(1), item(1), item(surfaceClientBase), item(^uint32(0)), driver.NewOpenSurfaceItem(&driver.SurfaceConfig{Kind: driver.SurfaceScene}), {Kind: driver.ItemCreate}}}
	got := s.openOverlays(b)
	if len(got.Items) != 2 || got.Items[0].Surface().ID != 1 || got.Items[1].Kind != driver.ItemCreate || len(s.overlays) != 1 || !f.permits(1, 7, 0) || f.registerOverlay(1) {
		t.Fatal("registration or batch")
	}
	if !f.attach(1, 4) || f.rejection(1, 7, 3) != "generation" {
		t.Fatal("generation")
	}
	f.detach(1, 4)
	if f.rejection(1, 7, 4) != "detached" {
		t.Fatal("detach")
	}
	s.surfaceReport(&reader{buf: []byte{0, 0, 0, 1, surfaceState}})
	if len(s.overlays) != 0 || f.registerOverlay(1) || f.permits(1, 7, 0) || f.rejection(1, 7, 4) != "closed" {
		t.Fatal("failed attach")
	}
}

func overlayStatePacket() *reader {
	var w writer
	w.u32(1)
	w.byte(surfaceState)
	w.floats(120, 160, 20, 30)
	w.floats(0, 0, 0, 0, 0, 1, 2)
	w.byte(0)
	w.byte(0)
	w.byte(byte(driver.IdiomPhone))
	w.str("en")
	w.str("")
	w.str("")
	w.floats(44, 88)
	w.u32(35)
	w.byte(1)
	w.byte(1)
	w.byte(0)
	for range 4 {
		w.str("")
	}
	return &reader{buf: w.buf}
}

func TestOverlayWireLifecycle(t *testing.T) {
	for _, mode := range []string{"destroy", "ended", "refused"} {
		t.Run(mode, func(t *testing.T) {
			s := newTestAndroidSurface(newFakeJavaTextRuntime(), true)
			defer s.textRPC.close()
			var root, pressed, ends atomic.Uint32
			out := s.out
			s.out = folderTestPipe{write: func(p []byte) (int, error) {
				if len(p) >= 13 && p[0] == msgBatch && binary.BigEndian.Uint32(p[5:]) == 1 {
					if id := binary.BigEndian.Uint32(p[9:]); id != 0 {
						root.Store(id)
					}
				}
				return out.Write(p)
			}}
			var scope *core.Scope
			var win *core.Window
			eng := engine.Start(s, func(cx *core.Scope) core.Node {
				scope = cx
				win = cx.OpenOverlay(core.OverlayOptions{OnEnd: func(core.OverlayEnd) { ends.Add(1) }}, func(*core.Scope) core.Node {
					return core.View{OnPress: func(core.PressEvent) { pressed.Add(1) }}
				})
				return core.View{}
			}, engine.Options{Environment: s.env, Size: driver.Size{Width: 360, Height: 640}})
			defer eng.Close()
			eng.Sync()
			s.trace.begin(1, 42, 1)
			// The only child of the synthetic root is the pressable View.
			send := func(id uint32) {
				s.dispatchWireEvent(&reader{buf: encodeTestEvent(id, byte(driver.EventPress), driver.NodeID(root.Load()+1), "", 0, nil, "")})
				eng.Sync()
			}
			end := func() {
				s.surfaceReport(&reader{buf: []byte{0, 0, 0, 1, surfaceEnded, driver.OverlayEndFailed}})
				eng.Sync()
			}
			send(1)
			if mode != "refused" {
				s.surfaceReport(overlayStatePacket())
				eng.Sync()
				if root.Load() == 0 {
					t.Fatal("no root")
				}
				send(1)
				send(99)
				if pressed.Load() != 1 || s.trace.current(1).counts["OnPress"] != 1 {
					t.Fatalf("press=%d root=%d trace=%v", pressed.Load(), root.Load(), s.trace.current(1).counts)
				}
				s.fence.attach(1, 5)
				s.surfaceReport(overlayStatePacket())
				eng.Sync()
				if s.fence.permits(1, 7, 4) {
					t.Fatal("STATE reset generation")
				}
				if mode == "destroy" {
					scope.Post(win.Close)
					eng.Sync()
				}
			}
			end()
			end()
			s.surfaceReport(overlayStatePacket())
			send(1)
			if s.target(1) != nil || s.fence.permits(1, 7, 0) || s.fence.registerOverlay(1) {
				t.Fatal("revived")
			}
			want := uint32(1)
			if mode == "destroy" {
				want = 0
			}
			if ends.Load() != want || pressed.Load() > 1 {
				t.Fatalf("ends=%d presses=%d", ends.Load(), pressed.Load())
			}
		})
	}
}

func TestOverlayRawDrag(t *testing.T) {
	runJavaAlgorithm(t, "overlaydrag", "DragTest", nil, "OverlayDrag")
}
func TestOverlayTraceBounded(t *testing.T) {
	var trace inputTrace
	trace.add(1, "state", true)
	if trace.current(1) != nil {
		t.Fatal("enabled by default")
	}
	for i := uint32(1); i <= 18; i++ {
		trace.begin(i, 42, 1)
	}
	if trace.current(2) != nil || trace.current(3) == nil {
		t.Fatal("ring bounds")
	}
	for range 120 {
		trace.add(18, "frame", false)
	}
	if trace.current(18).counts["frame"] != 120 {
		t.Fatal("aggregate")
	}
}
