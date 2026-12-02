package motion

import (
	"time"

	"github.com/FlameInTheDark/go-gpui/spring"
)

// Iterations is the number of passes in a playback run. The zero value is one
// finite iteration.
type Iterations struct {
	count   uint32
	forever bool
}

// FiniteIterations returns a finite iteration policy. Counts below one are
// treated as one so the iteration count is never zero.
func FiniteIterations(count uint32) Iterations {
	if count == 0 {
		count = 1
	}
	return Iterations{count: count}
}

// DefaultIterations is one finite pass.
func DefaultIterations() Iterations { return FiniteIterations(1) }

// ForeverIterations repeats until the owner stops playback.
func ForeverIterations() Iterations { return Iterations{forever: true} }

// IsForever reports whether playback is unbounded.
func (i Iterations) IsForever() bool { return i.forever }

// Count returns the finite iteration count (1 when forever).
func (i Iterations) Count() uint32 {
	if i.forever || i.count == 0 {
		return 1
	}
	return i.count
}

// Direction is the configured direction of successive iterations.
type Direction uint8

const (
	// DirectionForward travels origin to target on every iteration.
	DirectionForward Direction = iota
	// DirectionReverse travels target to origin on every iteration.
	DirectionReverse
	// DirectionAlternate begins forward, then alternates.
	DirectionAlternate
	// DirectionAlternateReverse begins reverse, then alternates.
	DirectionAlternateReverse
)

// PassDirection is the direction of the pass selected for a sample.
type PassDirection uint8

const (
	// PassForward runs origin to target.
	PassForward PassDirection = iota
	// PassReverse runs target to origin.
	PassReverse
)

// Pass returns the pass direction for a zero-based iteration index.
func (d Direction) Pass(iteration uint64) PassDirection {
	switch d {
	case DirectionReverse:
		return PassReverse
	case DirectionAlternate:
		if iteration%2 == 0 {
			return PassForward
		}
		return PassReverse
	case DirectionAlternateReverse:
		if iteration%2 == 0 {
			return PassReverse
		}
		return PassForward
	default:
		return PassForward
	}
}

// Playback combines the iteration count and configured direction of a run.
type Playback struct {
	iterations Iterations
	direction  Direction
}

// NewPlayback creates a playback policy.
func NewPlayback(iterations Iterations, direction Direction) Playback {
	return Playback{iterations: iterations, direction: direction}
}

// DefaultPlayback is one forward iteration.
func DefaultPlayback() Playback { return NewPlayback(DefaultIterations(), DirectionForward) }

// Iterations returns the configured iteration policy.
func (p Playback) Iterations() Iterations { return p.iterations }

// Direction returns the configured direction.
func (p Playback) Direction() Direction { return p.direction }

// MotionExtent is the total configured playback extent, including delay.
type MotionExtent struct {
	finite   bool
	duration time.Duration
}

// FiniteExtent returns a finite playback extent.
func FiniteExtent(d time.Duration) MotionExtent { return MotionExtent{finite: true, duration: d} }

// InfiniteExtent returns an unbounded playback extent.
func InfiniteExtent() MotionExtent { return MotionExtent{} }

// IsInfinite reports whether playback has no configured end.
func (e MotionExtent) IsInfinite() bool { return !e.finite }

// Duration returns the finite duration and true, or zero and false when
// infinite.
func (e MotionExtent) Duration() (time.Duration, bool) { return e.duration, e.finite }

// MotionPhase is the lifecycle state of a sampled run.
type MotionPhase uint8

const (
	// MotionDelayed means the initial delay has not elapsed.
	MotionDelayed MotionPhase = iota
	// MotionPlaying means playback is in progress.
	MotionPlaying
	// MotionCompleted means every finite iteration elapsed, or a spring
	// reached its settling cutoff.
	MotionCompleted
	// MotionInactive means infinite playback cannot change presentation
	// because every applicable pass has zero length.
	MotionInactive
)

// MotionSample is the result of evaluating motion at a point in time.
type MotionSample struct {
	// Progress is eased presentation progress, which may overshoot 0..1.
	Progress Progress
	// LocalTime is uneased normalized time within the active pass.
	LocalTime Progress
	// Iteration is the zero-based duration iteration index.
	Iteration uint64
	// Direction is the resolved direction of the active pass.
	Direction PassDirection
	// Phase is the whole-run lifecycle state.
	Phase MotionPhase
	// IsActive reports whether another sample may produce a different value.
	IsActive bool
}

// IsComplete reports whether the entire finite run has completed.
func (s MotionSample) IsComplete() bool { return s.Phase == MotionCompleted }

// IsAtEnd reports whether eased presentation is exactly at one.
func (s MotionSample) IsAtEnd() bool { return s.Progress.IsAtEnd() }

