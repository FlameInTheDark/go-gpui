# Testing

UI code is testable without a display. The headless platform renders the same
scenes as a native window, delivers the same input events through the same
dispatch path, and exposes the resulting pixels, scene and accessibility tree.

This page shows a harness, then covers pixel assertions, synthetic input,
keyboard tests, accessibility checks and benchmarking.

## A harness

```go
package ui_test

import (
	"testing"

	"github.com/FlameInTheDark/go-gpui/app"
	"github.com/FlameInTheDark/go-gpui/elements"
	"github.com/FlameInTheDark/go-gpui/geometry"
	"github.com/FlameInTheDark/go-gpui/gpui"
	"github.com/FlameInTheDark/go-gpui/platform"
	"github.com/FlameInTheDark/go-gpui/platform/headless"
)

func openWindow(t *testing.T, width, height float32,
	render func(w *gpui.Window) gpui.Element,
) (*gpui.Window, *headless.Platform) {
	t.Helper()

	hp := headless.New(geometry.SizePixels(width, height))
	application := gpui.NewApplication(hp)

	handle, err := gpui.OpenView(
		application,
		platform.WindowOptions{Title: "test"},
		func(w *gpui.Window, cx *app.Context[struct{}]) struct{} { return struct{}{} },
		func(_ *struct{}, w *gpui.Window, _ *app.Context[struct{}]) gpui.Element {
			return render(w)
		},
	)
	if err != nil {
		t.Fatalf("open window: %v", err)
	}

	w := handle.Window
	w.Draw() // ensure a complete first frame after any setup
	return w, hp
}
```

`OpenView` draws the first frame before returning. Calling `Draw` once more is
harmless and makes the harness robust when the render function depends on
state set up after opening.

The headless window is retrieved with `hp.LastWindow()`. It provides:

| Method | Result |
| --- | --- |
| `Image()` | The last frame as `*render.RenderImage` (RGBA). |
| `PNG()` | The last frame encoded as PNG bytes. |
| `DispatchInput(ev)` | Route an input event, returning `DispatchEventResult`. |
| `LastScene()` | The last presented scene (on the platform). |

## Pixel assertions

```go
w, hp := openWindow(t, 200, 120, func(w *gpui.Window) gpui.Element {
	return elements.NewDiv().
		Size_Full().
		BgColor(gc.RGB(0x112233).Hsla())
})

img := hp.LastWindow().Image()
if img == nil {
	t.Fatal("no frame")
}

// Pixels are RGBA, row-major, four bytes per pixel.
i := (60*img.Width + 100) * 4
got := [3]uint8{img.Pixels[i], img.Pixels[i+1], img.Pixels[i+2]}
want := [3]uint8{0x11, 0x22, 0x33}
if got != want {
	t.Fatalf("center = %v, want %v", got, want)
}
```

Guidance for stable tests:

- Sample the **center** of a region, not an edge. Antialiasing and rounding
  change edge pixels.
- Allow a small tolerance for colors that pass through blending or a shadow.
- Assert presence of ink (`alpha > 0`) before asserting an exact color when
  text is involved.
- Compare dimensions and layout through `ElementBounds`, not by counting
  pixels.
- A headless frame includes the same scale factor as the window; keep it at
  1.0 unless the test is about HiDPI.

For a visual diff, write the PNG behind an environment flag and inspect it
manually:

```go
if os.Getenv("GPUI_WRITE_PNG") != "" {
	data, err := hp.LastWindow().PNG()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("testdata/frame.png", data, 0o644); err != nil {
		t.Fatal(err)
	}
}
```

## Layout assertions

`ElementBounds` returns the bounds computed during the last frame:

```go
button := elements.NewDiv().
	ID(elements.ButtonID("primary")).
	W(geometry.LengthFromPixels(geometry.Px(120))).
	H(geometry.LengthFromPixels(geometry.Px(40)))

// Put button in the tree, draw, then:
b := w.ElementBounds(button)
if b.Size.Width.AsF32() != 120 || b.Size.Height.AsF32() != 40 {
	t.Fatalf("bounds = %v", b)
}
```

Element values are rebuilt every frame, so hold on to the value you inserted in
the tree you drew. A `*Div` from an earlier frame is not in the current tree
and has no node.

`w.RenderedHitboxes()` lists interactive regions with their keys and bounds.
This is the right assertion for "is this area clickable" and for debugging a
hit-testing problem.

## Synthetic pointer input

```go
center := geometry.PointPixels(100, 60)
w.PlatformWindow().(*headless.Window).DispatchInput(platform.MouseDownEvent{
	Button:   platform.ButtonLeft,
	Position: center,
})
w.PlatformWindow().(*headless.Window).DispatchInput(platform.MouseUpEvent{
	Button:   platform.ButtonLeft,
	Position: center,
})
```

The type assertion is only needed because `PlatformWindow` is an interface;
keep the `*headless.Window` from `hp.LastWindow()` to avoid it:

```go
hw := hp.LastWindow()
hw.DispatchInput(platform.MouseDownEvent{Button: platform.ButtonLeft, Position: center})
hw.DispatchInput(platform.MouseUpEvent{Button: platform.ButtonLeft, Position: center})
```

A click is a down and an up at the same position. Dispatch returns whether the
event propagated and whether a handler called `PreventDefault`:

```go
result := hw.DispatchInput(platform.MouseDownEvent{...})
if !result.Propagate {
	t.Log("a handler stopped propagation")
}
```

Hover is driven by `MouseMoveEvent`:

```go
hw.DispatchInput(platform.MouseMoveEvent{Position: inside})
hw.DispatchInput(platform.MouseMoveEvent{Position: outside})
```

