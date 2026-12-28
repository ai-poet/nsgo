//go:build windows

package windows

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// webSnapshotRequest is a WebSnapshot command's Data as the web view keeps it until its controller exists.
type webSnapshotRequest struct {
	count uint32
	opts  driver.WebSnapshot
}

// answer dispatches a request's answer, which no event mask holds back.
func (wv *webView) answer(e driver.Event) {
	if wv.dispatch != nil {
		wv.dispatch(e)
		return
	}
	wv.w.engine.Dispatch(e)
}

// snapshot renders the page through the DevTools protocol's Page.captureScreenshot, at the window's scale: its viewport, or with FullPage the whole document, which captureBeyondViewport lays out past the viewport, and scaled by the clip when opts.Width is narrower than the page. WebView2 renders only a page it shows, so a view NSGo hides, one with no size or outside its window's visible part, answers with an error rather than waiting for a frame that never comes.
func (wv *webView) snapshot(req *webSnapshotRequest) {
	fail := func(err error) { wv.answer(driver.CaptureResult(req.count, nil, err)) }
	if !wv.shown {
		fail(errors.New("windows: WebView2 renders only a web view it shows"))
		return
	}
	capture := func(params string) {
		wv.devTools("Page.captureScreenshot", params, "render its page", func(data string, err error) {
			if err != nil {
				fail(err)
				return
			}
			var shot struct {
				Data string `json:"data"`
			}
			if err := json.Unmarshal([]byte(data), &shot); err != nil {
				fail(err)
				return
			}
			png, err := base64.StdEncoding.DecodeString(shot.Data)
			if err != nil {
				fail(err)
				return
			}
			wv.answer(driver.CaptureResult(req.count, png, nil))
		})
	}
	if !req.opts.FullPage && driver.WebSnapshotShrink(req.opts, float64(wv.v.frame.Size.Width)) == 1 {
		capture(`{"format":"png"}`)
		return
	}
	zoom := wv.zoomFactor()
	wv.devTools("Page.getLayoutMetrics", "{}", "measure its page", func(data string, err error) {
		if err != nil {
			fail(err)
			return
		}
		params, err := webCaptureParams(data, req.opts, zoom)
		if err != nil {
			fail(err)
			return
		}
		capture(params)
	})
}

// webCaptureParams returns the Page.captureScreenshot parameters for opts from Page.getLayoutMetrics's answer: a clip of the whole document, or of the part the viewport shows, in the document's CSS pixels, which are zoom points each.
func webCaptureParams(metrics string, opts driver.WebSnapshot, zoom float64) (string, error) {
	var m struct {
		Content struct {
			Width  float64 `json:"width"`
			Height float64 `json:"height"`
		} `json:"cssContentSize"`
		Viewport struct {
			X      float64 `json:"pageX"`
			Y      float64 `json:"pageY"`
			Width  float64 `json:"clientWidth"`
			Height float64 `json:"clientHeight"`
		} `json:"cssVisualViewport"`
	}
	if err := json.Unmarshal([]byte(metrics), &m); err != nil {
		return "", err
	}
	x, y, width, height := m.Viewport.X, m.Viewport.Y, m.Viewport.Width, m.Viewport.Height
	if opts.FullPage {
		x, y, width, height = 0, 0, m.Content.Width, m.Content.Height
	}
	if width <= 0 || height <= 0 {
		return "", errors.New("windows: the web view's page has no size")
	}
	return fmt.Sprintf(`{"format":"png","captureBeyondViewport":%t,"clip":{"x":%g,"y":%g,"width":%g,"height":%g,"scale":%g}}`,
		opts.FullPage, x, y, width, height, driver.WebSnapshotShrink(opts, width*zoom)), nil
}
