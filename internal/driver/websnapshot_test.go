package driver

import (
	"math"
	"testing"
)

func TestWebSnapshotShrink(t *testing.T) {
	for _, c := range []struct{ width, page, want float64 }{
		{0, 400, 1}, {-10, 400, 1}, {math.NaN(), 400, 1}, {400, 400, 1}, {900, 400, 1}, {100, 400, 0.25}, {100, 0, 1},
	} {
		if got := WebSnapshotShrink(WebSnapshot{Width: Points(c.width)}, c.page); got != c.want {
			t.Errorf("a width of %g for a page %g wide shrinks by %g, want %g", c.width, c.page, got, c.want)
		}
	}
}
