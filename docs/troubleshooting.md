# Troubleshooting

This page collects symptoms that are easy to misdiagnose. Each entry starts with
what you see and ends with the fix.

## The program exits immediately

### `auto: no native platform backend on this OS`

`platform/auto.New` has no backend for the current operating system. Use the
headless backend for rendering and tests, or build on Windows or Linux:

```go
hp := headless.New(geometry.SizePixels(1024, 720))
application := gpui.NewApplication(hp)
```

### Linux: no window, no error

The backend needs a display server. Check that `$DISPLAY` or
`$WAYLAND_DISPLAY` is set and that the process can reach it. A bare container
or a remote session without X forwarding has neither. Use `--headless` in the
examples, or the headless backend in your own program, to verify the UI without
a display.

### Wayland: `wayland: load libwayland-client.so.0`

The Wayland backend loads the client library at runtime through `purego`.
Install the Wayland client runtime (for example `libwayland-client0` on
Debian/Ubuntu or `wayland` on Arch), or run with `$DISPLAY` set so `auto.New`
picks the X11 backend.

### The window flashes and closes

The last window closing ends `Application.Run`. If an event handler closes the
window, or a background error quits the application, `Run` returns normally and
`main` exits. Log the return value of `Run` and any handler that calls
`Platform.Quit` or `PlatformWindow.Close`.

## Nothing changes when I click

### State changes but the UI is stale

Mutating a field is not enough; the window must be redrawn. Inside a view,
update through the context:

```go
update := cx.Updater()
// In a handler:
update(func(v *View) { v.count++ })
```

`cx.Updater` marks the entity dirty and schedules the window. With a plain
closure and the root package, call `w.Refresh()` after changing state. In both
cases the redraw is what makes the new value visible.

### The click handler never runs

- The element must be inside the rendered tree. An element built in `main` and
  never returned from `render` receives no input.
- The element must have non-zero bounds. A zero-size box has no hitbox.
- Another element may be painted above it and consume the press. Toolbars,
  overlays and layers paint later.
- A parent may have `OverflowHidden()` and clip the child out of the hit area.
- A press that starts on another element and ends here is not a click. Send
  both the down and the up to the same target.
- If a parent handler calls `w.StopPropagation()` on `MouseDown`, the child never
  sees the event. Prefer `OnClick` on the child and stop propagation only in
  deliberate capture handlers.

`OnClick` fires for a primary-button click. Use `OnMouseDown` when you need the
press, and `OnMouseDownOut` for a drag that leaves the element.

### Right click or middle click does nothing

`OnClick` is the primary button. Read `ev.Button` from a mouse event for other
buttons, or handle `OnMouseDown` and compare against `platform.ButtonRight`.

## Keyboard input does not arrive

### The element never receives key events

Key events go to the focused element and bubble to its ancestors. Three things
must be true:

1. The element supports focus. Give it a `FocusHandle` through `TrackFocus`, and
   mark it reachable with `TabStop(true)` if Tab should land on it.
2. Focus must actually be on it. Click handlers usually call `w.Focus(handle)`;
   a programmatic focus is also fine.
3. The event must be a key event, not text. Printable characters arrive in
   `Keystroke.KeyChar`; control keys arrive in `Keystroke.Key`.

```go
w.Focus(inputFocus)
```

During render, `w.WithinFocused(handle)` tells you whether a subtree is focused
and is the usual way to draw a caret.

### Tab does nothing

Tab moves between `TabStop(true)` elements in paint order within the current tab
group. A `TabStop(false)` or absent element is skipped. If the whole window has
no tab stops, Tab has nowhere to go. `w.WithTabGroup(index, func(){...})` creates
a separate cycle.

### An action fires twice

`OnAction` runs for both the capture and the bubble phase. Most listeners should
check for one:

```go
gpui.OnAction(w, func(a Save, phase gpui.DispatchPhase, w *gpui.Window) {
	if phase != gpui.BubblePhase {
		return
	}
	// ...
})
```

A capture listener that does not check the phase, plus a bubble listener for the
same action, runs twice by design.

