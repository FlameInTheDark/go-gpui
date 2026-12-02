package motion

import (
	"time"

	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/spring"
)

// Target describes how a one-dimensional spring coordinate maps to a richer
// output value (SpringTarget). Scalar projects a target into the
// spring's coordinate space; Resolve projects a spring coordinate back into
// the animated output.
type Target[T any] struct {
	Scalar  func(T) float32
	Resolve func(T, float32) T
}

// FloatTarget targets a float32.
func FloatTarget() Target[float32] {
	return Target[float32]{
		Scalar:  func(v float32) float32 { return v },
		Resolve: func(_ float32, v float32) float32 { return v },
	}
}

// PixelsTarget targets a pixel length.
func PixelsTarget() Target[geometry.Pixels] {
	return Target[geometry.Pixels]{
		Scalar:  func(v geometry.Pixels) float32 { return v.AsF32() },
		Resolve: func(_ geometry.Pixels, v float32) geometry.Pixels { return geometry.Px(v) },
	}
}

// BoolTarget targets a boolean, resolving into an unbounded animation phase
// where 0 is false and 1 is true.
func BoolTarget() Target[bool] {
	return Target[bool]{
		Scalar: func(v bool) float32 {
			if v {
				return 1
			}
			return 0
		},
		Resolve: func(_ bool, v float32) bool { return v >= 1 },
	}
}

// SpringAnimation is the configuration for an element driven by a stateful
// spring (SpringAnimation).
type SpringAnimation[T any] struct {
	Motion   Motion
	Target   T
	Initial  *float32
	Playback spring.SpringPlayback
	Spec     Target[T]
}

// NewSpringAnimation creates a spring animation builder.
func NewSpringAnimation[T any](config spring.Config, target T, spec Target[T]) *SpringAnimation[T] {
	return &SpringAnimation[T]{
		Motion:   Spring(config),
		Target:   target,
		Playback: spring.SpringRunning,
		Spec:     spec,
	}
}

// WithEpsilon sets the settling tolerance in the target's scalar coordinate
// space.
func (a *SpringAnimation[T]) WithEpsilon(epsilon float32) *SpringAnimation[T] {
	a.Motion = a.Motion.WithEpsilon(epsilon)
	return a
}

// WithPlayback sets how the spring advances or resolves its value.
func (a *SpringAnimation[T]) WithPlayback(playback spring.SpringPlayback) *SpringAnimation[T] {
	a.Playback = playback
	return a
}

// From sets the coordinate used when the element has no prior spring state.
func (a *SpringAnimation[T]) From(initial T) *SpringAnimation[T] {
	v := a.Spec.Scalar(initial)
	a.Initial = &v
	return a
}

// SpringAnimator is the runtime state for a SpringAnimation. It preserves
// position and velocity across retargets and advances with wall-clock deltas.
type SpringAnimator[T any] struct {
	anim      *SpringAnimation[T]
	state     spring.State
	target    float32
	config    spring.Config
	initial   float32
	updatedAt time.Time
	started   bool
}

// NewSpringAnimator creates runtime state for an animation. If the animation
// has no explicit initial coordinate, it starts at its target.
func NewSpringAnimator[T any](animation *SpringAnimation[T], now time.Time) *SpringAnimator[T] {
	target := animation.Spec.Scalar(animation.Target)
	initial := target
	if animation.Initial != nil {
		initial = *animation.Initial
	}
	return &SpringAnimator[T]{
		anim:      animation,
		state:     spring.State{Position: initial},
		target:    target,
		config:    animation.Motion.Config(),
		initial:   initial,
		updatedAt: now,
	}
}

// State returns the current spring position and velocity.
func (r *SpringAnimator[T]) State() spring.State { return r.state }

// SetTarget retargets the animation while preserving position and velocity.
func (r *SpringAnimator[T]) SetTarget(target T, now time.Time) {
	r.target = r.anim.Spec.Scalar(target)
	r.anim.Target = target
	r.updatedAt = now
}

// Step advances the spring to now and returns the resolved value and whether
// it has settled.
func (r *SpringAnimator[T]) Step(now time.Time) (T, bool) {
	elapsed := now.Sub(r.updatedAt)
	if elapsed < 0 {
		elapsed = 0
	}
	switch r.anim.Playback {
	case spring.SpringRunning:
		r.state = r.config.Step(r.state, r.target, elapsed)
	case spring.SpringPaused, spring.SpringStopped, spring.SpringCompleted, spring.SpringCancelled:
		// Handled below.
	}

	r.config = r.anim.Motion.Config()
	r.target = r.anim.Spec.Scalar(r.anim.Target)

	done := false
	switch r.anim.Playback {
	case spring.SpringRunning:
		done = r.config.IsSettled(r.state, r.target, r.anim.Motion.Epsilon())
		if done {
			r.state = spring.State{Position: r.target}
		}
	case spring.SpringPaused:
		done = true
	case spring.SpringStopped:
		r.state.Velocity = 0
		done = true
	case spring.SpringCompleted:
		r.state = spring.State{Position: r.target}
		done = true
	case spring.SpringCancelled:
		r.state = spring.State{Position: r.initial}
		done = true
	}
	r.updatedAt = now
	return r.anim.Spec.Resolve(r.anim.Target, r.state.Position), done
}
