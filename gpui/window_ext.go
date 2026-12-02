package gpui

import (
	"sort"

	"github.com/FlameInTheDark/go-gpui/app"
	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/layout"
	"github.com/FlameInTheDark/go-gpui/render"
	"github.com/FlameInTheDark/go-gpui/style"
)

// This file adds Window APIs for frame scheduling, titles, paint layers,
// strikethrough, element namespaces and invalidation state.

// OnNextFrame schedules f to run at the start of the next draw.
// Use it to drive per-frame animations: it also wakes the platform frame
// source, so an idle window redraws without waiting for input.
func (w *Window) OnNextFrame(f func(w *Window)) {
	w.nextFrameCallbacks = append(w.nextFrameCallbacks, f)
	w.dirty = true
	w.requestFrameSoon()
}

// RequestAnimationFrame is an alias of OnNextFrame matching the browser API
// naming.
func (w *Window) RequestAnimationFrame(f func(w *Window)) { w.OnNextFrame(f) }

// runNextFrameCallbacks drains scheduled callbacks at draw start.
func (w *Window) runNextFrameCallbacks() {
	if len(w.nextFrameCallbacks) == 0 {
		return
	}
	cbs := w.nextFrameCallbacks
	w.nextFrameCallbacks = nil
	for _, f := range cbs {
		f(w)
	}
}

// SetWindowTitle sets the platform window title.
func (w *Window) SetWindowTitle(title string) { w.plat.SetTitle(title) }

// WindowTitle returns the platform window title.
func (w *Window) WindowTitle() string { return w.plat.Title() }

// IsDirty reports a pending redraw (window.is_dirty).
func (w *Window) IsDirty() bool { return w.dirty }

// NotDrawing reports whether no draw is in progress.
func (w *Window) NotDrawing() bool { return w.drawPhase == PhaseNone }

// Refresh marks the window dirty (window.refresh). The
// invalidator also wakes the platform frame source when a clean window
// becomes dirty; this implementation posts one coalesced frame to the platform
// dispatcher, so idle animations keep running without pointer input. Without
// a dispatcher (headless hosts) the window stays dirty until the host calls
// [Window.Draw], which keeps tests and benchmarks deterministic.
func (w *Window) Refresh() {
	w.dirty = true
	w.requestFrameSoon()
}

// requestFrameSoon asks the platform event loop to run another frame. At most
// one request is in flight at a time; the posted callback re-checks the dirty
// flag so redundant refreshes between two frames coalesce. Calls during a
// draw are ignored: the running frame owns the timeline and per-frame
// schedulers (timers/next-frame callbacks) request the following frame.
//
// It reports whether the frame was posted. Without a main-thread dispatcher
// (headless hosts, single-threaded embedders) it reports false so callers can
// fall back to a synchronous Draw.
func (w *Window) requestFrameSoon() bool {
	if w.drawPhase != PhaseNone {
		return false
	}
	post := w.mainDispatch
	if post == nil {
		if !app.MainDispatcherInstalled() {
			return false
		}
		post = app.DispatchOnMainThread
	}
	if !w.framePosted.CompareAndSwap(false, true) {
		// Another refresh already scheduled the next frame.
		return true
	}
	post(func() {
		w.framePosted.Store(false)
		w.invalidator.DrawIfDirty()
	})
	return true
}

// ElementTableSize reports the number of tracked element-to-layout-node
// entries (a test/telemetry hook). The table is rebuilt every frame; a
// count that grows across frames is a leak.
func (w *Window) ElementTableSize() int { return len(w.elementNode) }

// IsFocused reports whether the window's platform window is active.
func (w *Window) IsFocused() bool { return w.plat.IsActive() }

// ComputeElementLayout lays an element out as an independent root within
// the given definite size (layout_as_root). Returns the layout
// node, which the caller passes to PrepaintElementAt.
func (w *Window) ComputeElementLayout(e Element, size geometry.Size[geometry.Pixels]) LayoutID {
	node := w.RequestLayoutElement(e)
	w.layoutTree.ComputeLayout(layout.Node(node), layout.DefiniteAvailable(
		size.Width.AsF32(), size.Height.AsF32()))
	w.SetNodeFor(e, node)
	return node
}

// IsWindowActive reports whether the window is the active window.
func (w *Window) IsWindowActive() bool { return w.plat.IsActive() }

// LastInputWasKeyboard reports the last input source.
func (w *Window) LastInputWasKeyboard() bool { return w.lastInputKeyboard }

// LineHeight returns the current text style's line height.
func (w *Window) LineHeight() geometry.Pixels {
	return geometry.Px(w.textStyle.LineHeightInPixels(w.RemSize()))
}

// TextSize returns the current font size.
func (w *Window) TextSize() geometry.Pixels {
	return w.textStyle.FontSize.ToPixels(w.RemSize())
}

// PaintLayer opens a paint layer: primitives painted until the returned
// close func draw above everything painted before the layer opened (
// window.paint_layer).
func (w *Window) PaintLayer() func() {
	w.nextFrame.scene.PushLayer()
	return w.nextFrame.scene.PopLayer
}

// PaintStrikethrough paints a strikethrough line (
// window.paint_strikethrough).
func (w *Window) PaintStrikethrough(origin geometry.Point[geometry.Pixels], width, thickness geometry.Pixels, st style.UnderlineStyle) {
	// The strike line runs at half the ascent of the line.
	w.PaintUnderline(origin, width, thickness, st)
}

// elementNamespace namespaces element ids (with_element_namespace):
// ids pushed inside f are prefixed, so the same id in sibling lists does not
// collide.
func (w *Window) WithElementNamespace(ns ElementId, f func()) {
	if ns.IsZero() {
		f()
		return
	}
	w.idPath.push(ns)
	defer w.idPath.pop()
	f()
}

// RenderedScene returns the last presented scene (
// window.rendered_scene).
func (w *Window) RenderedScene() *render.Scene { return w.renderedFrame.scene }

// PaintedQuads returns the current frame's quads (
// window.painted_quads, used by tests).
func (w *Window) PaintedQuads() []render.Quad { return w.renderedFrame.scene.Quads }

// PaintedUnderlines returns the current frame's underlines.
func (w *Window) PaintedUnderlines() []render.Underline { return w.renderedFrame.scene.Underlines }

// RenderedHitboxes returns the last presented frame's hitboxes (used by tests
// and example verification tooling to locate interactive elements).
func (w *Window) RenderedHitboxes() []Hitbox { return w.renderedFrame.hitboxes }

// RenderedTabStops returns the last presented frame's tab stops in
// registration order (rendered_frame.tab_stops; exposed for tests
// and focus-order diagnostics). Use FocusNext/FocusPrev for traversal.
func (w *Window) RenderedTabStops() []TabStop { return w.renderedFrame.tabStops }

// HitTestIDs returns the hitbox ids under a position, front-to-back (
// Frame.hit_test result ids, exposed for tests).
func (w *Window) HitTestIDs(position geometry.Point[geometry.Pixels]) []HitboxID {
	return w.hitTestOf(w.renderedFrame.hitboxes, position).ids
}

// sortFrames is a helper kept for API symmetry.
func sortFrames[T any](s []T, less func(a, b T) bool) {
	sort.SliceStable(s, func(i, j int) bool { return less(s[i], s[j]) })
}
