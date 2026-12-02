# Animation

go-gpui has three animation layers, from simplest to most explicit:

1. **Style transitions** animate color and opacity changes caused by hover,
   active or focus state.
2. **Animated elements** interpolate an element over time with an easing
   curve, a repeat count or a spring.
3. **Frame callbacks and the `motion` package** give you the raw clock when
   an animation does not fit either form.

All three are frame-rate independent: values are sampled from elapsed time, not
incremented per frame.

## Style transitions

A transition watches selected style properties and interpolates them when the
resolved value changes. It is the least invasive way to add polish:

```go
button := elements.NewDiv().
	ID(elements.ButtonID("save")).
	Px_4().Py_2().Rounded_Md().
	BgColor(blue).
	Hover(func(s *style.StyleRefinement) { s.BgColor(blueHover) }).
	Transition(style.Transition{
		DurationMS: 140,
		Properties: style.TransitionColor | style.TransitionBorderColor,
	})
```

| Property | Animates |
| --- | --- |
| `TransitionColor` | Background color. |
| `TransitionBorderColor` | Border color. |
| `TransitionTextColor` | Text color, including descendants. |
| `TransitionOpacity` | Opacity. |

`DurationMS <= 0` disables the transition. A zero `Properties` set animates
nothing. `Easing` defaults to ease-in-out; supply
`func(t float32) float32` to change it.

Transitions are driven by the paint path and schedule frames automatically
while active. They do not change layout, so they are cheap. Use them for
hover, selection and focus feedback; use an animated element when size or
position must change.

## Animated elements

`elements.WithAnimation` wraps a child and rebuilds it with a progress value:

```go
pulse := elements.WithAnimation(
	elements.ButtonID("pulse"),
	elements.NewAnimation(900).
		WithRepeat().
		WithAutoreverse().
		WithEasing(func(t float32) float32 { return elements.EaseInOutSine()(t) }),
	card,
	func(child core.Element, t float32) core.Element {
		return elements.NewDiv().
			Opacity(0.6 + 0.4*t).
			Child(child)
	},
)
```

The animator receives the original child and `t` in `[0, 1]` and returns the
element to paint for that frame. Rebuilding the child is expected; keep the
callback cheap because it runs on every animated frame.

`elements.Animation` fields:

| Field | Meaning |
| --- | --- |
| `DurationMS` | Length of one pass. |
| `Repeat` | Loop forever. |
| `Autoreverse` | Reverse direction on odd passes. |
| `Easing` | Progress curve. |
| `Motion` | A full motion description; supersedes the fields above. |
| `MaxFPS` | Cap re-renders while animating; zero means every frame. |

Builder methods mirror the fields: `WithRepeat`, `WithAutoreverse`,
`WithEasing`, `WithIterations`, `WithDirection`, `WithDelay`, `WithMaxFPS`,
`WithMotion`. `NewMotionAnimation(m)` starts from a `motion.Motion`.

### Identity

The animation element's id is the animation's identity. If the id changes, the
animation restarts from the beginning. Use a stable id derived from the item,
not from its position in a reordering list:

```go
elements.ButtonID("row-" + row.ID) // stable
```

An animation with a stable id survives a rebuild of the surrounding tree; an
animation with an anonymous or index-based id restarts whenever siblings move.

### Easing curves

The `elements` package provides ready-made curves:

| Family | Functions |
| --- | --- |
| Quad | `EaseInQuad`, `EaseOutQuad`, `EaseInOutQuad` |
| Cubic | `EaseInCubic`, `EaseOutCubic`, `EaseInOutCubic` |
| Quart, Quint | `EaseInQuart` … `EaseInOutQuint` |
| Sine | `EaseInSine`, `EaseOutSine`, `EaseInOutSine` |
| Expo | `EaseInExpo`, `EaseOutExpo`, `EaseInOutExpo` |
| Circ | `EaseInCirc`, `EaseOutCirc`, `EaseInOutCirc` |
| Back, Elastic, Bounce | `EaseInBack`, `EaseOutElastic`, `EaseOutBounce`, … |

Each returns an `elements.Easing`, which is `func(float32) float32`. Back,
elastic and bounce curves intentionally overshoot `[0, 1]`; clamp in the
animator if the property cannot accept that range.

`elements.Bounce(curve)` composes a bounce with another easing.
`EaseHeartbeat()` is a two-beat pulse useful for attention indicators.

## The motion package

The `motion` package is a deterministic sampler. A `Motion` is described once
and sampled at arbitrary times, which makes it easy to test and to drive from
custom paint code.

```go
import "github.com/FlameInTheDark/go-gpui/motion"

m := motion.New(300 * time.Millisecond).
	WithDelay(50 * time.Millisecond).
	WithEasing(motion.LinearEasing).
	Iterations(2).
	Alternate()

sample := m.Sample(120 * time.Millisecond)
progress := sample.Progress.Get() // eased, may overshoot
active := sample.IsActive
```

| Builder | Effect |
| --- | --- |
| `New(d)` | A duration motion. |
| `Spring(config)` | A spring motion. |
| `WithDelay(d)` | Wait before starting. |
| `WithEasing(f)` | Progress curve. |
| `Iterations(n)` | Finite repeat count. |
| `RepeatForever()` | Loop without end. |
| `Alternate()` | Reverse every other pass. |
| `WithDirection(dir)` | `DirectionForward` or `DirectionReverse`. |
| `WithPlayback(playback)` | Iterations and direction together. |
| `WithSpring(config)` | Replace the motion with a spring. |