### A shortcut does nothing

- Register the action name:
  `gpui.RegisterActionName(Save{}, "app.Save")`.
- Bind the name the keymap actually uses.
- Install the keymap on the window: `w.SetKeymap(km)`.
- Register the `OnAction` listener during **paint**, not in `main`.
- Check the context predicate. A binding that requires `Editor` does not fire
  when the context stack is empty.
- A `NoAction` binding or `action.Unbind` may be swallowing the keystroke.

See [Actions and keymaps](keymaps.md).

## Text problems

### Text does not wrap

Text wraps at the width it is given. A container with an unbounded width, or a
row that lets the text take its intrinsic width, gives it nothing to wrap
against. Pin the width of the container or of the text:

```go
elements.NewDiv().
	W(geometry.LengthFromPixels(geometry.Px(240))).
	Child(elements.NewText(longParagraph))
```

`WhitespaceNowrap()` disables wrapping, and `TextEllipsis()` truncates instead.
Both are inherited by descendants.

### Text is invisible, boxes are blank

The font family probably did not resolve and there was no fallback glyph:

- Check the spelling of the family. A name containing `mono` selects the
  monospace stack.
- Register the font before opening windows with `application.Text.AddFonts`.
- Call `w.TextSystem().FontID(font.New("Family"))` and check `ok`.
- Ensure the text color is not transparent. A foreground equal to the background
  is a common copy-paste mistake.

### Emoji render as nothing

Colour emoji fonts are not part of the text stack. Monochrome symbols such as
`♥` and `★` work when the font has them; emoji sequences do not. Use a drawn
icon or an SVG instead.

### The caret is in the wrong place

Caret positions are UTF-8 byte offsets, not rune indexes. Move by rune
boundaries so a multi-byte character is never split:

```go
_, size := utf8.DecodeLastRuneInString(value[:caret])
caret -= size
```

The same rule applies to run lengths and highlight ranges.

### Tests fail on font metrics

A handful of text tests assert metrics from specific fonts. They pass on Linux
with the font packages installed by CI and are skipped on Windows, where those
fonts are absent. The names are listed in the workflow:

`TestCombiningMarkPositioning`, `TestMarkToBaseAnchors`,
`TestArabicJoiningForms`, `TestEmojiZWJLigature`, `TestFontResolution`,
`TestRasterizeGlyph`.

If they fail on Linux, install `fonts-dejavu-core`, `fonts-dejavu-extra` and
`fonts-liberation`.

## Layout problems

### A `Div` lays out its children in a row

`Div` is a flex container with row direction by default, so children are placed
side by side. Use `.FlexCol()` or `gpui.Column(...)` for a vertical stack, or
`.Block()` for normal block flow:

```go
column := elements.NewDiv().FlexCol().Gap_2().
	Child(elements.NewText("first")).
	Child(elements.NewText("second"))
```