// AnyMotion is a duration or spring motion that can be sampled through one
// interface.
type AnyMotion interface {
	Sample(elapsed time.Duration) MotionSample
	SampleAt(startedAt, now time.Time) MotionSample
	StartsInReverse() bool
}

// Duration motion constructors.

// Kind discriminates the description backing a Motion.
type Kind uint8

const (
	// KindDuration runs for a fixed duration and playback policy.
	KindDuration Kind = iota
	// KindSpring runs until its spring settles.
	KindSpring
)

// SpringDescription is the configuration for a settling spring motion.
type SpringDescription struct {
	Config  spring.Config
	Epsilon float32
}

// Motion is a duration or spring motion. Create duration motion with New and
// spring motion with Spring.
type Motion struct {
	kind Kind

	forward  MotionPass
	reverse  *MotionPass
	delay    time.Duration
	playback Playback

	springConfig spring.Config
	epsilon      float32
	settleAfter  time.Duration
}

// New creates one linear duration pass (Motion.new).
func New(duration time.Duration) Motion {
	return Motion{
		kind:     KindDuration,
		forward:  NewMotionPass(duration),
		playback: DefaultPlayback(),
	}
}

// DefaultMotion is a zero-duration duration motion, which resolves
// immediately.
func DefaultMotion() Motion { return New(0) }

// Spring creates a spring motion that runs until it settles (
// Motion.spring).
func Spring(config spring.Config) Motion {
	epsilon := spring.DefaultEpsilon
	return Motion{
		kind:         KindSpring,
		springConfig: config,
		epsilon:      epsilon,
		settleAfter:  config.SettleTime(spring.State{}, 1, epsilon),
	}
}

// NewSpringMotion is an alias for Spring.
func NewSpringMotion(config spring.Config) Motion { return Spring(config) }

// Kind returns the description kind.
func (m Motion) Kind() Kind { return m.kind }

// WithEasing configures the forward pass easing curve. Alternating motion
// without an explicit reverse pass reuses this curve backwards.
func (m Motion) WithEasing(easing func(float32) float32) Motion {
	m.forward.easing = NewEasing(easing)
	return m
}

// WithSpring replaces easing with a spring sampled over this motion's
// duration. Use Spring for a spring that settles and preserves velocity across
// retargets.
func (m Motion) WithSpring(config spring.Config) Motion {
	duration := m.forward.duration
	m.forward.easing = NewEasing(func(progress float32) float32 {
		if progress <= 0 {
			return 0
		}
		if progress >= 1 {
			return 1
		}
		return config.Step(spring.State{}, 1, time.Duration(float64(progress)*float64(duration))).Position
	})
	return m
}

// WithForwardPass replaces the forward pass.
func (m Motion) WithForwardPass(pass MotionPass) Motion {
	m.forward = pass
	return m
}

// WithReversePass configures the pass used for backward legs.
func (m Motion) WithReversePass(pass MotionPass) Motion {
	m.reverse = &pass
	return m
}

// WithDelay delays the start of playback once per run.
func (m Motion) WithDelay(delay time.Duration) Motion {
	m.delay = delay
	return m
}

// Iterations sets the total number of iterations, including the first. Zero is
// treated as one.
func (m Motion) Iterations(iterations uint32) Motion {
	m.playback.iterations = FiniteIterations(iterations)
	return m
}

// RepeatForever repeats this motion indefinitely.
func (m Motion) RepeatForever() Motion {
	m.playback.iterations = ForeverIterations()
	return m
}

// Alternate alternates forward and backward iterations.
func (m Motion) Alternate() Motion {
	m.playback.direction = DirectionAlternate
	return m
}

// Direction configures the direction of playback iterations.
func (m Motion) WithDirection(direction Direction) Motion {
	m.playback.direction = direction
	return m
}

// WithPlayback replaces the playback policy.
func (m Motion) WithPlayback(playback Playback) Motion {
	m.playback = playback
	return m
}

// ForwardPass returns the forward pass.
func (m Motion) ForwardPass() MotionPass { return m.forward }

// ReversePass returns the explicitly configured reverse pass, if any.
func (m Motion) ReversePass() (MotionPass, bool) {
	if m.reverse == nil {
		return MotionPass{}, false
	}
	return *m.reverse, true
}

// Delay returns the initial delay applied once per run.
func (m Motion) Delay() time.Duration { return m.delay }

// Playback returns the iteration and direction policy.
func (m Motion) Playback() Playback { return m.playback }

// Config returns the spring configuration (KindSpring only).
func (m Motion) Config() spring.Config { return m.springConfig }

// Epsilon returns the spring settling tolerance (KindSpring only).
func (m Motion) Epsilon() float32 { return m.epsilon }

