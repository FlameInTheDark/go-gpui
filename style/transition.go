package style

// TransitionProperty selects which style properties a [Transition] animates
// (Style.transition per-property filtering).
type TransitionProperty uint8

const (
	// TransitionColor animates the background color.
	TransitionColor TransitionProperty = 1 << iota
	// TransitionBorderColor animates the border color.
	TransitionBorderColor
	// TransitionTextColor animates the text (foreground) color, applied to
	// descendant text as well.
	TransitionTextColor
	// TransitionOpacity animates the element opacity.
	TransitionOpacity
)

// Transition describes a state-change animation: when the resolved value of
// one of the listed properties changes (for example because a hover or
// active refinement starts applying), the color interpolates from the
// previously painted value to the new one over DurationMS using Easing.
// Attach it with [StyleRefinement.SetTransition] or [elements.Div.Transition]
// (Style.transition).
type Transition struct {
	// DurationMS is the animation length in milliseconds. A transition with
	// DurationMS <= 0 is disabled ([Transition.Enabled] reports false).
	DurationMS int64
	// Easing maps normalized progress (0..1) to the interpolated progress.
	// When nil the default ease-in-out curve is used.
	Easing func(float32) float32
	// Properties selects the animated properties (bitwise or of
	// [TransitionProperty] values). Zero animates nothing.
	Properties TransitionProperty
}

// Enabled reports whether the transition has a duration and at least one
// property.
func (t Transition) Enabled() bool {
	return t.DurationMS > 0 && t.Properties != 0
}

// SetTransition attaches a transition to the refinement.
func (r *StyleRefinement) SetTransition(t Transition) *StyleRefinement {
	r.transitionVal = t
	r.Transition = &r.transitionVal
	return r
}
