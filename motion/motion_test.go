package motion

import (
	"testing"
	"time"

	"github.com/FlameInTheDark/go-gpui/spring"
)

var epoch = time.Unix(0, 0)

func atMilliseconds(ms int64) time.Time { return epoch.Add(time.Duration(ms) * time.Millisecond) }

func assertSample(t *testing.T, sample AnimatedSample[float32], value float32, progress Progress, active bool) {
	t.Helper()
	if sample.Value != value || sample.Progress != progress || sample.IsActive != active {
		t.Fatalf("sample = (%v, %v, %v), want (%v, %v, %v)",
			sample.Value, sample.Progress, sample.IsActive, value, progress, active)
	}
}

func TestAnimatedLifecycle(t *testing.T) {
	m := New(time.Second)
	a := NewFloatAnimated(2, m)

	if a.Value() != 2 {
		t.Fatalf("value = %v", a.Value())
	}
	if got := a.ProgressAt(epoch); got != ProgressEnd {
		t.Fatalf("idle progress = %v", got)
	}
	assertSample(t, a.Sample(epoch), 2, ProgressEnd, false)

	if !a.Set(10, m, epoch) {
		t.Fatal("set should report a change")
	}
	if got := a.Sample(atMilliseconds(500)).Value; got != 6 {
		t.Fatalf("mid value = %v", got)
	}
	if got := a.ProgressAt(atMilliseconds(500)); got != ClampedProgress(0.5) {
		t.Fatalf("mid progress = %v", got)
	}
	assertSample(t, a.Sample(atMilliseconds(1000)), 10, ProgressEnd, false)
	if a.Set(10, m, atMilliseconds(1000)) {
		t.Fatal("same value should not retarget")
	}

	a.JumpTo(8)
	assertSample(t, a.Sample(atMilliseconds(1000)), 8, ProgressEnd, false)
	a.ScaleBy(2, func(v, ratio float32) float32 { return v * ratio })
	if a.Value() != 16 {
		t.Fatalf("scaled value = %v", a.Value())
	}
	if !a.Set(12, DefaultMotion(), atMilliseconds(1000)) {
		t.Fatal("immediate motion should retarget")
	}
	assertSample(t, a.Sample(atMilliseconds(1000)), 12, ProgressEnd, false)
	a.Reset()
	if a.Value() != 2 {
		t.Fatalf("reset value = %v", a.Value())
	}
	assertSample(t, a.Sample(atMilliseconds(500)), 2, ProgressEnd, false)
}

func TestAnimatedRetargetingAndNonMonotonic(t *testing.T) {
	m := New(time.Second)
	continuous := NewFloatAnimated(0, m)
	restarting := NewFloatAnimated(0, m)

	if !continuous.Set(10, m, epoch) || !restarting.Set(10, m, epoch) {
		t.Fatal("initial set failed")
	}
	if continuous.Sample(atMilliseconds(500)).Value != 5 || restarting.Sample(atMilliseconds(500)).Value != 5 {
		t.Fatal("mid values wrong")
	}

	if !continuous.Set(20, m, atMilliseconds(500)) {
		t.Fatal("continuous retarget failed")
	}
	if !restarting.Restart(20, m, atMilliseconds(500)) {
		t.Fatal("restart retarget failed")
	}
	if got := continuous.Sample(atMilliseconds(500)).Value; got != 5 {
		t.Fatalf("continuous anchor = %v", got)
	}
	if got := restarting.Sample(atMilliseconds(500)).Value; got != 0 {
		t.Fatalf("restart anchor = %v", got)
	}
	if got := continuous.Sample(atMilliseconds(1000)).Value; got != 12.5 {
		t.Fatalf("continuous at 1s = %v", got)
	}
	if got := restarting.Sample(atMilliseconds(1000)).Value; got != 10 {
		t.Fatalf("restart at 1s = %v", got)
	}

	nonMonotonic := New(time.Second).WithEasing(func(p float32) float32 {
		if p < 0.5 {
			return p * 2
		}
		return (1 - p) * 2
	})
	a := NewFloatAnimated(0, nonMonotonic)
	if !a.Set(1, nonMonotonic, epoch) {
		t.Fatal("non-monotonic set failed")
	}
	assertSample(t, a.Sample(epoch), 0, ProgressStart, true)
	assertSample(t, a.Sample(atMilliseconds(500)), 1, ProgressEnd, true)
	assertSample(t, a.Sample(atMilliseconds(1000)), 0, ProgressStart, false)
	assertSample(t, a.Sample(atMilliseconds(2000)), 0, ProgressStart, false)

	sampled := New(time.Second).WithSpring(spring.NewConfig(100, 6, 1))
	a = NewFloatAnimated(0, sampled)
	if !a.Set(1, sampled, epoch) {
		t.Fatal("spring set failed")
	}
	overshoot := false
	for step := int64(1); step < 100; step++ {
		if a.Sample(atMilliseconds(step*10)).Value > 1 {
			overshoot = true
			break
		}
	}
	if !overshoot {
		t.Fatal("sampled spring did not overshoot")
	}
	if got := a.Sample(atMilliseconds(1000)).Value; got != 1 {
		t.Fatalf("sampled spring endpoint = %v", got)
	}
}

