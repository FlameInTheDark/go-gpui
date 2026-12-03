# Getting started

This guide takes you from an empty directory to a running desktop window, then
to a typed view with state and events.

## Requirements

- Go 1.27 or newer.
- Windows 10 or newer, or a Linux desktop with X11 or Wayland.
- No C compiler and no cgo. The Windows backend talks to Win32 and Direct3D 11
  directly; Linux backends speak the X11 wire protocol and use libwayland
  through `purego`, and both present through the Vulkan loader when one is
  installed.

## Install

Create a module and add go-gpui:

```sh
mkdir hello-gpui
cd hello-gpui
go mod init example.com/hello
go get github.com/FlameInTheDark/go-gpui
```

## Your first window

Save this as `main.go`:

```go
package main

import (
	"log"

	gpui "github.com/FlameInTheDark/go-gpui"
)

func main() {
	err := gpui.Run(
		gpui.WindowOptions{Title: "Hello"},
		func(w *gpui.Window) gpui.Element {
			return gpui.Column(
				gpui.Text("Hello, go-gpui!"),
				gpui.Text("This window is drawn by Go code."),
			).Size_Full().ItemsCenter().JustifyCenter().Gap_2().
				BgColor(gpui.RGB(0x18212f)).
				TextColor(gpui.RGB(0xf2f4f8))
		},
	)
	if err != nil {
		log.Fatal(err)
	}
}
```

Run it:

```sh
go run .
```

`gpui.Run` selects a native backend, opens one window, and blocks until that
window closes. The function you pass is called every time a frame is drawn. It
must build and return a fresh element tree.

## Add interactivity

State lives outside the tree. Change it in an event handler and ask the window
to draw again:

```go
package main

import (
	"fmt"
	"log"

	gpui "github.com/FlameInTheDark/go-gpui"
)

func main() {
	count := 0

	err := gpui.Run(
		gpui.WindowOptions{Title: "Counter"},
		func(w *gpui.Window) gpui.Element {
			return gpui.Column(
				gpui.Div(gpui.Text(fmt.Sprintf("Count: %d", count))).Text2xl(),
				gpui.Row(
					gpui.Div(gpui.Text("Add one")).
						Px_4().Py_2().Rounded_Md().
						BgColor(gpui.RGB(0x2563eb)).
						TextColor(gpui.RGB(0xffffff)).
						CursorPointer().
						OnClick(func(_ gpui.ClickEvent, w *gpui.Window) {
							count++
							w.Refresh()
						}),
					gpui.Div(gpui.Text("Reset")).
						Px_4().Py_2().Rounded_Md().
						BgColor(gpui.RGB(0x334155)).
						TextColor(gpui.RGB(0xe2e8f0)).
						CursorPointer().
						OnClick(func(_ gpui.ClickEvent, w *gpui.Window) {
							count = 0
							w.Refresh()
						}),
				).Gap_2(),
			).Size_Full().ItemsCenter().JustifyCenter().Gap_4().
				BgColor(gpui.RGB(0x0f172a)).
				TextColor(gpui.RGB(0xf8fafc))
		},
	)
	if err != nil {
		log.Fatal(err)
	}
}
```

Three details matter:

- `OnClick` requires the element to have an identity. `Div` derives one from its
  position in the tree; give it an explicit `ID` when the tree can reorder.
- `w.Refresh()` marks the window dirty. Without it, the click changes `count`
  but the window keeps showing the old frame.
- `Row` and `Column` are shorthands for flex containers. See
  [Layout](layout.md).

## Move to a typed view

For anything beyond a single counter, put state in a struct and let go-gpui own
it as an *entity*. Entities give you change notification, multiple windows and a
clear place for update logic. `core.OpenView` is the shortest path:

```go
package main

import (
	"fmt"
	"log"

	"github.com/FlameInTheDark/go-gpui/app"
	gc "github.com/FlameInTheDark/go-gpui/color"
	"github.com/FlameInTheDark/go-gpui/elements"
	"github.com/FlameInTheDark/go-gpui/geometry"
	core "github.com/FlameInTheDark/go-gpui/gpui"
	"github.com/FlameInTheDark/go-gpui/platform"
	"github.com/FlameInTheDark/go-gpui/platform/auto"
)

type counter struct {
	count int
}

func main() {
	plat, err := auto.New()
	if err != nil {
		log.Fatal(err)
	}
	appl := core.NewApplication(plat)

	bounds := platform.WindowedBounds(geometry.BoundsPixels(0, 0, 480, 360))
	_, err = core.OpenView(
		appl,
		platform.WindowOptions{Title: "Counter", WindowBounds: &bounds},
		func(w *core.Window, cx *app.Context[counter]) counter {
			return counter{}
		},
		func(c *counter, w *core.Window, cx *app.Context[counter]) core.Element {
			// Capture an updater during render; call it from event handlers.
			update := cx.Updater()

			return elements.NewDiv().
				Flex().FlexCol().ItemsCenter().JustifyCenter().Gap_4().
				Size_Full().
				BgColor(gc.RGB(0x0f172a).Hsla()).
				Child(elements.NewDiv().
					Text2xl().
					Child(elements.NewText(fmt.Sprintf("Count: %d", c.count)).
						WithTextColor(gc.RGB(0xf8fafc).Hsla()))).
				Child(elements.NewDiv().
					ID(elements.ButtonID("increment")).
					Px_4().Py_2().Rounded_Md().
					BgColor(gc.RGB(0x2563eb).Hsla()).
					CursorPointer().
					Child(elements.NewText("Add one")).
					OnClick(func(_ core.ClickEvent, _ *core.Window) {
						update(func(v *counter) { v.count++ })
					}))
		},
	)
	if err != nil {
		log.Fatal(err)
	}

	appl.Run()
}
```

`build` runs once and returns the initial state. `render` runs on every frame and
must treat the state as read-only. `cx.Updater()` returns a function that applies
a mutation and notifies observers, including the window, so the next frame is
scheduled automatically.

### Alternative: implement `Render`

If `*T` has a method with this signature, `core.OpenWindow` uses it automatically:

```go
func (c *counter) Render(w *core.Window, cx *app.App) core.Element
```

`OpenWindow` returns a `core.WindowHandle[counter]` with the state entity and
window. Store that handle in the view if the render method needs to update state;
`OpenView` is usually simpler because it hands the render function a typed
context.

### Choosing an entry point

| Entry point | Use it when |
| --- | --- |
| `gpui.Run` | One window, state captured by a closure, small tools and demos. |
| `core.OpenView` | Typed state, multiple windows, explicit platform selection, tests. |
| `core.OpenWindow` | Same as `OpenView`, plus state types that implement `core.Render`. |

All three run the same frame pipeline and use the same elements. You can start
with `Run` and move to an `Application` later without rewriting your UI code.

## Window options

`gpui.WindowOptions` is an alias of `platform.WindowOptions`. Zero values select
platform defaults. The fields you will use most:

| Field | Meaning |
| --- | --- |
| `Title` | Window title. |
| `WindowBounds` | Initial position and size; build it with `platform.WindowedBounds(geometry.BoundsPixels(x, y, w, h))`. |
| `WindowMinSize` | Minimum logical size. |
| `Focus` | Whether the window takes focus when opened. |
| `Show` | Whether the window is visible immediately. |
| `IsResizable`, `IsMovable`, `IsMinimizable` | Window capabilities. |
| `WindowDecorations` | `platform.DecorationsServer` for native chrome, `platform.DecorationsClient` for a custom title bar. |
| `WindowBackground` | Opaque or transparent compositing, where supported. |
| `AppID` | Application identifier used by the desktop environment. |
| `Icon` | Window icon bytes, where supported. |
| `ScaleFactor` | Initial scale override; normally left zero. |

The full list, including window kinds and display selection, is in
[Platforms](platform.md#window-options).

## Project layout

A small app can be one file. A growing app usually looks like this:

```text
myapp/
├── go.mod
├── main.go            # platform setup, application, window registration
└── ui/
    ├── app.go         # root view state and Render
    ├── theme.go       # palette and shared style helpers
    └── widgets.go     # small functions that return elements
```

Keep `main` responsible for lifecycle only. Keep rendering pure: read state,
return elements. Put mutations in handlers or in methods on the view.

## Run the examples

From a checkout of the module:

```sh
go run ./examples/hello        # colors, text, SVG, prompts, zoom
go run ./examples/counter      # smallest interactive app
go run ./examples/tutorial     # the task-list tutorial
go run ./examples/listdemo     # a 1000-row virtualized list
go run ./examples/customframe  # client-side window decorations
```

Most examples also accept `--headless --out DIR` to render PNG frames without a
display. That path is covered in [Testing](testing.md).

## Next steps

- Follow the [tutorial](tutorial.md) to build a task list with focus, keyboard
  input and a confirmation prompt.
- Read [Elements](elements.md) for the full widget vocabulary.
- Read [Layout](layout.md) and [Styling](styling.md) to make it look right.
- Read [State and reactivity](reactivity.md) before adding background work.
