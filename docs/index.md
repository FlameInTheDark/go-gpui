# go-gpui documentation

go-gpui is a pure-Go toolkit for desktop user interfaces. You describe a frame
as a tree of elements, style that tree with ordinary Go method calls, and let the
window turn it into pixels. There is no markup language, no separate styling build
step, and no cgo.

This documentation is split by topic and by package so you can read it front to
back or jump straight to the part you need.

## Start here

| If you want to… | Read |
| --- | --- |
| Build and run your first window | [Getting started](getting-started.md) |
| Build a complete interactive app step by step | [Tutorial: a task list](tutorial.md) |
| Understand applications, windows and views | [Applications and windows](windows.md) |
| Look up an element or a builder method | [Elements](elements.md) |
| Lay out a page | [Layout](layout.md) |
| Colors, borders, shadows, hover states | [Styling](styling.md) |
| Clicks, keys, focus, drag and drop | [Events and input](events.md) |
| State, observers and background work | [State and reactivity](reactivity.md) |
| Keyboard shortcuts and commands | [Actions and keymaps](keymaps.md) |
| Text, fonts and text input | [Text and fonts](text.md) |
| Custom drawing and images | [Rendering](rendering.md) |
| Transitions, springs and frame animation | [Animation](animation.md) |
| Native backends, dialogs and the clipboard | [Platforms](platform.md) |
| Test a UI without a display | [Testing](testing.md) |
| Understand the frame pipeline | [Architecture](architecture.md) |
| Make an app fast | [Performance](performance.md) |
| Fix a problem | [Troubleshooting](troubleshooting.md) |
| Browse complete programs | [Examples](examples.md) |
| Understand versioning and releases | [Releases and versioning](releases.md) |

The API reference is published on
[pkg.go.dev](https://pkg.go.dev/github.com/FlameInTheDark/go-gpui). The
[API map](api-reference.md) in this directory groups the exported API by package
and links each group to the guide that explains it.

## The model in one page

A go-gpui program has three layers.

1. **State.** Plain Go values owned by the application. State lives outside the
   element tree, usually in a struct called a *view*.
2. **Elements.** A function builds a fresh tree every frame from the current
   state. Elements are cheap values; the framework lays out and paints the tree
   from scratch rather than diffing it.
3. **Window and platform.** The window runs layout, paint and input dispatch on
   the UI goroutine, then hands a `render.Scene` to the platform backend
   (Direct3D 11 on Windows, Vulkan or a software rasterizer on X11 and Wayland,
   or the headless backend in tests).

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
				gpui.Text(fmt.Sprintf("Count: %d", count)),
				gpui.Div(gpui.Text("Add one")).
					P_2().Rounded_Md().BgColor(gpui.RGB(0x2563eb)).
					TextColor(gpui.RGB(0xffffff)).CursorPointer().
					OnClick(func(_ gpui.ClickEvent, w *gpui.Window) {
						count++
						w.Refresh()
					}),
			).Size_Full().ItemsCenter().JustifyCenter().Gap_2().
				BgColor(gpui.RGB(0x18212f)).
				TextColor(gpui.RGB(0xffffff))
		},
	)
	if err != nil {
		log.Fatal(err)
	}
}
```

Three rules cover most of the toolkit:

- Build elements **inside** the render function. A tree built once and reused
  across frames holds stale state.
- Change state in **event handlers**, then call `Window.Refresh` (or notify the
  entity that owns the state) so the window draws again.
- Touch the UI only on the **UI goroutine**. Worker goroutines hand results back
  through the platform dispatcher; see [State and reactivity](reactivity.md).

## Package guide

The module is `github.com/FlameInTheDark/go-gpui`. Most apps import the root
package and a few subpackages.

| Package | Import path | Guide |
| --- | --- | --- |
| Root | `github.com/FlameInTheDark/go-gpui` | [Getting started](getting-started.md) |
| `gpui` | `.../gpui` | [Applications and windows](windows.md), [Events](events.md) |
| `app` | `.../app` | [State and reactivity](reactivity.md) |
| `elements` | `.../elements` | [Elements](elements.md) |
| `style` | `.../style` | [Styling](styling.md) |
| `layout` | `.../layout` | [Layout](layout.md) |
| `geometry` | `.../geometry` | [Layout](layout.md#units) |
| `color` | `.../color` | [Styling](styling.md#colors) |
| `font`, `text` | `.../font`, `.../text` | [Text and fonts](text.md) |
| `render` | `.../render` | [Rendering](rendering.md) |
| `platform` | `.../platform` | [Platforms](platform.md) |
| `platform/auto` | `.../platform/auto` | [Platforms](platform.md#choosing-a-backend) |
| `platform/headless` | `.../platform/headless` | [Testing](testing.md) |
| `action`, `keymap` | `.../action`, `.../keymap` | [Actions and keymaps](keymaps.md) |
| `motion`, `spring` | `.../motion`, `.../spring` | [Animation](animation.md) |
| `gestures` | `.../gestures` | [Events](events.md#touch-and-gestures) |

Widgets such as buttons, inputs, trees and dialogs are not part of this module.
They live in the companion `go-gpui-kit` module, which is documented separately.
go-gpui provides the primitives those widgets are assembled from.

## Conventions used in this documentation

- **Logical pixels.** Layout, hit testing and pointer coordinates are in logical
  pixels. The window scale factor converts to physical pixels at present time.
  Use `geometry.Px(n)` or `gpui.Px(n)` for pixel lengths.
- **rem units.** The numeric builder suffixes (`P_4`, `Gap_2`, `Rounded_Lg`) use
  rem units: `4` means 4 × 0.25 rem, and one rem is 16 logical pixels by
  default. `P_4` is therefore 16 px. Override the base with
  `Window.SetRemSize` or `Window.WithRemSize`.
- **Builder style.** Element setters return the element, so calls chain. Every
  `NewX` call returns a new element; trees are assembled per frame.
- **Aliases.** `gpui "github.com/FlameInTheDark/go-gpui"` and
  `core "github.com/FlameInTheDark/go-gpui/gpui"` are the conventional import
  names when both packages appear in one file.

## Documentation conventions

Code blocks are complete programs when they start with `package main`. Smaller
blocks are fragments in the context described above the block. The
[examples](examples.md) directory page lists runnable programs for every major
feature.
