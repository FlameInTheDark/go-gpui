package motion

import (
	"reflect"
	"time"

	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/geometry"
)

// LerpFunc interpolates from to at progress, where 0 is from and 1 is to.
// Progress may overshoot for non-monotonic easing.
type LerpFunc[T any] func(from, to T, progress float32) T

// EqualFunc reports whether two values are the same logical target.
type EqualFunc[T any] func(a, b T) bool

// AnimatedSample is a sampled animated value and its activity state.
type AnimatedSample[T any] struct {
	// Value is the interpolated value at the sampled time.
	Value T
	// IsActive reports whether another sample may produce a different value.
	IsActive bool
	// Progress is eased presentation progress between the interruption anchor
	// and logical target. It may overshoot 0..1.
	Progress Progress
}

// Animated is a logical value together with the state required to animate its
// changes.
type Animated[T any] struct {
	value           T
	initialValue    T
	lastValue       T
	motion          AnyMotion
	reverseProgress bool
	settledProgress *Progress
	startedAt       *time.Time
	lerp            LerpFunc[T]
	equal           EqualFunc[T]
}

// NewAnimated creates a completed animated value. A nil lerp treats every
// sample as the logical target; a nil equal falls back to reflect.DeepEqual.
func NewAnimated[T any](value T, m AnyMotion, lerp LerpFunc[T], equal EqualFunc[T]) *Animated[T] {
	if m == nil {
		m = DefaultMotion()
	}
	if equal == nil {
		equal = func(a, b T) bool { return reflect.DeepEqual(a, b) }
	}
	return &Animated[T]{
		value:        value,
		initialValue: value,
		lastValue:    value,
		motion:       m,
		lerp:         lerp,
		equal:        equal,
	}
}

// Value returns the logical target value.
func (a *Animated[T]) Value() T { return a.value }

func (a *Animated[T]) presentationProgress(progress Progress) Progress {
	if a.reverseProgress {
		return progress.Reversed()
	}
	return progress
}

// ProgressAt returns eased presentation progress without changing state. A
// value with no active or settled run is at end.
func (a *Animated[T]) ProgressAt(now time.Time) Progress {
	if a.startedAt == nil {
		if a.settledProgress != nil {
			return *a.settledProgress
		}
		return ProgressEnd
	}
	sample := a.motion.SampleAt(*a.startedAt, now)
	return a.presentationProgress(sample.Progress)
}

// Set updates the logical target using the current presentation as the
// interruption anchor.
func (a *Animated[T]) Set(value T, m AnyMotion, now time.Time) bool {
	return a.retarget(value, m, now, true)
}

// Restart updates the logical value and restarts from the initial value.
func (a *Animated[T]) Restart(value T, m AnyMotion, now time.Time) bool {
	return a.retarget(value, m, now, false)
}

func (a *Animated[T]) retarget(value T, m AnyMotion, now time.Time, continuous bool) bool {
	if a.equal(a.value, value) {
		return false
	}
	if m == nil {
		m = DefaultMotion()
	}
	current := a.sample(now)
	if continuous {
		a.lastValue = current.Value
	} else {
		a.lastValue = a.initialValue
	}
	a.value = value
	a.motion = m
	// Reverse-first playback uses the opposite interpolation axis.
	a.reverseProgress = m.StartsInReverse()
	a.settledProgress = nil
	a.startedAt = &now
	return true
}

// JumpTo sets the logical and sampled value without animation.
func (a *Animated[T]) JumpTo(value T) {
	a.value = value
	a.lastValue = value
	a.settledProgress = nil
	a.startedAt = nil
}

// AdoptCompletedTarget aligns an inactive END presentation with its logical
// target, preventing a jump on a later retarget.
func (a *Animated[T]) AdoptCompletedTarget() {
	if a.startedAt == nil && a.settledProgress != nil && *a.settledProgress == ProgressEnd {
		a.lastValue = a.value
		a.settledProgress = nil
	}
}

// Reset restores the value used to initialize this animation.
func (a *Animated[T]) Reset() {
	a.value = a.initialValue
	a.lastValue = a.initialValue
	a.settledProgress = nil
	a.startedAt = nil
}

// Sample evaluates the interpolated value at the supplied time.
func (a *Animated[T]) Sample(now time.Time) AnimatedSample[T] {
	return a.sample(now)
}

func (a *Animated[T]) sample(now time.Time) AnimatedSample[T] {
	if a.startedAt == nil {
		progress := ProgressEnd
		if a.settledProgress != nil {
			progress = *a.settledProgress
		}
		return AnimatedSample[T]{Value: a.lastValue, IsActive: false, Progress: progress}
	}

	sample := a.motion.SampleAt(*a.startedAt, now)
	progress := a.presentationProgress(sample.Progress)
	value := a.interpolate(a.lastValue, a.value, progress.Get())
	if !sample.IsActive {
		a.lastValue = value
		a.settledProgress = &progress
		a.startedAt = nil
	}
	return AnimatedSample[T]{Value: value, IsActive: sample.IsActive, Progress: progress}
}

func (a *Animated[T]) interpolate(from, to T, progress float32) T {
	if a.lerp == nil {
		return to
	}
	return a.lerp(from, to, progress)
}