`Motion.Sample(elapsed)` evaluates from the start; `SampleAt(startedAt, now)`
evaluates from an absolute clock. `MotionSample` reports `Progress`,
`LocalTime`, `Iteration`, `Direction`, `Phase` and `IsActive`. Stop scheduling
frames when `IsActive` is false.

### Springs

A spring is configured by stiffness, damping and mass:

```go
cfg := spring.NewConfig(220, 26, 1)
springMotion := motion.Spring(cfg)

state := spring.State{Position: 0}
state = cfg.Step(state, 1, 16*time.Millisecond)
```

`spring.Config.Step` advances one timestep and is frame-rate independent
because the integrator is analytic. `SettleTime` reports how long the spring
takes to come to rest within an epsilon, and `SampledEasing` turns the spring
into `(duration, easing)` for APIs that want a curve.

Defaults that feel natural:

| Stiffness | Damping | Character |
| --- | --- | --- |
| 180 | 26 | Soft, slight overshoot. |
| 220 | 30 | Snappy, almost critical. |
| 300 | 20 | Bouncy. |
| 120 | 14 | Slow and heavy. |

The zero `spring.Config` is invalid. Always construct it with `NewConfig`.

### Animated values

`motion.Animated[T]` stores a logical value and the state needed to animate
changes to it:

```go
opacity := motion.NewFloatAnimated(0.4, motion.AnyMotionFromMillis(200))

// Change the target; the sample interpolates from the old value.
opacity.Set(1.0, motion.AnyMotionFromMillis(200), time.Now())

sample := opacity.Sample(time.Now())
panel := elements.NewDiv().Opacity(sample.Value)
```

| Function | Value type |
| --- | --- |
| `NewFloatAnimated` | `float32` |
| `NewHslaAnimated` | `color.Hsla` |
| `NewPixelsAnimated` | `geometry.Pixels` |
| `NewAnimated` | Any `T` with a lerp and equality function. |

`Set`, `Restart` and `JumpTo` change the target. `Sample(now)` returns an
`AnimatedSample` with `Value` and `IsActive`; `ProgressAt(now)` returns progress
alone. `Reset` returns to the initial value.

`Animated` is state, not an element. Keep it on the view or on a long-lived
entity, and sample it during render. Do not create a new `Animated` every
frame, or it will always be at its starting value.

## Frame callbacks

For animations that do not fit a progress callback, schedule a frame:

```go
func (v *View) tick(w *core.Window) {
	now := w.NowMilliseconds()
	if v.last == 0 {
		v.last = now
	}
	dt := float64(now-v.last) / 1000
	v.last = now

	v.angle += 1.8 * dt
	w.Refresh()

	if v.animating {
		w.OnNextFrame(v.tick)
	}
}
```

`OnNextFrame` (aliased as `RequestAnimationFrame`) runs the callback at the
start of the next draw and wakes the platform frame source. That is what keeps
an otherwise idle window drawing. Stop rescheduling when the animation ends,
or the window will render forever.

| Method | Timing |
| --- | --- |
| `w.OnNextFrame(f)` | Start of the next draw. |
| `w.RequestAnimationFrame(f)` | Alias of `OnNextFrame`. |
| `w.ScheduleFrame()` | Request a frame without a callback. |
| `w.ScheduleAfter(d, f)` | Run `f` on the UI thread after `d`. |
| `w.NowMilliseconds()` | The window clock in milliseconds. |

`ScheduleAfter` is for one-off delays such as hiding a toast. Use
`OnNextFrame` for continuous motion.

## Drawing an animation on a canvas

A canvas can sample the clock itself and paint the result without rebuilding
the tree:

```go
spinner := elements.NewCanvas(nil, func(bounds geometry.Bounds[geometry.Pixels], w *core.Window) {
	t := float64(w.NowMilliseconds()%1000) / 1000
	angle := t * 2 * math.Pi

	cx := bounds.Origin.X.AsF32() + bounds.Size.Width.AsF32()/2
	cy := bounds.Origin.Y.AsF32() + bounds.Size.Height.AsF32()/2

	b := render.NewPathBuilder()
	b.AddCircle(
		geometry.NewPoint(
			cx+18*float32(math.Cos(angle)),
			cy+18*float32(math.Sin(angle)),
		),
		6,
	)
	w.PaintPath(b, bounds, accent)
	w.OnNextFrame(func(w *core.Window) {}) // keep frames coming
})
```

The empty `OnNextFrame` is enough to request continuous frames, but it is
better to keep an explicit `animating` flag and schedule only while visible.

## Choosing an approach

| Need | Use |
| --- | --- |
| Fade a hover color | `style.Transition`. |
| Pulse an icon | `WithAnimation` + `WithRepeat`/`WithAutoreverse`. |
| Slide a panel with overshoot | `WithAnimation` + `NewMotionAnimation(motion.Spring(cfg))`. |
| Animate a value between states | `motion.Animated`. |
| Custom physics or a chart | `OnNextFrame` + canvas. |
| One-off delayed action | `ScheduleAfter`. |

## Performance

- Animate opacity and color rather than layout. Layout animates every frame
  and forces text shaping on size changes.
- Cap decorative animations with `WithMaxFPS(30)`.
- Stop scheduling when nothing moves. `MotionSample.IsActive` and
  `AnimatedSample.IsActive` tell you when to stop.
- `WithAnimation` rebuilds its child every frame; keep the animator small.
- Prefer `style.Transition` over a manual frame loop for state feedback.
- The debug overlay shows frame time and how many frames are being drawn; a
  window that never becomes idle is usually a missing stop condition.

## Next steps

- [Styling](styling.md): the state styles transitions react to.
- [Rendering](rendering.md): canvas painting and paths.
- [Performance](performance.md): frame budgeting and profiling.