See [Layout](layout.md#direction).

### A child overflows its parent

By default content can paint outside its box. Clip it with
`OverflowHidden()`, or scroll it with `OverflowYScroll()`. A fixed-height parent
with taller children clips only if you ask it to.

### Percent sizes collapse

A percentage resolves against the parent's definite size. A parent whose size is
determined by its content cannot resolve a percentage child, so the child
collapses. Give the parent an explicit size, or use `Flex1()` to fill the
remaining space.

### The window is the wrong size on a HiDPI display

Layout is in logical pixels. A 900 logical-pixel window is 1800 physical pixels
at 2x. Use `w.ScaleFactor()` only when you need device pixels for custom
painting; do not multiply layout values yourself.

## Images and assets

### An image does not load

`elements.NewImgFromPath` resolves paths through the window asset source. If no
source is installed, install one:

```go
w.SetAssetSource(func(path string) ([]byte, bool) {
	data, err := os.ReadFile(filepath.Join("assets", path))
	return data, err == nil
})
```

Supported formats are PNG, JPEG and GIF. An invalid file paints nothing.
`NewImgFromPNG` returns an error immediately, which is easier to log.

### An SVG is blank

Only a subset is supported: paths, basic shapes, fills, strokes, groups with
transforms, `<use>`/`<defs>`, linear gradients and `viewBox`. Filters, masks,
patterns and CSS classes are not. Simplify the file, or convert it to paths.

## Prompts and dialogs

### `w.Prompt` returns nil

A nil response means an identical prompt is already open on the top layer. Gate
the call so a double click does not stack dialogs:

```go
if resp := w.Prompt(...); resp != nil {
	pending = resp
}
```

Do not block waiting for the answer. Prompts are asynchronous: wait on
`resp.Changed()` and then read `resp.Index()` for a `Prompt` or `resp.Value()`
for a `PromptForInput`. The wait belongs in a goroutine or a scheduled
callback, not in render.

### A native dialog freezes the UI

`PromptForPath` and `PromptForPaths` block until the user answers. Call them
from an event handler or a worker, never during render.

## The window never becomes idle

If `w.DrawCount()` keeps increasing while the UI is static, something schedules
frames:

- an `OnNextFrame` loop that never stops
- an animation element that repeats forever
- a status transition whose property change never settles
- a timer that calls `w.Refresh()` on a short interval

Stop rescheduling when `motion.MotionSample.IsActive` is false. The debug overlay
(`w.SetDebugOverlay(true)` or `--debug`) shows frame time and counts; see
[Performance](performance.md#the-debug-overlay).

## Rendering looks wrong

### The window is blank

Check `scene.Empty()` in a test or with `--scene`. If the scene has primitives
but the window is blank, the issue is presentation: force the software renderer
with `GPUI_RENDERER=gdi` on Windows or `GPUI_RENDERER=software` on X11, or try
`GPUI_VSYNC=0`. If the scene is
empty, the render function returned `nil`, the root has zero size, or every
element is transparent.

### Colours differ between a test and a window

A headless frame is rasterized in software at scale 1. A native window may use
gamma-corrected blending and a different device scale. Assert relative
differences (ink present, a region darker than another) rather than exact bytes
when porting a visual test.

### The first frame is missing content

State that is populated after the window opens needs another frame. Call
`w.Draw()` in the test after setup, or notify the entity. In an application,
asynchronous loads schedule their own repaint when they complete.

## Tests

### `LastWindow()` is nil

The headless platform returns the most recently opened window. If `OpenView`
failed, there is no window; check the error. If you closed the window, it may
have been removed.

### `Image()` is nil or stale

`Image()` returns the last completed frame. Draw at least once after opening, and
prefer `PNG()` when asserting pixels: the raw image can be mid-swap. See
[Testing](testing.md).

### A worker never updates the UI in a test

The headless platform dispatches on the main thread inline. Code that assumes a
real handoff has nothing to hand off to. Test the state logic directly, or use
the native backend for that test.

## Build problems

### `undefined: gpui.SomeMethod`

The root package is a small convenience layer; the full window API is in the
`gpui` subpackage. Import it with an alias:

```go
import (
	gpui "github.com/FlameInTheDark/go-gpui"
	core "github.com/FlameInTheDark/go-gpui/gpui"
)
```

Then `core.Window` has the complete surface. See [Windows](windows.md).

### `go: updates to go.mod needed`

Run `go mod tidy` inside the module you are building. In this repository the two
modules are joined by `go.work`; running a command from the wrong directory
picks the wrong module.

### A build tag excludes the backend

The native backends are guarded by build tags. `auto.New` is present everywhere
but returns an error where no backend is compiled in. Do not import
`platform/windows` from portable code.

## Getting more information

- Set `GPUI_DEBUG=1` to log renderer selection and enable frame diagnostics in
  the examples.
- Run an example with `--scene dump.txt` to inspect primitives and hitboxes.
- Call `w.DebugSummaryLines()` or enable the overlay.
- Reduce to the smallest program that reproduces the problem: one window, one
  element, one handler.

## Next steps

- [Testing](testing.md): reproduce a problem without a display.
- [Performance](performance.md): measure instead of guessing.
- [Events and input](events.md): the exact event order.
