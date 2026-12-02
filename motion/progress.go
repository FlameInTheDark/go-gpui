// Package motion implements a deterministic, time-sampled animation model:
// duration passes with easing, finite or infinite playback, spring sampling,
// and stateful animated values. Every sample is a pure function of elapsed
// time, so callers can evaluate motion at arbitrary timestamps.
package motion

import (
	"time"
)

// Progress is animation progress normalized to 0..1 before easing. Eased
// presentation progress may overshoot that range.
type Progress float32

const (
	// ProgressStart is the beginning of an animation.
	ProgressStart Progress = 0
	// ProgressEnd is the end of an animation.
	ProgressEnd Progress = 1
)

// ClampedProgress returns value clamped to the normalized range.
func ClampedProgress(value float32) Progress {
	return Progress(clamp01(value))
}

// EasedProgress returns an eased progress value without clamping. Easing
// curves may overshoot or undershoot.
func EasedProgress(value float32) Progress { return Progress(value) }

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// Get returns the underlying progress value.
func (p Progress) Get() float32 { return float32(p) }

// IsAtEnd reports whether presentation is exactly at one. This does not
// indicate whole-run completion; use MotionSample.IsComplete.
func (p Progress) IsAtEnd() bool { return p == ProgressEnd }

// Reversed mirrors progress around one (Progress.reversed).
func (p Progress) Reversed() Progress { return EasedProgress(1 - float32(p)) }

// Easing maps linear progress to eased progress. A zero Easing is the linear
// curve.
type Easing struct {
	fn func(float32) float32
}

// LinearEasing is the identity easing curve.
func LinearEasing(t float32) float32 { return t }

// NewEasing creates an easing function.
func NewEasing(fn func(float32) float32) Easing { return Easing{fn: fn} }

// DefaultEasing returns the linear easing curve.
func DefaultEasing() Easing { return Easing{} }

// Sample evaluates normalized progress without clamping the eased result.
func (e Easing) Sample(progress Progress) Progress {
	if e.fn == nil {
		return EasedProgress(progress.Get())
	}
	return EasedProgress(e.fn(progress.Get()))
}

// MotionPass is the duration and easing curve for one directional motion pass.
type MotionPass struct {
	duration time.Duration
	easing   Easing
}

// NewMotionPass creates a linear pass with the supplied duration.
func NewMotionPass(duration time.Duration) MotionPass {
	return MotionPass{duration: duration}
}

// WithEasing configures this pass's easing function.
func (p MotionPass) WithEasing(easing func(float32) float32) MotionPass {
	p.easing = NewEasing(easing)
	return p
}

// Duration returns this pass's duration.
func (p MotionPass) Duration() time.Duration { return p.duration }

// Easing returns this pass's easing function.
func (p MotionPass) Easing() Easing { return p.easing }

func (p MotionPass) durationNanos() uint64 {
	if p.duration <= 0 {
		return 0
	}
	return uint64(p.duration)
}

func (p MotionPass) localTime(elapsedNanos uint64) Progress {
	duration := p.durationNanos()
	if duration == 0 {
		return ProgressEnd
	}
	linear := float64(elapsedNanos) / float64(duration)
	return ClampedProgress(float32(linear))
}

// MotionPassOf creates a pass with an explicit easing curve.
func MotionPassOf(duration time.Duration, easing func(float32) float32) MotionPass {
	return NewMotionPass(duration).WithEasing(easing)
}
