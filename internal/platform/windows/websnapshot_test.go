//go:build windows

package windows

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestWebCaptureParams(t *testing.T) {
	const metrics = `{"cssContentSize":{"x":0,"y":0,"width":400,"height":4000},"contentSize":{"width":800,"height":8000},"cssVisualViewport":{"pageX":0,"pageY":120.5,"clientWidth":400,"clientHeight":300}}`
	const params = `{"format":"png","captureBeyondViewport":%t,"clip":{"x":0,"y":%s,"width":400,"height":%d,"scale":%s}}`
	for _, c := range []struct {
		opts driver.WebSnapshot
		zoom float64
		want string
	}{
		{driver.WebSnapshot{FullPage: true}, 1, fmt.Sprintf(params, true, "0", 4000, "1")},
		{driver.WebSnapshot{FullPage: true, Width: 100}, 1, fmt.Sprintf(params, true, "0", 4000, "0.25")},
		{driver.WebSnapshot{Width: 100}, 1, fmt.Sprintf(params, false, "120.5", 300, "0.25")},
		{driver.WebSnapshot{Width: 100}, 2, fmt.Sprintf(params, false, "120.5", 300, "0.125")},
		{driver.WebSnapshot{Width: 900}, 1, fmt.Sprintf(params, false, "120.5", 300, "1")},
	} {
		if got, err := webCaptureParams(metrics, c.opts, c.zoom); err != nil || got != c.want {
			t.Errorf("webCaptureParams(%+v, zoom %g) = %s, %v; want %s", c.opts, c.zoom, got, err, c.want)
		}
	}
	if _, err := webCaptureParams(`{"cssContentSize":{"width":0,"height":0}}`, driver.WebSnapshot{FullPage: true}, 1); err == nil {
		t.Error("an empty page measured")
	}
}

// TestWebSnapshotWidth snapshots a page taller than its view as its viewport and whole, at its own size and shrunk to a width, and compares the sizes and the pixels with the page's red top and blue bottom. It runs in a process of its own, with a profile of its own.
func TestWebSnapshotWidth(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	if _, err := findWebView2(); err != nil {
		t.Skip(err)
	}
	if os.Getenv("NSGO_TEST_WEBVIEW2_PROCESS") == t.Name() {
		webSnapshotWidthApp(t)
		return
	}
	// WebView2's processes may hold the profile a while after the test's process ends.
	dir, err := os.MkdirTemp("", "nsgo-websnapshot-webview2-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(100 * time.Millisecond) {
			if err := os.RemoveAll(dir); err == nil {
				return
			} else if time.Now().After(deadline) {
				t.Logf("WebView2 profile cleanup: %v", err)
				return
			}
		}
	}()
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
	cmd.Env = append(os.Environ(), "NSGO_TEST_WEBVIEW2_PROCESS="+t.Name(), "APPDATA="+dir, "LOCALAPPDATA="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if strings.Contains(string(out), "--- SKIP") {
		t.Skipf("%s", out)
	}
	t.Logf("%s", out)
}

func webSnapshotWidthApp(t *testing.T) {
	const page = `<!doctype html><body style="margin:0"><div style="height:2000px;background:#f00"></div><div style="height:2000px;background:#00f"></div></body>`
	cases := []struct {
		opts core.WebSnapshot
		// The picture's size in points: a classic scroll bar narrows the page.
		width, height [2]float64
	}{
		{core.WebSnapshot{}, [2]float64{200, 200}, [2]float64{150, 150}},
		{core.WebSnapshot{Width: 80}, [2]float64{80, 80}, [2]float64{60, 67}},
		{core.WebSnapshot{Width: 900}, [2]float64{200, 200}, [2]float64{150, 150}},
		{core.WebSnapshot{FullPage: true}, [2]float64{180, 200}, [2]float64{4000, 4000}},
		{core.WebSnapshot{FullPage: true, Width: 80}, [2]float64{80, 80}, [2]float64{1600, 1778}},
	}
	type shot struct {
		data []byte
		err  error
	}
	shots := make(chan shot, len(cases))
	var ref core.Ref
	var take func(i int)
	take = func(i int) {
		ref.Snapshot(cases[i].opts, func(data []byte, err error) {
			shots <- shot{data, err}
			if i+1 < len(cases) {
				take(i + 1)
			}
		})
	}
	title := "nsgo-web-snapshot-width"
	app := func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{core.WebView{Ref: &ref, Source: core.WebHTML(page, ""),
			Style: core.Style{Width: driver.Pt(200), Height: driver.Pt(150)}, OnLoad: func(core.WebNavigation) { take(0) }}}}
	}
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer close(done)
		Run(app, Options{Title: title, Width: 400, Height: 300})
	}()
	hwnd := waitForWindow(t, title, done)
	if hwnd == 0 {
		return
	}
	defer func() {
		postMessageW.Call(hwnd, wmClose, 0, 0)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("the window did not close")
		}
	}()
	scale := 0.0
	for _, c := range cases {
		var s shot
		select {
		case s = <-shots:
		// The first start of the browser process can take a while.
		case <-time.After(30 * time.Second):
			t.Fatalf("%+v: no snapshot", c.opts)
		}
		if s.err != nil {
			t.Fatalf("%+v: %v", c.opts, s.err)
		}
		img, err := png.Decode(bytes.NewReader(s.data))
		if err != nil {
			t.Fatalf("%+v: %v", c.opts, err)
		}
		if scale == 0 {
			scale = float64(img.Bounds().Dx()) / 200
		}
		checkWebSnapshot(t, c.opts, img, scale, c.width, c.height)
	}
}

func checkWebSnapshot(t *testing.T, opts core.WebSnapshot, img image.Image, scale float64, width, height [2]float64) {
	b := img.Bounds()
	t.Logf("%+v: %dx%d pixels at scale %g", opts, b.Dx(), b.Dy(), scale)
	within := func(pixels int, want [2]float64) bool {
		return float64(pixels) >= want[0]*scale-2 && float64(pixels) <= want[1]*scale+2
	}
	if !within(b.Dx(), width) || !within(b.Dy(), height) {
		t.Errorf("%+v: %dx%d pixels at scale %g, want %v by %v points", opts, b.Dx(), b.Dy(), scale, width, height)
	}
	at := func(y int) string {
		r, g, bl, _ := img.At(b.Dx()/2, y).RGBA()
		return fmt.Sprintf("%02x%02x%02x", r>>8, g>>8, bl>>8)
	}
	if top := at(1); top != "ff0000" {
		t.Errorf("%+v: the top is #%s, want #ff0000", opts, top)
	}
	if want := map[bool]string{false: "ff0000", true: "0000ff"}[opts.FullPage]; at(b.Dy()-2) != want {
		t.Errorf("%+v: the bottom is #%s, want #%s", opts, at(b.Dy()-2), want)
	}
}