// WithEpsilon sets the spring settling tolerance and recomputes the settling
// cutoff.
func (m Motion) WithEpsilon(epsilon float32) Motion {
	if !(epsilon > 0) {
		epsilon = spring.DefaultEpsilon
	}
	m.epsilon = epsilon
	m.settleAfter = m.springConfig.SettleTime(spring.State{}, 1, epsilon)
	return m
}

func (m Motion) reversePassOrForward() MotionPass {
	if m.reverse != nil {
		return *m.reverse
	}
	return m.forward
}

func (m Motion) pass(direction PassDirection) MotionPass {
	if direction == PassReverse {
		return m.reversePassOrForward()
	}
	return m.forward
}

func (m Motion) finiteDurationNanos(iterations uint32) (uint64, bool) {
	iterationsN := uint64(iterations)
	forward := m.forward.durationNanos()
	reverse := m.reversePassOrForward().durationNanos()
	switch m.playback.direction {
	case DirectionForward:
		return mulOK(forward, iterationsN)
	case DirectionReverse:
		return mulOK(reverse, iterationsN)
	case DirectionAlternate:
		cycle, ok := addOK(forward, reverse)
		if !ok {
			return 0, false
		}
		halves, ok := mulOK(cycle, iterationsN/2)
		if !ok {
			return 0, false
		}
		extra, ok := mulOK(forward, iterationsN%2)
		if !ok {
			return 0, false
		}
		return addOK(halves, extra)
	case DirectionAlternateReverse:
		cycle, ok := addOK(forward, reverse)
		if !ok {
			return 0, false
		}
		halves, ok := mulOK(cycle, iterationsN/2)
		if !ok {
			return 0, false
		}
		extra, ok := mulOK(reverse, iterationsN%2)
		if !ok {
			return 0, false
		}
		return addOK(halves, extra)
	}
	return 0, false
}

func (m Motion) checkedExtent() MotionExtent {
	if m.playback.iterations.IsForever() {
		return InfiniteExtent()
	}
	nanos, ok := m.finiteDurationNanos(m.playback.iterations.Count())
	if !ok {
		return InfiniteExtent()
	}
	delay := uint64(0)
	if m.delay > 0 {
		delay = uint64(m.delay)
	}
	total, ok := addOK(delay, nanos)
	if !ok || total > uint64(1<<63-1) {
		return InfiniteExtent()
	}
	return FiniteExtent(time.Duration(total))
}

// CheckedExtent returns the total playback extent. It reports false only when
// a finite extent cannot fit in time.Duration.
func (m Motion) CheckedExtent() (MotionExtent, bool) {
	return m.checkedExtent(), true
}

func (m Motion) activePass(elapsedNanos uint64) (MotionPass, uint64, PassDirection, uint64, bool) {
	forwardDuration := m.forward.durationNanos()
	reverseDuration := m.reversePassOrForward().durationNanos()
	switch m.playback.direction {
	case DirectionForward, DirectionReverse:
		direction := m.playback.direction.Pass(0)
		pass := m.pass(direction)
		duration := pass.durationNanos()
		if duration == 0 {
			return MotionPass{}, 0, direction, 0, false
		}
		return pass, elapsedNanos % duration, direction, elapsedNanos / duration, true
	case DirectionAlternate, DirectionAlternateReverse:
		cycle, ok := addOK(forwardDuration, reverseDuration)
		if !ok || cycle == 0 {
			return MotionPass{}, 0, m.playback.direction.Pass(0), 0, false
		}
		first := m.playback.direction.Pass(0)
		firstDuration := m.pass(first).durationNanos()
		cycleIndex := elapsedNanos / cycle
		inCycle := elapsedNanos % cycle
		iteration := cycleIndex * 2
		if inCycle < firstDuration {
			return m.pass(first), inCycle, first, iteration, true
		}
		second := m.playback.direction.Pass(1)
		return m.pass(second), inCycle - firstDuration, second, iteration + 1, true
	}
	return MotionPass{}, 0, PassForward, 0, false
}

func (m Motion) startProgress() Progress {
	if m.playback.direction.Pass(0) == PassReverse {
		return ProgressEnd
	}
	return ProgressStart
}

func (m Motion) terminalSample(direction PassDirection, iteration uint64, phase MotionPhase, zeroDuration bool) MotionSample {
	var progress Progress
	if zeroDuration {
		if direction == PassReverse {
			progress = ProgressStart
		} else {
			progress = ProgressEnd
		}
	} else {
		progress = m.presentation(m.pass(direction), ProgressEnd, direction)
	}
	return MotionSample{
		Progress:  progress,
		LocalTime: ProgressEnd,
		Iteration: iteration,
		Direction: direction,
		Phase:     phase,
		IsActive:  false,
	}
}

