package gpui_test

import (
	"testing"

	"github.com/FlameInTheDark/go-gpui/app"
	"github.com/FlameInTheDark/go-gpui/elements"
	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/gpui"
	"github.com/FlameInTheDark/go-gpui/platform"
	"github.com/FlameInTheDark/go-gpui/platform/headless"
)

func newA11yTestWindow(t *testing.T, build func(w *gpui.Window) gpui.Element) *gpui.Window {
	t.Helper()
	hp := headless.New(geometry.SizePixels(200, 200))
	appl := gpui.NewApplication(hp)
	handle, err := gpui.OpenWindow[struct{}](appl, platform.WindowOptions{}, func(w *gpui.Window, cx *app.Context[struct{}]) struct{} {
		return struct{}{}
	})
	if err != nil {
		t.Fatalf("open window: %v", err)
	}
	handle.Window.SetRootView(handle.View.ID(), func(w *gpui.Window, cx *app.App) gpui.Element {
		return build(w)
	})
	handle.Window.Draw()
	return handle.Window
}

// TestDivA11yAction covers Div.OnA11yAction:
// a screen-reader action reaches the listener registered on the node, and
// listeners on ancestors handle actions the node itself ignores.
func TestDivA11yAction(t *testing.T) {
	value := 0
	var childClicks int
	w := newA11yTestWindow(t, func(w *gpui.Window) gpui.Element {
		slider := elements.NewDiv().AriaLabel("slider").Role(gpui.AccessibilityButton).
			OnA11yAction(gpui.AccessibilityActionIncrement, func(data any, win *gpui.Window) { value++ }).
			OnA11yAction(gpui.AccessibilityActionDecrement, func(data any, win *gpui.Window) { value-- })
		child := elements.NewDiv().AriaLabel("child").Role(gpui.AccessibilityTextInput).
			OnA11yAction(gpui.AccessibilityActionShowContextMenu, func(data any, win *gpui.Window) { childClicks++ })
		return elements.NewDiv().AriaLabel("group").Children(slider, child)
	})
	tree := w.RecordedAccessibility()
	_, sliderIdx, ok := tree.FindByLabel("slider")
	if !ok {
		t.Fatal("slider node not recorded")
	}
	if !w.PerformA11yAction(sliderIdx, gpui.AccessibilityActionIncrement, nil) {
		t.Fatal("increment not handled")
	}
	if !w.PerformA11yAction(sliderIdx, gpui.AccessibilityActionIncrement, nil) {
		t.Fatal("second increment not handled")
	}
	if !w.PerformA11yAction(sliderIdx, gpui.AccessibilityActionDecrement, nil) {
		t.Fatal("decrement not handled")
	}
	if value != 1 {
		t.Fatalf("slider value = %d, want 1", value)
	}
	if w.PerformA11yAction(sliderIdx, gpui.AccessibilityActionShowTooltip, nil) {
		t.Fatal("unregistered action should not be handled")
	}

	// A node without a listener bubbles to its ancestor's listeners, and an
	// action with no listener on the path returns false.
	groupHandled := 0
	w2 := newA11yTestWindow(t, func(w *gpui.Window) gpui.Element {
		return elements.NewDiv().AriaLabel("outer").Role(gpui.AccessibilityContainer).
			OnA11yAction(gpui.AccessibilityActionCustomAction, func(data any, win *gpui.Window) {
				groupHandled++
			}).
			Child(elements.NewDiv().AriaLabel("inner").Role(gpui.AccessibilityButton))
	})
	tree2 := w2.RecordedAccessibility()
	_, innerIdx, ok := tree2.FindByLabel("inner")
	if !ok {
		t.Fatal("inner node not recorded")
	}
	if !w2.PerformA11yAction(innerIdx, gpui.AccessibilityActionCustomAction, "payload") {
		t.Fatal("ancestor listener did not handle the action")
	}
	if groupHandled != 1 {
		t.Fatalf("ancestor handler ran %d times", groupHandled)
	}
	if w2.PerformA11yAction(innerIdx, gpui.AccessibilityActionFocus, nil) {
		t.Fatal("action without any listener should return false")
	}
}

type a11yOrderAction struct{}

// TestActionPhasesOrder checks the capture/bubble dispatch order
// (dispatch_action): capture outermost-to-innermost, then bubble
// innermost-to-outermost.
func TestActionPhasesOrder(t *testing.T) {
	var order []string
	w := newA11yTestWindow(t, func(w *gpui.Window) gpui.Element {
		inner := elements.NewDiv().AriaLabel("inner")
		elements.DivOnActionCapture(inner, func(a a11yOrderAction, win *gpui.Window) {
			order = append(order, "inner-capture")
		})
		elements.DivOnAction(inner, func(a a11yOrderAction, win *gpui.Window) {
			order = append(order, "inner-bubble")
		})
		outer := elements.NewDiv().AriaLabel("outer").Child(inner)
		elements.DivOnActionCapture(outer, func(a a11yOrderAction, win *gpui.Window) {
			order = append(order, "outer-capture")
		})
		elements.DivOnAction(outer, func(a a11yOrderAction, win *gpui.Window) {
			order = append(order, "outer-bubble")
		})
		return outer
	})
	order = nil
	w.DispatchAction(a11yOrderAction{})
	want := []string{"outer-capture", "inner-capture", "inner-bubble", "outer-bubble"}
	if len(order) != len(want) {
		t.Fatalf("dispatch order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("dispatch order = %v, want %v", order, want)
		}
	}
}

// TestTabIndexOrderingAndGroups checks that tab indexes order focus
// traversal (tab_index) and that a tab group resets the order of its
// children under the group's own position (tab_group).
func TestTabIndexOrderingAndGroups(t *testing.T) {
	a := gpui.NewFocusHandle()
	b := gpui.NewFocusHandle()
	group := gpui.NewFocusHandle()
	c := gpui.NewFocusHandle()
	d := gpui.NewFocusHandle()
	w := newA11yTestWindow(t, func(w *gpui.Window) gpui.Element {
		groupDiv := elements.NewDiv().
			TrackFocus(group).TabIndex(5).TabGroup("g").
			Children(
				elements.NewDiv().TrackFocus(c),
				elements.NewDiv().TrackFocus(d),
			)
		return elements.NewDiv().Children(
			elements.NewDiv().TrackFocus(b).TabIndex(10),
			groupDiv,
			elements.NewDiv().TrackFocus(a).TabIndex(0),
		)
	})
	// Index 0 first, then the group at 5 (its own stop, then its children in
	// paint order), then index 10.
	sequence := []gpui.FocusHandle{a, group, c, d, b}
	for i, want := range sequence {
		w.FocusNext()
		if got := w.Focused(); got != want {
			stops := w.RenderedTabStops()
			for j, s := range stops {
				t.Logf("stop %d: id=%v index=%d group=%v", j, s.Focus.FocusID(), s.Index, s.Group)
			}
			t.Fatalf("step %d: FocusNext reached %v, want %v", i, got.FocusID(), want.FocusID())
		}
	}
}