func TestAnimatedDelayedReverseAndIterations(t *testing.T) {
	delayed := New(time.Second).WithDelay(100 * time.Millisecond)
	a := NewFloatAnimated(0, delayed)
	if !a.Set(10, delayed, epoch) {
		t.Fatal("delayed set failed")
	}
	assertSample(t, a.Sample(atMilliseconds(100)), 0, ProgressStart, true)
	if got := a.Sample(atMilliseconds(600)).Value; got != 5 {
		t.Fatalf("delayed mid = %v", got)
	}
	if !a.Set(20, delayed, atMilliseconds(600)) {
		t.Fatal("delayed retarget failed")
	}
	for _, ms := range []int64{600, 650, 700} {
		assertSample(t, a.Sample(atMilliseconds(ms)), 5, ProgressStart, true)
	}
	if got := a.Sample(atMilliseconds(1200)).Value; got != 12.5 {
		t.Fatalf("delayed retarget mid = %v", got)
	}

	reverse := New(time.Second).WithDirection(DirectionReverse)
	a = NewFloatAnimated(0, reverse)
	if !a.Set(10, reverse, epoch) {
		t.Fatal("reverse set failed")
	}
	assertSample(t, a.Sample(epoch), 0, ProgressStart, true)
	assertSample(t, a.Sample(atMilliseconds(500)), 5, ClampedProgress(0.5), true)
	if !a.Set(20, reverse, atMilliseconds(500)) {
		t.Fatal("reverse retarget failed")
	}
	assertSample(t, a.Sample(atMilliseconds(500)), 5, ProgressStart, true)
	if got := a.Sample(atMilliseconds(1000)).Value; got != 12.5 {
		t.Fatalf("reverse mid = %v", got)
	}
	assertSample(t, a.Sample(atMilliseconds(1500)), 20, ProgressEnd, false)

	alternating := New(time.Second).Iterations(2).WithDirection(DirectionAlternateReverse)
	if !a.Set(30, alternating, atMilliseconds(2000)) {
		t.Fatal("alternating set failed")
	}
	if got := a.Sample(atMilliseconds(2000)).Value; got != 20 {
		t.Fatalf("alternate anchor = %v", got)
	}
	if got := a.Sample(atMilliseconds(3000)).Value; got != 30 {
		t.Fatalf("alternate mid = %v", got)
	}
	assertSample(t, a.Sample(atMilliseconds(4000)), 20, ProgressStart, false)
}

func TestMotionDurationIterations(t *testing.T) {
	m := New(time.Second).Iterations(3)
	if sample := m.Sample(time.Second); sample.Progress != ProgressEnd || !sample.IsActive {
		t.Fatalf("iteration boundary = %+v", sample)
	}
	sample := m.Sample(1500 * time.Millisecond)
	if sample.Progress != ClampedProgress(0.5) || sample.Iteration != 1 {
		t.Fatalf("second iteration = %+v", sample)
	}
	if sample := m.Sample(3 * time.Second); !sample.IsComplete() || sample.Progress != ProgressEnd {
		t.Fatalf("completed sample = %+v", sample)
	}

	alternating := New(time.Second).Iterations(2).Alternate()
	if sample := alternating.Sample(2 * time.Second); !sample.IsComplete() || sample.Progress != ProgressStart {
		t.Fatalf("alternating completed = %+v", sample)
	}
	zeroForever := New(0).RepeatForever()
	if sample := zeroForever.Sample(time.Second); sample.Phase != MotionInactive {
		t.Fatalf("zero forever phase = %v", sample.Phase)
	}

	if extent, _ := New(time.Second).WithDelay(500 * time.Millisecond).CheckedExtent(); true {
		if d, ok := extent.Duration(); !ok || d != 1500*time.Millisecond {
			t.Fatalf("extent = %v, %v", d, ok)
		}
	}
	if extent, _ := New(time.Second).RepeatForever().CheckedExtent(); !extent.IsInfinite() {
		t.Fatal("repeat forever should be infinite")
	}
}

func TestSpringMotionAndAnimator(t *testing.T) {
	config := spring.NewConfig(100, 20, 1)
	m := Spring(config)
	if m.Kind() != KindSpring {
		t.Fatalf("kind = %v", m.Kind())
	}
	if sample := m.Sample(3 * time.Second); !sample.IsComplete() {
		t.Fatalf("spring should settle: %+v", sample)
	}
	half := m.Sample(50 * time.Millisecond)
	if !half.IsActive || half.Phase != MotionPlaying {
		t.Fatalf("spring mid sample = %+v", half)
	}

	anim := NewSpringAnimation(config, float32(10), FloatTarget()).From(0)
	runtime := NewSpringAnimator(anim, epoch)
	value, done := runtime.Step(atMilliseconds(16))
	if value <= 0 || value > 10 || done {
		t.Fatalf("spring step = %v, %v", value, done)
	}
	runtime.SetTarget(float32(20), atMilliseconds(16))
	value, _ = runtime.Step(atMilliseconds(32))
	if value <= 0 {
		t.Fatalf("retargeted spring value = %v", value)
	}

	p := spring.NewConfig(200, 30, 1)
	if p.Propagator(0.016) == ([2][2]float32{}) {
		t.Fatal("propagator returned zero matrix")
	}
}