func (m Motion) presentation(pass MotionPass, localTime Progress, direction PassDirection) Progress {
	eased := pass.easing.Sample(localTime)
	if direction == PassReverse {
		return eased.Reversed()
	}
	return eased
}

// Sample evaluates this motion after the supplied elapsed time.
func (m Motion) Sample(elapsed time.Duration) MotionSample {
	if m.kind == KindSpring {
		return m.sampleSpring(elapsed)
	}

	if elapsed < m.delay {
		direction := m.playback.direction.Pass(0)
		return MotionSample{
			Progress:  m.startProgress(),
			LocalTime: ProgressStart,
			Iteration: 0,
			Direction: direction,
			Phase:     MotionDelayed,
			IsActive:  true,
		}
	}

	elapsedNanos := uint64(elapsed - m.delay)
	if !m.playback.iterations.IsForever() {
		totalDuration, _ := m.finiteDurationNanos(m.playback.iterations.Count())
		if elapsedNanos >= totalDuration {
			last := uint64(m.playback.iterations.Count() - 1)
			return m.terminalSample(m.playback.direction.Pass(last), last, MotionCompleted, totalDuration == 0)
		}
	}

	pass, elapsedInPass, direction, iteration, ok := m.activePass(elapsedNanos)
	if !ok {
		return MotionSample{
			Progress:  m.startProgress(),
			LocalTime: ProgressStart,
			Iteration: 0,
			Direction: m.playback.direction.Pass(0),
			Phase:     MotionInactive,
			IsActive:  false,
		}
	}

	// A restarting pass presents its endpoint at the exact boundary while the
	// run itself remains active.
	if (m.playback.direction == DirectionForward || m.playback.direction == DirectionReverse) &&
		elapsedNanos > 0 && elapsedInPass == 0 {
		return MotionSample{
			Progress:  m.presentation(pass, ProgressEnd, direction),
			LocalTime: ProgressEnd,
			Iteration: iteration - 1,
			Direction: direction,
			Phase:     MotionPlaying,
			IsActive:  true,
		}
	}

	localTime := pass.localTime(elapsedInPass)
	return MotionSample{
		Progress:  m.presentation(pass, localTime, direction),
		LocalTime: localTime,
		Iteration: iteration,
		Direction: direction,
		Phase:     MotionPlaying,
		IsActive:  true,
	}
}

// SampleAt evaluates this motion between two timestamps.
func (m Motion) SampleAt(startedAt, now time.Time) MotionSample {
	return m.Sample(now.Sub(startedAt))
}

// StartsInReverse reports whether the first pass runs backwards.
func (m Motion) StartsInReverse() bool {
	return m.kind == KindDuration && m.playback.direction.Pass(0) == PassReverse
}

// RestingProgress returns the presentation reached after a finite run, or the
// start state of an infinite run.
func (m Motion) RestingProgress() Progress {
	if m.playback.iterations.IsForever() {
		return m.startProgress()
	}
	last := uint64(m.playback.iterations.Count() - 1)
	if m.playback.direction.Pass(last) == PassReverse {
		return ProgressStart
	}
	return ProgressEnd
}

func (m Motion) sampleSpring(elapsed time.Duration) MotionSample {
	if elapsed >= m.settleAfter {
		return MotionSample{
			Progress:  ProgressEnd,
			LocalTime: ProgressEnd,
			Iteration: 0,
			Direction: PassForward,
			Phase:     MotionCompleted,
			IsActive:  false,
		}
	}
	state := m.springConfig.Step(spring.State{}, 1, elapsed)
	localTime := ProgressStart
	if m.settleAfter > 0 {
		localTime = ClampedProgress(float32(float64(elapsed) / float64(m.settleAfter)))
	}
	return MotionSample{
		Progress:  EasedProgress(state.Position),
		LocalTime: localTime,
		Iteration: 0,
		Direction: PassForward,
		Phase:     MotionPlaying,
		IsActive:  true,
	}
}

// AnyMotionFromDuration adapts a duration motion.
func AnyMotionFromDuration(m Motion) AnyMotion { return m }

// AnyMotionFromSpring adapts a spring motion.
func AnyMotionFromSpring(m Motion) AnyMotion { return m }

// AnyMotionFromMillis creates duration motion from milliseconds.
func AnyMotionFromMillis(milliseconds int64) AnyMotion {
	return New(time.Duration(milliseconds) * time.Millisecond)
}

func mulOK(a, b uint64) (uint64, bool) {
	if a == 0 || b == 0 {
		return 0, true
	}
	if a > ^uint64(0)/b {
		return 0, false
	}
	return a * b, true
}

func addOK(a, b uint64) (uint64, bool) {
	if a > ^uint64(0)-b {
		return 0, false
	}
	return a + b, true
}
