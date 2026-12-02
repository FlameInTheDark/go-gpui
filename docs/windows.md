# Applications and windows

A go-gpui program owns an `Application`, which owns one or more windows. Each
window renders a *view*: a typed piece of state plus a function that turns it
into elements.

This page covers lifecycle, window creation, window options, multiple windows,
prompts, menus and the window-level controls that are not tied to a specific
element.

## Two ways to start

The root package is a convenience layer for the common case:

```go
err := gpui.Run(
	gpui.WindowOptions{Title: "Hello"},
	func(w *gpui.Window) gpui.Element {
		return gpui.Text("Hello")
	},
)
```

`Run` picks the platform backend, opens one window, draws it and runs the event
loop. It returns when the window closes.

The explicit form gives you the platform, the app and the window handle:

```go
plat, err := auto.New()
if err != nil {
	log.Fatal(err)
}
appl := core.NewApplication(plat)

handle, err := core.OpenView(
	appl,
	platform.WindowOptions{Title: "Hello"},
	func(w *core.Window, cx *app.Context[greeting]) greeting {
		return greeting{message: "Hello"}
	},
	func(g *greeting, w *core.Window, cx *app.Context[greeting]) core.Element {
		return elements.NewText(g.message)
	},
)
if err != nil {
	log.Fatal(err)
}

appl.Run()
```

Use the explicit form for typed state, more than one window, a non-default
backend, tests, or window callbacks.

## The application

`core.NewApplication(platform.Platform)` builds an application with:

| Field | Purpose |
| --- | --- |
| `Platform` | The backend that creates windows and runs the event loop. |
| `App` | The entity and effect runtime shared by every window. |
| `Text` | The text system shared by every window. |

Call `Application.Run()` once, from the same goroutine that created the platform.
On most platforms this must be the process main goroutine. `Run` blocks until the
last window opened through the application closes (or the platform quits).

`Application.WindowCount()` reports how many of its windows are still open and is
safe to call from any goroutine.

## Creating a view

There are two constructors. They differ only in how rendering is supplied.

### `OpenView`

```go
func OpenView[T any](
	a *Application,
	opts platform.WindowOptions,
	build func(*Window, *app.Context[T]) T,
	render func(*T, *Window, *app.Context[T]) Element,
) (WindowHandle[T], error)
```

- `build` runs once, inside an app update, and returns the initial state.
- `render` runs during the layout phase of every frame.
- The first frame is drawn before `OpenView` returns.

`render` receives the state, the window and a typed context. Use
`cx.Updater()` to get a mutation function for event handlers.

### `OpenWindow`

```go
func OpenWindow[T any](
	a *Application,
	opts platform.WindowOptions,
	buildRoot func(*Window, *app.Context[T]) T,
) (WindowHandle[T], error)
```

If `*T` implements `core.Render`, the window uses that method every frame:

```go
func (c *counter) Render(w *core.Window, cx *app.App) core.Element
```

If it does not, the window draws nothing until you install a root with
`Window.SetRoot` or `Window.SetRootView`. `OpenWindow` is useful when the view
type already has a rendering method and you do not need a context in that method.

### The handle

Both constructors return `WindowHandle[T]`:

```go
type WindowHandle[T any] struct {
	View   app.Entity[T]
	Window *Window
}
```

| Member | Use |
| --- | --- |
| `handle.View` | Typed entity handle: `Read`, `Update`, `Write`, `ID`. |
| `handle.Window` | The window: input, focus, prompts, drawing, platform access. |
| `handle.Update(appl, f)` | Runs `f(view, window, context)` on the UI goroutine. |

Example:

```go
handle.Update(appl, func(c *counter, w *core.Window, cx *app.Context[counter]) {
	c.count++
	cx.Notify()
})
```

Do not call `Update` while the same entity is already being updated, for example
from inside its own render function.

### Customizing platform callbacks

`OpenViewWith` and `OpenWindowWith` take an extra
`func(*platform.WindowCallbacks)` hook. The defaults route input, redraw on
resize and quit when the last window closes. Change only what you need:

```go
handle, err := core.OpenViewWith(
	appl, opts, build, render,
	func(cb *platform.WindowCallbacks) {
		original := cb.OnShouldClose
		cb.OnShouldClose = func() bool {
			if !original() {
				return false
			}
			return confirmClose()
		}
		cb.OnAppearance = func(a gc.WindowAppearance) {
			// React to a light/dark system theme change.
		}
	},
)
```

Replacing `OnClose` without calling the original skips the bookkeeping that
quits the event loop when the last window closes.

## Window options

`platform.WindowOptions` configures a window. Zero values are valid and select
defaults.

