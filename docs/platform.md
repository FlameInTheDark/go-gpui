# Platforms

The `platform` package isolates operating-system integration: event loops,
windows, monitors, clipboard, native dialogs, notifications and cursors.
Application code normally uses one platform selected by `platform/auto`, while
tests swap in `platform/headless`.

This page covers backend selection, window options, window controls, system
services and custom decorations.

## Choosing a backend

```go
backend, err := auto.New()
if err != nil {
	log.Fatal(err)
}

application := gpui.NewApplication(backend)
```

`auto.New` chooses at build time and at startup:

| OS | Backend |
| --- | --- |
| Windows | Win32 message loop, Direct3D 11 presentation with a software fallback. |
| Linux | X11 when `$DISPLAY` is set, presenting through Vulkan when the loader and a driver are available (software fallback); native Wayland when only `$WAYLAND_DISPLAY` is set, with the same Vulkan path and a `wl_shm` software fallback. |
| BSD | X11 when `$DISPLAY` is set, presenting with the software rasterizer. The Wayland backend and the Vulkan renderer are Linux-only. |
| Other | Returns an error; use the headless backend. |

The headless backend renders to an in-memory image and delivers synthetic
input:

```go
hp := headless.New(geometry.SizePixels(800, 600))
application := gpui.NewApplication(hp)
```

Tests use it to assert pixels and exercise the real dispatch path. See
[Testing](testing.md).

If you need a specific platform value, the backends are ordinary packages:
`platform/windows`, `platform/x11` and `platform/wayland` (Linux only). Most
programs should not import them directly. The Wayland backend loads
`libwayland-client.so.0`
at runtime; it ships with every Wayland desktop, so no development package is
needed to build or run.

## Window options

```go
bounds := platform.WindowedBounds(geometry.BoundsPixels(100, 80, 900, 640))
decorations := platform.DecorationsServer
opts := platform.WindowOptions{
	Title:        "Project",
	WindowBounds: &bounds,
	WindowMinSize: &geometry.Size[geometry.Pixels]{
		Width:  geometry.Px(480),
		Height: geometry.Px(320),
	},
	WindowBackground:  platform.BackgroundOpaque,
	WindowDecorations: &decorations,
	Kind:              platform.WindowKindNormal,
	Focus:             true,
	Show:              true,
	IsResizable:       true,
	IsMovable:         true,
	IsMinimizable:     true,
}
```

| Field | Meaning |
| --- | --- |
| `Title` | Window title. |
| `WindowBounds` | Initial bounds and windowed/maximized/fullscreen mode. |
| `WindowMinSize` | Minimum client size. |
| `WindowBackground` | `BackgroundOpaque`, `BackgroundTransparent` or `BackgroundBlurred`. |
| `WindowDecorations` | `DecorationsServer` (native) or `DecorationsClient` (app-drawn). |
| `Kind` | `WindowKindNormal`, `PopUp`, `Floating` or `Dialog`. |
| `Focus`, `Show` | Whether the window starts focused and visible. |
| `IsMovable`, `IsResizable`, `IsMinimizable` | Native capabilities. |
| `DisplayID` | Target monitor. |
| `ScaleFactor` | Initial scale override; the backend normally derives it. |
| `AppID` | Application identifier used by the desktop. |
| `Icon` | Window icon bytes. |

`platform.WindowedBounds(bounds)` is the common constructor.
`platform.WindowBounds{Kind: platform.WindowBoundsMaximized, Bounds: b}` starts
maximized, and `WindowBoundsFullscreen` starts fullscreen.

A minimal window needs only a title:

```go
platform.WindowOptions{Title: "Hello"}
```

`OpenViewWith` lets you adjust the platform callbacks before the window is
created:

```go
handle, err := gpui.OpenViewWith(
	application,
	opts,
	build,
	render,
	func(cb *platform.WindowCallbacks) {
		previous := cb.OnAppearance
		cb.OnAppearance = func(a color.WindowAppearance) {
			previous(a)
			repaintForAppearance(a)
		}
	},
)
```

Keep the default callbacks unless you mean to replace them: they route input,
redraw on resize and quit the application when the last window closes.

## Window controls

`w.PlatformWindow()` returns the backend window. The `gpui.Window` also
forwards the common operations:

| Call | Effect |
| --- | --- |
| `w.SetWindowTitle(title)` | Change the title. |
| `w.ZoomIn()`, `w.ZoomOut()`, `w.ZoomReset()` | Content zoom, not OS zoom. |
| `w.ScaleFactor()` | HiDPI scale factor. |
| `pw.Resize(size)` | Resize the client area. |
| `pw.Bounds()`, `pw.ContentSize()` | Logical outer bounds and client size. |
| `pw.Minimize()` | Minimize. |
| `pw.ToggleFullscreen()` | Toggle fullscreen. |
| `pw.Activate()` | Raise and focus. |
| `pw.Close()` | Close the window. |
| `pw.Hide()`, `pw.Show()` | Hide or show. |
| `pw.IsActive()`, `pw.IsMaximized()`, `pw.IsFullscreen()` | State queries. |
| `pw.SetTitle(title)` | Title without going through the window. |

Closing the last window ends `Application.Run`. To quit regardless of window
count, call `w.App().Quit()` or `application.Platform.Quit()`.

### Displays and scale

```go
for _, display := range application.Platform.Displays() {
	log.Printf("display %d: %v @ %.2fx",
		display.ID, display.Bounds, display.ScaleFactor)
}

primary, ok := application.Platform.PrimaryDisplay()
```

Layout works in logical pixels. The scale factor converts to device pixels at
present time; a window moved between a 1x and a 2x monitor receives a resize
callback with the new scale. The headless backend reports the scale given at
construction.

### Appearance

The system light/dark preference is available in two places:

```go
appearance := w.PlatformWindow().Appearance()
palette := color.ColorsForAppearance(appearance)
```

`color.WindowAppearanceLight` and `WindowAppearanceDark` are the values.
Intercept `WindowCallbacks.OnAppearance` if the UI must rebuild on a change.

## Clipboard

Clipboard access is platform-wide, not per window:

```go
item, ok := application.Platform.ReadClipboard()
if ok {
	if item.HasImage() {
		useImage(item.Image)
	} else {
		useText(item.Text)
	}
}

application.Platform.WriteClipboard(platform.ClipboardItem{Text: "copied"})
```

`ClipboardItem` holds `Text` and an optional `Image`. Copy/paste handlers
usually also call `w.Refresh()` after writing, because the UI may show a
"copied" state.

## Native dialogs

File dialogs block until the user answers, so call them from an event handler
or a scheduled callback, never during render:

```go
paths, ok := application.Platform.PromptForPaths(platform.FileDialogOptions{
	Files:    true,
	Multiple: true,
	Prompt:   "Add files",
})
if ok {
	addFiles(paths)
}

path, ok := application.Platform.PromptForPath(platform.FileDialogOptions{
	Files:    true,
	Prompt:   "Export as",
	FileName: "report.txt",
})
```

`PromptForPaths` is the open dialog; `PromptForPath` is the save dialog and
uses `FileName` as the suggested name. `ok == false` means cancelled or
unavailable on the backend.

`Platform.OpenURL(url)` opens a link in the system browser or handler:

```go
if err := application.Platform.OpenURL("https://example.com"); err != nil {
	log.Print(err)
}
```

## Notifications

```go
err := application.Platform.SendNotification(platform.Notification{
	Title: "Build finished",
	Body:  "3 warnings, 0 errors",
})
```

Support depends on the desktop. A backend may return an error rather than
silently dropping the notification, so log it when the notification matters.

## Screen capture

```go
img, ok := application.Platform.CaptureDisplay(0) // 0 = primary
if ok {
	// img is the monitor's current pixels
}
```

This is useful for screenshot tools and tutorials. It is unrelated to
`w.RenderToImage()`, which captures the application's own frame.

## Cursors

Elements request a cursor while hovered; the window resolves the request and
passes it to the platform. For a window-wide override, call the platform:

```go
application.Platform.SetCursor(platform.CursorDefault)
```

Prefer per-element cursors. A global cursor set in a handler can stick after
the operation finishes unless it is reset.

## Capabilities

Not every backend implements every service. Each API reports availability
through its result rather than a separate capability table:

| Feature | Check | When unavailable |
| --- | --- | --- |
| Client decorations | `pw.SupportsCustomDecorations()` | The native frame remains. |
| Open/save dialogs | `ok` from `PromptForPath` / `PromptForPaths` | `false` means cancelled or unavailable. |
| Notifications | Error from `SendNotification` | Show an in-app banner instead. |
| Clipboard read | `ok` from `ReadClipboard` | Fall back to an application buffer. |
| Display capture | `ok` from `CaptureDisplay` | Use `w.RenderToImage()` for the app's own frame. |
| URL opening | Error from `OpenURL` | Copy the URL to the clipboard. |
| Fullscreen and maximize | Window state queries | The call is a no-op on backends without a concept of it. |

