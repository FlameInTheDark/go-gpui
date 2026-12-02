package gpui_test

import (
	"math"
	"testing"

	"github.com/FlameInTheDark/go-gpui/app"
	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/elements"
	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/gpui"
	"github.com/FlameInTheDark/go-gpui/platform"
	"github.com/FlameInTheDark/go-gpui/platform/headless"
)

type zoomView struct{}

// TestZoomPaintedClick guards pointer mapping under window zoom: the layout
// runs in zoomed logical points (content size / zoom) and is painted at
// scale_factor * zoom, so a platform click must be divided by the zoom before
// hit testing. Without it every control is offset as soon as zoom != 1 and
// the UI looks dead.
func TestZoomPaintedClick(t *testing.T) {
	for _, zoom := range []float32{1, 2, 0.5} {
		clicks := 0
		btn := elements.NewDiv().ID(elements.ButtonID("zoom-target")).
			P_4().W(geometry.LengthFromPixels(geometry.Px(80))).H(geometry.LengthFromPixels(geometry.Px(40))).
			BgColor(gc.RGB(0x4488ff).Hsla()).
			OnClick(func(gpui.ClickEvent, *gpui.Window) { clicks++ }).
			Child(elements.NewText("Click"))
		root := elements.NewDiv().Size_Full().Flex().ItemsCenter().JustifyCenter().Child(btn)

		hp := headless.New(geometry.SizePixels(400, 200))
		appl := gpui.NewApplication(hp)
		handle, err := gpui.OpenWindow[zoomView](appl, platform.WindowOptions{Title: "zoom"},
			func(w *gpui.Window, cx *app.Context[zoomView]) zoomView { return zoomView{} })
		if err != nil {
			t.Fatal(err)
		}
		handle.Window.SetRootView(handle.View.ID(), func(w *gpui.Window, cx *app.App) gpui.Element { return root })
		handle.Window.SetZoom(zoom)
		handle.Window.Draw()

		b := handle.Window.ElementBounds(btn)
		cx := (b.Origin.X.AsF32() + b.Size.Width.AsF32()/2) * zoom
		cy := (b.Origin.Y.AsF32() + b.Size.Height.AsF32()/2) * zoom
		pos := geometry.PointPixels(cx, cy)
		hw := hp.LastWindow()
		hw.DispatchInput(platform.MouseDownEvent{Button: platform.ButtonLeft, Position: pos})
		hw.DispatchInput(platform.MouseUpEvent{Button: platform.ButtonLeft, Position: pos})
		if clicks != 1 {
			t.Fatalf("zoom %v: painted click at %v (logical bounds %v) produced %d clicks, want 1",
				zoom, pos, b, clicks)
		}
		hw.Close()
	}
}

// TestZoomScrollEventCoordinates checks the other pointer input carrying a
// position and delta: the event must arrive in zoomed logical space, and a
// physical scroll delta must shrink to match the zoomed layout.
func TestZoomScrollEventCoordinates(t *testing.T) {
	var gotPos geometry.Point[geometry.Pixels]
	var gotDelta geometry.Point[geometry.Pixels]
	root := elements.NewDiv().Size_Full().
		OnScroll(func(ev platform.ScrollEvent, w *gpui.Window) {
			gotPos = ev.Position
			gotDelta = ev.Delta.PixelDelta(geometry.Px(20))
		})
	root.Child(elements.NewDiv())

	hp := headless.New(geometry.SizePixels(400, 200))
	appl := gpui.NewApplication(hp)
	handle, err := gpui.OpenWindow[zoomView](appl, platform.WindowOptions{Title: "zoom-scroll"},
		func(w *gpui.Window, cx *app.Context[zoomView]) zoomView { return zoomView{} })
	if err != nil {
		t.Fatal(err)
	}
	handle.Window.SetRootView(handle.View.ID(), func(w *gpui.Window, cx *app.App) gpui.Element { return root })
	handle.Window.SetZoom(2)
	handle.Window.Draw()

	hw := hp.LastWindow()
	hw.DispatchInput(platform.ScrollEvent{
		Position: geometry.PointPixels(200, 100),
		Delta:    platform.ScrollDeltaPixels(0, -40),
	})
	if math.Abs(float64(gotPos.X.AsF32()-100)) > 0.01 || math.Abs(float64(gotPos.Y.AsF32()-50)) > 0.01 {
		t.Fatalf("scroll position = %v, want (100px, 50px) at zoom 2", gotPos)
	}
	if math.Abs(float64(gotDelta.Y.AsF32()+20)) > 0.01 {
		t.Fatalf("scroll delta y = %v, want -20 at zoom 2", gotDelta.Y.AsF32())
	}
	hw.Close()
}