| Field | Type | Meaning |
| --- | --- | --- |
| `Title` | `string` | Window title. |
| `WindowBounds` | `*WindowBounds` | Initial bounds and windowing mode. |
| `WindowMinSize` | `*geometry.Size[geometry.Pixels]` | Minimum content size. |
| `Titlebar` | `*TitlebarOptions` | Title bar text and transparency. |
| `Focus` | `bool` | Take focus on open. |
| `Show` | `bool` | Be visible immediately. |
| `Kind` | `WindowKind` | Normal, popup or other platform kind. |
| `IsMovable` | `bool` | Allow moving. |
| `IsResizable` | `bool` | Allow resizing. |
| `IsMinimizable` | `bool` | Allow minimizing. |
| `DisplayID` | `*uint32` | Open on a specific display. |
| `WindowBackground` | `WindowBackgroundAppearance` | Opaque, transparent or blurred background. |
| `WindowDecorations` | `*WindowDecorations` | Server or client decorations. |
| `AppID` | `string` | Desktop application identifier. |
| `Icon` | `[]byte` | Window icon data. |
| `ScaleFactor` | `float32` | Initial scale override; normally zero. |
| `WindowBackgroundPx` | `*geometry.Size[geometry.Pixels]` | Headless framebuffer size. |

Build bounds with a helper:

```go
bounds := platform.WindowedBounds(geometry.BoundsPixels(0, 0, 960, 640))
minSize := geometry.SizePixels(480, 320)
opts := platform.WindowOptions{
	Title:         "Editor",
	WindowBounds:  &bounds,
	WindowMinSize: &minSize,
}
```

