package elements

import (
	"time"

	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/gpui"
	"github.com/FlameInTheDark/go-gpui/style"
)

// This file implements the paint-time color transitions for Div
// (Style.transition + InterpolatedStyle): when a [style.Transition]
// is attached and the resolved hover/active colors change, the affected
// colors interpolate from the previously painted values to the new ones
// over the transition duration.

// transColors snapshots the three transitionable colors of a resolved style.
// The on flags mark channels that participate (a solid color exists on both
// the previous and the current style).
type transColors struct {
	bg        gc.Hsla
	border    gc.Hsla
	text      gc.Hsla
	bgOn      bool
	borderOn  bool
	textOn    bool
	opacity   float32
	opacityOn bool
}

// applyTransition folds the transition into the frame's resolved style st
// (base + state refinements already applied by computeStyle). It returns
// the interpolated text color while the text channel animates; Div pushes
// it over its text refinement so descendant text paints with it. The
// per-element transition state lives in the interactive element state, so
// it survives across frames like hover/scroll state.
func (d *Div) applyTransition(w *gpui.Window, state *interactiveState, st *style.Style) (textOverride *gc.Hsla) {
	if d.st == nil {
		return nil
	}
	t := d.st.Transition
	if t == nil || !t.Enabled() {
		return nil
	}
	target := resolveTransColors(st, t.Properties)
	if !state.transHasSig {
		// First frame: adopt the resolved colors without animating (the
		// initial paint does not animate).
		state.transSig = target
		state.transApplied = target
		state.transHasSig = true
		return nil
	}
	if target != state.transSig {
		// The state colors changed: animate from the last painted colors.
		state.transFrom = state.transApplied
		state.transSig = target
		state.transStartMS = w.NowMilliseconds()
		state.transActive = true
	}
	if !state.transActive {
		return nil
	}

	elapsed := w.NowMilliseconds() - state.transStartMS
	if elapsed < 0 {
		elapsed = 0
	}
	p := float32(elapsed) / float32(t.DurationMS)
	if p > 1 {
		p = 1
	}
	e := p
	if t.Easing != nil {
		e = t.Easing(p)
	}
	if e < 0 {
		e = 0
	} else if e > 1 {
		e = 1
	}

	if state.transFrom.bgOn && target.bgOn {
		c := lerpHsla(state.transFrom.bg, target.bg, e)
		bg := gc.SolidBackground(c)
		st.Background = &bg
		state.transApplied.bg = c
		state.transApplied.bgOn = true
	} else {
		state.transApplied.bg = target.bg
		state.transApplied.bgOn = target.bgOn
	}
	if state.transFrom.borderOn && target.borderOn {
		c := lerpHsla(state.transFrom.border, target.border, e)
		st.BorderColor = &c
		state.transApplied.border = c
		state.transApplied.borderOn = true
	} else {
		state.transApplied.border = target.border
		state.transApplied.borderOn = target.borderOn
	}
	if state.transFrom.textOn && target.textOn {
		c := lerpHsla(state.transFrom.text, target.text, e)
		st.Text.Color = c
		textOverride = &c
		state.transApplied.text = c
		state.transApplied.textOn = true
	} else {
		state.transApplied.text = target.text
		state.transApplied.textOn = target.textOn
	}
	if state.transFrom.opacityOn && target.opacityOn {
		o := state.transFrom.opacity + (target.opacity-state.transFrom.opacity)*e
		st.Opacity = &o
		state.transApplied.opacity = o
		state.transApplied.opacityOn = true
	} else {
		state.transApplied.opacity = target.opacity
		state.transApplied.opacityOn = target.opacityOn
	}

	if p >= 1 {
		state.transActive = false
		return textOverride
	}
	// Keep the frames coming only while the animation runs (the schedule
	// must not fight Refresh loops once the target color settled).
	scheduleTransitionFrame(w, t.DurationMS-elapsed)
	return textOverride
}

// scheduleTransitionFrame requests the next animation frame. OnNextFrame
// drives hosts that draw manually (callbacks run at the next Draw); hosts
// with a dispatcher additionally get a vsync-sized timer, because the
// window clears its dirty flag at frame end and would otherwise not redraw
// on its own.
func scheduleTransitionFrame(w *gpui.Window, remainingMS int64) {
	w.OnNextFrame(func(*gpui.Window) {})
	if !w.CanScheduleTimers() {
		return
	}
	delay := time.Duration(remainingMS) * time.Millisecond
	if delay > 16*time.Millisecond {
		delay = 16 * time.Millisecond
	}
	if delay < time.Millisecond {
		delay = time.Millisecond
	}
	w.ScheduleAfter(delay, func(win *gpui.Window) { win.ScheduleFrame() })
}

// resolveTransColors reads the transitionable colors from the resolved
// style for the properties enabled in the transition. Only solid
// backgrounds participate (gradients snap instead of animating).
func resolveTransColors(st *style.Style, props style.TransitionProperty) transColors {
	var out transColors
	if props&style.TransitionColor != 0 && st.Background != nil && st.Background.Tag == gc.BackgroundTagSolid {
		out.bg = st.Background.Solid
		out.bgOn = true
	}
	if props&style.TransitionBorderColor != 0 && st.BorderColor != nil {
		out.border = *st.BorderColor
		out.borderOn = true
	}
	if props&style.TransitionTextColor != 0 {
		out.text = st.Text.Color
		out.textOn = true
	}
	if props&style.TransitionOpacity != 0 && st.Opacity != nil {
		out.opacity = *st.Opacity
		out.opacityOn = true
	}
	return out
}

// lerpHsla interpolates two colors channel-wise; the hue takes the shortest
// path around the color wheel (h in turns [0, 1)).
func lerpHsla(from, to gc.Hsla, t float32) gc.Hsla {
	dh := to.H - from.H
	if dh > 0.5 {
		dh -= 1
	} else if dh < -0.5 {
		dh += 1
	}
	h := from.H + dh*t
	if h < 0 {
		h += 1
	} else if h >= 1 {
		h -= 1
	}
	return gc.Hsla{
		H: h,
		S: from.S + (to.S-from.S)*t,
		L: from.L + (to.L-from.L)*t,
		A: from.A + (to.A-from.A)*t,
	}
}
