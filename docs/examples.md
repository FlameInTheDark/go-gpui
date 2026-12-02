# Examples

The repository ships a small set of complete programs. Each one is a real
application: it opens a native window, handles input and paints with the public
API. Reading them in order is a good complement to the [tutorial](tutorial.md).

Run every command from the repository root.

| Example | Command | Highlights |
| --- | --- | --- |
| Counter | `go run ./examples/counter` | The smallest interactive app: one state variable, one click handler, the root convenience package. |
| Hello | `go run ./examples/hello` | Hover styling, cards, a linear gradient, an inline SVG icon, a prompt and content zoom. |
| Task list | `go run ./examples/tutorial` | Typed view state, a text input built from key events, focus and Tab order, keyboard list navigation and confirm prompts. |
| Gallery | `go run ./examples/gallery` | Menus, painting primitives, bidirectional text, a scrolling log, file drop and system notifications. |
| Virtual list | `go run ./examples/listdemo` | A 1,000-row `UniformList`, row selection, wheel scrolling and a scroll handle that jumps to a row. |
| Custom frame | `go run ./examples/customframe` | A frameless window with application-drawn title bar, caption buttons and border. |

## Counter

The counter is deliberately tiny. It uses the root package, which exposes
`Run`, `Div`, `Column`, `Text`, `RGB` and aliases for `Window`, `Element` and
event types:

```go
count := 0
err := gpui.Run(gpui.WindowOptions{Title: "Counter"}, func(_ *gpui.Window) gpui.Element {
	return gpui.Column(
		gpui.Text(fmt.Sprintf("Count: %d", count)),
		gpui.Div(gpui.Text("Add one")).
			P_2().Rounded_Md().BgColor(gpui.RGB(0x2563eb)).CursorPointer().
			OnClick(func(_ gpui.ClickEvent, w *gpui.Window) {
				count++
				w.Refresh()
			}),
	).Size_Full().ItemsCenter().JustifyCenter().Gap_2()
})
```

Reach for the root package when one window and local state are enough. Move to
`core.NewApplication` plus a view when you need typed state, several windows,
focus handles or actions. See [Getting started](getting-started.md) and
[Applications and windows](windows.md).

## Hello

Hello is a one-screen tour of the style system. It has:

- a hoverable card whose background and border change on
  `Hover(func(*style.StyleRefinement){...})`
- a linear gradient background from `color.LinearGradient`
- an inline SVG drawn with `elements.NewSvgFromData`
- a modal prompt opened with `w.Prompt`
- content zoom bound to buttons and to `ctrl+=`, `ctrl+-`, `ctrl+0`

It is the best first read if you are styling an interface. The
[Styling](styling.md) guide covers each property it uses.

## Task list

The task list is the canonical end-to-end example and has its own walkthrough in
the [tutorial](tutorial.md). It demonstrates the patterns most applications
need:

- `OpenView` with a constructor and a render method
- `cx.Updater()` to mutate typed state from handlers
- two focus handles and `TrackFocus` for Tab navigation
- a controlled text input built from `KeyDownEvent` and `Keystroke.KeyChar`
- a list with both pointer and keyboard interaction
- `w.Prompt` for confirmation before destructive actions
- `WindowCallbacks.OnShouldClose` to intercept window close

A test in the same directory renders the first frame on the headless backend
and asserts that the header, input, rows and footer are present. See
[Testing](testing.md).

## Gallery

The gallery is the broadest example. It is useful as a reference for features
that do not fit in a small program:

| Area | What it shows |
| --- | --- |
| Menus | `w.SetAppMenu` with typed actions, separators and shortcut hints. |
| Painting | A custom canvas drawing quads, paths, shadows and text. |
| Typography | Font weights, widths, styles, runs, highlights and a bidirectional string. |
| Scrolling | A scroll container plus a `ScrollHandle` that follows new log lines. |
| Prompts | Info, warning and confirmation prompts and their asynchronous responses. |
| Platform | A system notification and a file drop handler that appends dropped paths. |
| Actions | Typed `action.Unit` commands bound to keys and dispatched by menu items. |

The gallery registers its keymap during paint and drives most state through one
typed action per command. That pattern is described in
[Actions and keymaps](keymaps.md).

## Virtual list

The list demo renders 1,000 rows with `elements.NewUniformList`, which lays out
and paints only the visible slice. It includes:

- alternating row colors and a hover state
- click-to-select plus a visible selection
- wheel scrolling with clamped overscroll
- a goto-row control backed by `elements.NewUniformListScrollHandle`
- accessibility labels and a selected state on each row

Start here when a list becomes slow. See
[Performance](performance.md#lists-and-large-content) and
[Elements](elements.md#lists).

## Custom frame

The custom frame example asks for `platform.DecorationsClient` and draws its own
title bar, caption buttons and border. It demonstrates:

- `WindowOptions.WindowDecorations`
- `PlatformWindow.StartWindowDrag` for dragging by the title bar
- `PlatformWindow.ToggleMaximize` on double-click
- `PlatformWindow.Minimize` and `Close` from caption buttons
- repainting the border when the maximized state changes

It degrades gracefully: if the backend does not support client decorations, the
native frame stays and the window reports it through
`SupportsCustomDecorations`. See
[Platforms](platform.md#custom-window-frames).

## Shared flags

The examples that use the shared harness (hello, gallery, listdemo and
customframe) accept:

| Flag | Effect |
| --- | --- |
| `--headless` | Render to PNGs and exit instead of opening a window. |
| `--out DIR` | Output directory for headless PNGs (default `.`). |
| `--timeout DURATION` | Quit the interactive window after a duration; `0` waits for close. |
| `--scene FILE` | Append a per-frame scene and hitbox dump to a file. |
| `--debug` | Paint the debug overlay. `GPUI_DEBUG=1` has the same effect. |

```sh
go run ./examples/hello --headless --out frames
go run ./examples/gallery --debug --timeout 10s
go run ./examples/listdemo --headless --out frames
```

Headless runs need no display server. They are how the examples verify
themselves and how you can inspect a frame on a machine without a desktop.

## Building your own

The examples are ordinary `main` packages. To copy one into a project:

```sh
go mod init example.com/myapp
go get github.com/FlameInTheDark/go-gpui
```

Then copy the file, change the import path if needed and run `go run .`. The
shared harness imports `examples/internal/demo`, which is internal to this
module; copy the logic you need into your own `main` instead of importing it.

## Next steps

- [Tutorial: a task list](tutorial.md): the walkthrough behind `examples/tutorial`.
- [Getting started](getting-started.md): a minimal project setup.
- [Troubleshooting](troubleshooting.md): when an example does not open a window.