`WindowBoundsKind` selects windowed, maximized or fullscreen; see
[Platforms](platform.md#window-options) for the full enum list.

## Multiple windows

Every window has its own view entity and its own element tree. They share the
application runtime, text system and effect queue.

```go
type document struct {
	title string
	body  string
}

func openDocument(appl *core.Application, title string) (core.WindowHandle[document], error) {
	bounds := platform.WindowedBounds(geometry.BoundsPixels(80, 80, 720, 520))
	return core.OpenView(
		appl,
		platform.WindowOptions{Title: title, WindowBounds: &bounds},
		func(w *core.Window, cx *app.Context[document]) document {
			return document{title: title}
		},
		func(d *document, w *core.Window, cx *app.Context[document]) core.Element {
			return elements.NewDiv().
				Flex().FlexCol().FlexGrow(1).P_4().
				Child(elements.NewText(d.title)).
				Child(elements.NewText(d.body))
		},
	)
}

func main() {
	plat, err := auto.New()
	if err != nil {
		log.Fatal(err)
	}
	appl := core.NewApplication(plat)

	if _, err := openDocument(appl, "First"); err != nil {
		log.Fatal(err)
	}
	if _, err := openDocument(appl, "Second"); err != nil {
		log.Fatal(err)
	}

	// Close one window and the application keeps running.
	// Closing the last one ends Application.Run.
	appl.Run()
}
```

To close a window programmatically, call `handle.Window.PlatformWindow().Close()`
or `appl.App.RemoveWindow(handle.Window.ID())` in tests. The platform's close
callback still runs, including any `OnShouldClose` veto.

## Closing and quitting

| Call | Effect |
| --- | --- |
| `w.PlatformWindow().Close()` | Ask the platform to close this window. |
| `plat.Quit()` | End the platform event loop. |
| `appl.App.Quit()` | Mark the app as quitting. |
| `appl.App.Quitting()` | Test whether quitting was requested. |

`OnShouldClose` returns `false` to veto a close. It is the place for unsaved
changes and confirmation prompts. `OnClose` runs after the decision and is where
the default implementation decrements the window count.

## Prompts

Prompts are modal layers owned by a window. They render above the tree and take
focus until answered or dismissed.

### Message prompts

```go
resp := w.Prompt(
	core.PromptLevelWarning,          // Info, Warning or Critical
	"Discard changes?",               // title
	"The document has unsaved edits.",// message
	"",                               // optional detail
	[]core.PromptAction{
		{Label: "Discard"},
		{Label: "Cancel"},
	},
)
if resp == nil {
	// An identical prompt is already open; nothing new was queued.
	return
}
go func() {
	<-resp.Changed()          // answered, dismissed, or superseded
	if idx, ok := resp.Index(); ok && idx == 0 {
		// The first action was chosen.
	}
}()
```

`Index` reports the zero-based action index. `ok` is false when the prompt was
dismissed without an answer or superseded by another prompt.

### Input prompts

```go
resp := w.PromptForInput(
	core.PromptLevelInfo,
	"Rename file",
	"",
	"",
	"new name.txt",   // placeholder
	"untitled.txt",   // default value
)
if resp != nil {
	go func() {
		<-resp.Changed()
		if name, ok := resp.Value(); ok {
			rename(name)
		}
	}()
}
```

Prompts are per window. `PromptCount`, `DismissPrompt` and `PromptAnswer` are
available for custom flows; most apps only need `Prompt` and `PromptForInput`.

## Application menus

A window can publish a menu bar. The menu model is platform-neutral, and
`elements.MenuBar` renders it inside your tree:

```go
w.SetAppMenu([]core.Menu{
	core.NewMenu("File",
		core.MenuHandler("New Window", func(w *core.Window) { openNewWindow() }),
		core.MenuHandler("Open...", func(w *core.Window) { showOpenDialog() }),
		core.MenuSeparator(),
		core.MenuAction("Quit", quitAction{}),
	),
	core.NewMenu("Edit",
		core.MenuHandler("Copy", func(w *core.Window) { copySelection(w) }),
		core.MenuHandler("Paste", func(w *core.Window) { paste(w) }),
	),
})
```

- `MenuAction` dispatches a typed action through the keymap/action system.
- `MenuHandler` runs a plain function and needs no registry entry.
- `MenuSeparator` draws a divider.
- `MenuItem.MenuDisabled()` and `MenuItem.MenuKeystroke("ctrl+s")` adjust an item.

Use `elements.NewMenuBar()` in the root tree to display `w.AppMenu()`. Native
menu integration varies by backend; the element version is the portable option.
Actions and key bindings are covered in [Actions and keymaps](keymaps.md).

## Window controls

The `Window` exposes frame-level state and behavior:

| Method | Effect |
| --- | --- |
| `w.Refresh()` | Mark dirty and request a frame. |
| `w.Draw()` | Draw immediately (UI goroutine, not from render). |
| `w.IsDirty()`, `w.NotDrawing()` | Query the draw state. |
| `w.ScheduleFrame()` | Request a frame without changing state. |
| `w.OnNextFrame(func(*Window))` | Run a callback once before the next frame. |
| `w.ScheduleAfter(d, func(*Window))` | Run after a delay where timers are supported. |
| `w.SetWindowTitle(s)`, `w.WindowTitle()` | Change or read the title. |
| `w.Zoom()`, `w.SetZoom(z)` | Read or set UI zoom. |
| `w.ZoomIn()`, `w.ZoomOut()`, `w.ZoomReset()` | Common zoom steps. |
| `w.ScaleFactor()` | Display scale (logical to physical). |
| `w.LogicalContentSize()` | Current content size in logical pixels. |
| `w.RemSize()`, `w.SetRemSize(px)` | Base rem unit, 16 px by default. |
| `w.IsFocused()`, `w.IsWindowActive()` | Focus and activation state. |
| `w.PlatformWindow()` | Backend window for fullscreen, minimize, drag, dialogs. |
| `w.AssetSource()`, `w.SetAssetSource(fn)` | Resolve asset paths for images and SVG. |

The platform window offers the native operations:

```go
pw := w.PlatformWindow()
pw.SetTitle("Renamed")
pw.Minimize()
pw.ToggleMaximize()
pw.ToggleFullscreen()
pw.StartWindowDrag()
pw.Close()
```

Features vary by backend. Check capabilities before relying on them; see
[Platforms](platform.md#capabilities).

## Text style and rem

Text style is inherited. Set a base on the root container and override locally:

```go
elements.NewDiv().
	Font(font.Font{Family: "Inter"}).
	TextSize(geometry.PixelsLength(geometry.Px(14))).
	LineHeight(geometry.RelativeDefinite(1.5)).
	TextColor(gc.RGB(0xe6e6e6).Hsla()).
	Child(elements.NewText("Inherited"))
```

The window also carries a base text style pushed at creation
(`style.DefaultTextStyle`). `Window.WithTextStyle` applies a refinement to a
subtree during custom painting. For app code, prefer container styles: they are
part of the cascade and survive tree rebuilds.

`rem` units resolve against `Window.RemSize()`, not the font size. Override it
for a dense UI:

```go
w.WithRemSize(geometry.Px(14), func() {
	// elements built in this scope use 14 px as 1rem
})
```

## Assets

`Image` and `Svg` elements can load from a path. The window resolves paths with
its asset source:

```go
w.SetAssetSource(func(path string) ([]byte, bool) {
	data, err := os.ReadFile(filepath.Join("assets", path))
	return data, err == nil
})

elements.NewSvg("icons/check.svg")
```

The default source reads from the working directory. Embedding assets with
`embed.FS` and installing a source function is the portable approach.

## Capturing a frame

The window can render itself to an image, which is useful for debugging and
tests:

```go
img := w.RenderToImage()          // *render.RenderImage
rgba := core.ImageToRGBA(img)     // *image.RGBA
```

With the headless backend, `headless.Window.PNG()` encodes the last frame
directly. See [Testing](testing.md).

## Next steps

- [Elements](elements.md) for what to put in a window.
- [Events and input](events.md) for handlers and focus.
- [Actions and keymaps](keymaps.md) for menus and shortcuts.
- [Platforms](platform.md) for backend-specific behavior.