// ScaleBy multiplies both the interruption anchor and logical target, preserving
// in-flight progress when the coordinate space changes.
func (a *Animated[T]) ScaleBy(ratio float32, scale func(T, float32) T) {
	a.lastValue = scale(a.lastValue, ratio)
	a.value = scale(a.value, ratio)
}

// Common lerp helpers.

// LerpFloat interpolates float32 values.
func LerpFloat(from, to, progress float32) float32 { return from + (to-from)*progress }

// LerpPixels interpolates pixel values.
func LerpPixels(from, to geometry.Pixels, progress float32) geometry.Pixels {
	return from.Add(to.Sub(from).MulScalar(progress))
}

// LerpHsla interpolates colors in sRGB space, matching Lerp for
// Hsla.
func LerpHsla(from, to gc.Hsla, progress float32) gc.Hsla {
	if progress <= 0 {
		return from
	}
	if progress >= 1 {
		return to
	}
	a := from.ToRgb()
	b := to.ToRgb()
	return gc.Rgba{
		R: LerpFloat(a.R, b.R, progress),
		G: LerpFloat(a.G, b.G, progress),
		B: LerpFloat(a.B, b.B, progress),
		A: LerpFloat(a.A, b.A, progress),
	}.Hsla()
}

// NewFloatAnimated creates an animated float32.
func NewFloatAnimated(value float32, m AnyMotion) *Animated[float32] {
	return NewAnimated(value, m, LerpFloat, nil)
}

// NewPixelsAnimated creates an animated pixel length.
func NewPixelsAnimated(value geometry.Pixels, m AnyMotion) *Animated[geometry.Pixels] {
	return NewAnimated(value, m, LerpPixels, nil)
}

// NewHslaAnimated creates an animated color.
func NewHslaAnimated(value gc.Hsla, m AnyMotion) *Animated[gc.Hsla] {
	return NewAnimated(value, m, LerpHsla, func(a, b gc.Hsla) bool { return a == b })
}

// TransitionState is the animated value stored by transitions.
type TransitionState[T any] = Animated[T]

type transitionCache[T any] struct {
	value    T
	hasValue bool
	progress Progress
	active   bool
}

// Transition animates a value from its previous goal to a new goal using a
// duration motion. It caches one sample per frame.
// Transition.
type Transition[T any] struct {
	motion     Motion
	state      *Animated[T]
	continuous bool
	cache      transitionCache[T]
}

// NewTransition creates a transition over an existing animated state.
func NewTransition[T any](state *Animated[T], m Motion) *Transition[T] {
	return &Transition[T]{motion: m, state: state, continuous: true}
}

// WithEasing sets the forward pass easing curve and clears the frame cache.
func (t *Transition[T]) WithEasing(easing func(float32) float32) *Transition[T] {
	t.motion = t.motion.WithEasing(easing)
	t.ClearCache()
	return t
}

// Continuous sets whether goal updates continue from the current value (true)
// or restart from the initial value (false).
func (t *Transition[T]) Continuous(continuous bool) *Transition[T] {
	t.continuous = continuous
	return t
}

// ClearCache drops the cached sample so the next evaluation resamples.
func (t *Transition[T]) ClearCache() { t.cache = transitionCache[T]{} }

func (t *Transition[T]) sample(now time.Time) transitionCache[T] {
	if !t.cache.hasValue {
		sample := t.state.Sample(now)
		t.cache = transitionCache[T]{
			value:    sample.Value,
			hasValue: true,
			progress: sample.Progress,
			active:   sample.IsActive,
		}
	}
	return t.cache
}

// Evaluate returns the current interpolated value and whether animation is
// still active.
func (t *Transition[T]) Evaluate(now time.Time) (T, bool) {
	sample := t.sample(now)
	return sample.value, sample.active
}

// ReadGoal returns the transition's logical target.
func (t *Transition[T]) ReadGoal() T { return t.state.Value() }

// ReadCache returns the cached value if this frame has sampled one.
func (t *Transition[T]) ReadCache() (T, bool) {
	return t.cache.value, t.cache.hasValue
}

// EvaluateDelta returns eased presentation progress, sampling if needed.
func (t *Transition[T]) EvaluateDelta(now time.Time) float32 {
	if t.cache.hasValue {
		return t.cache.progress.Get()
	}
	return t.state.ProgressAt(now).Get()
}

// Update applies update to a copy of the goal and retargets when it changes.
func (t *Transition[T]) Update(update func(*T), now time.Time) bool {
	value := t.state.Value()
	update(&value)
	var changed bool
	if t.continuous {
		changed = t.state.Set(value, t.motion, now)
	} else {
		changed = t.state.Restart(value, t.motion, now)
	}
	if changed {
		t.ClearCache()
	}
	return changed
}

// JumpTo sets the transition to target without animation.
func (t *Transition[T]) JumpTo(target T) {
	t.state.JumpTo(target)
	t.ClearCache()
}

// ScaleBy scales the transition's anchor and goal by ratio.
func (t *Transition[T]) ScaleBy(ratio float32, scale func(T, float32) T) {
	t.state.ScaleBy(ratio, scale)
	t.ClearCache()
}

// Reset restores the initial value and clears progress.
func (t *Transition[T]) Reset() {
	t.state.Reset()
	t.ClearCache()
}