The headless backend implements the deterministic subset: windows, input,
drawing and an in-memory clipboard. Dialogs report cancelled, display capture
is unavailable, and URL opening and notifications are accepted as no-ops so a
test can run the same code path without side effects.

## Custom window frames

`DecorationsClient` asks the platform to drop the native frame so the
application can draw its own title bar and border. On Windows this keeps the
system shadow, snap and resize edges; the client area extends to the window
edge.

```go
decorations := platform.DecorationsClient
opts := platform.WindowOptions{
	Title:             "Custom frame",
	WindowDecorations: &decorations,
}
```

Inside the app, use the platform window for the caption behaviours:

```go
pw := w.PlatformWindow()
if pw.SupportsCustomDecorations() {
	// The title bar's press handler:
	pw.StartWindowDrag()

	// Double-click on the title bar:
	pw.ToggleMaximize()

	// The window menu button:
	pw.ShowWindowMenu(position)
}
```

`StartWindowDrag` runs the native move loop where the platform supports it.
`ToggleMaximize` switches between maximized and restored. `ShowWindowMenu`
opens the system menu at a logical position.

A custom frame must draw its own close, minimize and maximize controls. Give
the caption buttons `OnMouseDown` handlers that call `w.StopPropagation()` so a
press on a button does not also start a window drag from the bar underneath.

## Threading

The platform owns the UI thread and the event loop. Rules:

- Create the platform, open windows and call `Run` from the same goroutine,
  normally `main`.
- Touch windows and app state only on that goroutine.
- Worker goroutines publish results with
  `application.Platform.DispatchOnMainThread`.
- Install the dispatcher once so `app.DispatchOnMainThread` uses it:

```go
app.SetMainThreadDispatcher(application.Platform.DispatchOnMainThread)
```

The headless backend dispatches inline. That is fine for single-threaded tests
and wrong for testing a real worker-to-UI handoff.

## Environment variables

The Windows, X11 and Wayland backends read a few variables for diagnosis and tuning:

| Variable | Effect |
| --- | --- |
| `GPUI_RENDERER` | Windows: `auto`, `hardware`, `warp` or `gdi` (`gdi` forces software). Linux X11 and Wayland: `auto`/`vulkan`/`hardware` try Vulkan, `software`/`cpu`/`off` force the software path. |
| `GPUI_VSYNC` | `0` presents immediately instead of waiting for vblank (D3D11 and Vulkan). |
| `GPUI_DEBUG` | Logs the selected renderer and enables frame diagnostics in examples. |
| `GPUI_FONTS_GAMMA` | Font gamma used by the D3D11 and Vulkan text paths. |
| `GPUI_FONTS_GRAYSCALE_CONTRAST` | Grayscale text contrast. |
| `GPUI_FONTS_SUBPIXEL_CONTRAST` | Subpixel text contrast. |

These are backend details, not API. An application should behave the same on
every renderer; use them to diagnose a machine-specific problem.

## Writing a backend

Implement `platform.Platform` and `platform.PlatformWindow`. The interfaces
are small but strict about threading:

- `Platform.Run(onFinish)` runs the OS loop and calls `onFinish` once the loop
  starts.
- `Platform.OpenWindow` creates a window with the supplied callbacks.
- `PlatformWindow.Draw(scene)` presents a finished `render.Scene`.
- `RequestFrame` asks the backend for a frame; input and timer callbacks
  re-enter the window through the callbacks supplied at creation.
- Optionally implement `platform.WindowRenderer` (`RendererInfo() string`) so
  the debug overlay can name the presentation path in use, for example
  `"Vulkan (X11)"` or `"software (GDI)"`.

The headless backend is the reference implementation for a minimal host. The
Win32 backend shows the full presentation path: Direct3D 11 with a software
fallback, DPI handling, IME, clipboard, dialogs and custom decorations.

## Next steps

- [Applications and windows](windows.md): the application-facing lifecycle.
- [Testing](testing.md): the headless backend in practice.
- [Architecture](architecture.md): how a scene reaches the screen.