Scroll input uses `ScrollEvent` with a delta:

```go
hw.DispatchInput(platform.ScrollEvent{
	Position: center,
	Delta:    platform.ScrollDeltaPixels(0, -120),
})
```

## Keyboard input

```go
ks, err := keymap.ParseKeystroke("ctrl-s", keymap.OSLinux)
if err != nil {
	t.Fatal(err)
}
hw.DispatchInput(platform.KeyDownEvent{Keystroke: ks})
hw.DispatchInput(platform.KeyUpEvent{Keystroke: ks})
```

To test typing into a focused element, focus it first:

```go
handle, _ := gpui.OpenView(...)
handle.Window.Focus(inputHandle)

for _, ch := range []string{"h", "i"} {
	ks := keymap.Keystroke{Key: ch, KeyChar: ch}
	hw.DispatchInput(platform.KeyDownEvent{Keystroke: ks})
	hw.DispatchInput(platform.KeyUpEvent{Keystroke: ks})
}
```

`KeyChar` is what a text field inserts. `Key` is the lowercase key name used
for control keys such as `"backspace"` and `"enter"`.

For a keymap test, install the keymap on the headless window and dispatch the
bound sequence. Listeners registered during paint will run exactly as in a real
window. See [Actions and keymaps](keymaps.md#testing-bindings).

## Accessibility assertions

The window records one semantic tree per frame:

```go
tree := w.RecordedAccessibility()
node, index, ok := tree.FindByLabel("Enable notifications")
if !ok {
	t.Fatal("checkbox is missing from the accessibility tree")
}
if node.Role != gpui.AccessibilityCheckBox {
	t.Fatalf("role = %v", node.Role)
}
if node.Selected == nil || !*node.Selected {
	t.Fatal("checkbox is not selected")
}
_ = index
```

`FindByRole` returns every node with a role. `NodeAt(index)` is the safe
lookup. `PerformA11yAction(index, action, data)` invokes a registered
`OnA11yAction` handler, which lets a test drive a control without a pointer.
Use `gpui.AccessibilityActionDefault` for the element's default action.

Accessibility is a first-class part of the frame, not a separate tree to
maintain. If a control is missing here, it is missing for assistive users too.

## Scene assertions

Before rasterization, the frame is a list of primitives:

```go
scene := w.RenderedScene()
if scene.Empty() {
	t.Fatal("nothing was painted")
}
quads := w.PaintedQuads()
if len(quads) == 0 {
	t.Fatal("expected at least one quad")
}

for _, q := range quads {
	if q.Bounds.Size.Width.AsF32() <= 0 {
		t.Fatal("empty quad")
	}
}
```

Prefer semantic assertions (a quad exists at these bounds with this color) over
"the frame has N primitives"; adding a border or a shadow changes the count.

## Timing and animation

`w.NowMilliseconds()` is the window clock. The headless platform advances it on
each frame, so an animation test can draw repeatedly and sample progress:

```go
for i := 0; i < 4; i++ {
	w.Draw()
}
img := hp.LastWindow().Image()
```

Do not assert an intermediate animation frame by wall-clock time; sample by
draw count or by setting the clock through the platform if your test needs
determinism. For pure motion math, test `motion.Motion.Sample` directly; it is
a pure function.

## Background work

The headless backend runs `DispatchOnMainThread` inline. A test that needs a
real worker handoff should not use headless for that part. For state logic,
`app.NewTestApp()` creates an `App` in test mode and flushes effects
synchronously; `IsTestMode` reports it.

## Benchmarks

Benchmark frame building with the headless backend:

```go
func BenchmarkRender(b *testing.B) {
	hp := headless.New(geometry.SizePixels(1280, 720))
	application := gpui.NewApplication(hp)
	handle, err := gpui.OpenView(...)
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		handle.Window.Draw()
	}
}
```

A headless benchmark measures layout, shaping and software rasterization. It
does not measure GPU presentation, vsync or the OS compositor. Use it to compare
code changes, not to predict a window's frames per second.

The repository's frame benchmarks (`gpui/frame_bench_test.go`) include a core
variant that stubs out presentation, so a regression can be attributed to
layout/text or to rasterization. The GPU submission layer and the Direct3D 11
pipeline have their own benchmarks and tests; the latter render offscreen and
read the pixels back, so no window is needed:

```sh
go test ./render -run '^$' -bench 'BenchmarkBuildGpuFrame' -benchmem
go test ./platform/windows -run 'TestD3D11Offscreen' -v
go test ./platform/windows -run '^$' -bench 'BenchmarkD3D11' -benchmem
```

The Direct3D 11 tests skip when no device (hardware or WARP) is available.

Run the suite:

```sh
go test ./...
go test ./gpui ./elements -run TestEndToEnd -v
go test ./... -bench . -benchmem
```

Some text tests expect specific system fonts. On a machine without them, they
fail for environmental reasons; the repository CI skips those names on Windows
and installs the fonts on Linux. See [Troubleshooting](troubleshooting.md).

## What to test

| Layer | Assertion |
| --- | --- |
| State | Update functions produce the expected values. |
| Layout | `ElementBounds` matches the intended box. |
| Interaction | Synthetic input changes state and fires listeners. |
| Painting | A region has the expected color or ink. |
| Accessibility | Roles, labels and states are present. |
| Scene | The expected primitives exist at the expected bounds. |

A good UI test uses one or two of these. Pixel-only tests are brittle; state and
layout tests catch most regressions and survive a theme change.

## Next steps

- [Platforms](platform.md): the native and headless backends.
- [Events and input](events.md): the event types used above.
- [Performance](performance.md): profiling a real window.
