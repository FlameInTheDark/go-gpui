# Events and input

Input arrives as platform events. The window turns them into dispatch walks
through the element tree, and `Div` exposes one handler per interesting event.
Handlers receive the window and run on the UI goroutine, so they can update
state, focus another element, open a prompt or request a redraw.

This page covers pointer events, keyboard focus, propagation, drag and drop,
scroll, touch gestures and the event objects themselves.

## The event flow

A single input event goes through the window in three steps:

1. **Hit testing.** The pointer position is tested against every hitbox
   registered during the previous frame. The topmost hitboxes form a path from
   the window root to the target element.
2. **Dispatch.** Capture handlers run from the root down to the target, then
   the target's own handlers run, then bubble handlers run from the target back
   up to the root.
3. **Effects.** Handlers may stop propagation, prevent the platform default,
   move focus, or mark the window dirty with `w.Refresh()`.

`StopPropagation()` stops the walk immediately. `PreventDefault()` records that
the application consumed the event; `w.DefaultPrevented()` reports it later.
Neither call is needed for a redraw — `Refresh` handles that.

```go
button := elements.NewDiv().
	ID(elements.ButtonID("delete")).
	OnClick(func(ev core.ClickEvent, w *core.Window) {
		removeSelected()
		w.Refresh()
	})
```

`OnClick` needs a stable id. Without one the window derives an id from the
element's position, which is fine for static decoration and wrong for anything
that reorders.

## Pointer events

| Handler | Fires when |
| --- | --- |
| `OnClick(f)` | Left press and release both land on the element. |
| `OnMouseDown(f)`, `OnMouseUp(f)` | Left press or release on the element. |
| `OnMouseDownCapture(f)` | Capture-phase left press, before descendants. |
| `OnRightDown(f)` | Right press. |
| `OnAnyMouseDown(f)`, `OnAnyMouseUp(f)` | Any button. |
| `OnMouseMove(f)` | Pointer motion over the element. |
| `OnHover(f)` | Hover starts (`true`) and ends (`false`). |
| `OnMouseDownOut(f)` | A press outside the element; useful for dismissing popovers. |
| `OnDrag(f)` | Pointer drag deltas while pressed. |

The event types are plain structs:

```go
type MouseDownEvent struct {
	Button     platform.MouseButton
	Position   geometry.Point[geometry.Pixels]
	Modifiers  keymap.Modifiers
	ClickCount int
	FirstMouse bool
}

type ClickEvent struct {
	Down platform.MouseDownEvent
	Up   platform.MouseUpEvent
}
```

A click handler can read modifier keys and the click count for
double-click behaviour:

```go
row.OnClick(func(ev core.ClickEvent, w *core.Window) {
	if ev.Down.ClickCount == 2 {
		openEditor()
	}
	if ev.Down.Modifiers.Platform {
		toggleSelection()
	}
	w.Refresh()
})
```

Positions are logical pixels relative to the window's client area. Use
`w.MousePosition()` in paint code when you need the current pointer position
without waiting for an event.

### Hover

Hover is stateful. The callback fires once when the pointer enters and once
when it leaves, even if many move events happen in between:

```go
card.OnHover(func(hovered bool, w *core.Window) {
	hoveredID = ""
	if hovered {
		hoveredID = "card"
	}
	w.Refresh()
})
```

Hover is suppressed while a drag is in flight and after keyboard input, so a
keyboard user does not see hover styling triggered by a stationary pointer.

### Cursor

The window resolves the hovered element's cursor request each frame and applies
it through the platform:

```go
elements.NewDiv().CursorPointer()
elements.NewDiv().CursorText()
elements.NewDiv().Cursor(style.MouseCursorResizeLeftRight)
```

`CursorPointer`, `CursorText`, `CursorDefault`, `CursorNotAllowed`,
`CursorGrab`, `CursorGrabbing` and the resize cursors are the common shapes.

## Keyboard focus

Keyboard events go to the focused element, not to every element under the
pointer. A focusable element must:

1. Have an id.
2. Contain a tab stop or be focused explicitly.

```go
handle := core.NewFocusHandle()

list := elements.NewDiv().
	ID(elements.ButtonID("task-list")).
	TrackFocus(handle).
	TabStop(true).
	OnKeyDown(func(ev platform.KeyDownEvent, w *core.Window) {
		switch ev.Keystroke.Key {
		case "up":
			selectPrev()
		case "down":
			selectNext()
		case "space":
			toggleSelected()
		case "delete", "backspace":
			removeSelected()
		}
		w.Refresh()
	})
```

Focus the element from a handler or after layout:

```go
w.Focus(handle)
```

Focus-related window methods:

| Method | Purpose |
| --- | --- |
| `w.Focus(handle)` | Move focus to the handle. |
| `w.FocusNext()`, `w.FocusPrev()` | Move to the next or previous tab stop. |
| `w.Focused()` | The currently focused handle. |
| `w.IsFocused()`, `w.IsWindowActive()` | Window-level focus state. |
| `w.ContainsFocused(handle)` | Whether focus is inside the handle's subtree. |
| `w.Blur()` | Clear focus. |
| `w.LastInputWasKeyboard()` | Whether the last input was a key. |

Use `FocusStyle` for the ring and `FocusVisibleStyle` when the ring should only
appear for keyboard navigation, matching the `:focus-visible` convention:

```go
input := elements.NewDiv().
	FocusStyle(func(s *style.StyleRefinement) {
		s.BorderColor(accent)
	}).
	FocusVisibleStyle(func(s *style.StyleRefinement) {
		s.Border_2().BorderColor(accent)
	})
```

Tab order follows paint order unless overridden. `w.InsertTabStop(handle, index)`
assigns an explicit index while painting; the common path is `TabStop(true)`
and source order.

### Key events

```go
type KeyDownEvent struct {
	Keystroke            keymap.Keystroke
	IsHeld               bool
	PreferCharacterInput bool
}
```

`Keystroke.Key` is the lowercase key name: a single character such as `"a"`,
or a named key such as `"space"`, `"backspace"`, `"left"`, `"escape"` or
`"enter"`. `Keystroke.KeyChar` holds the character the key would type,
including shifted variants. `Keystroke.Modifiers` reports
`Control`, `Alt`, `Shift`, `Platform` and `Function`.

When you implement a text field, prefer `KeyChar` for printable input and
`Key` for control keys:

```go
OnKeyDown(func(ev platform.KeyDownEvent, w *core.Window) {
	switch ev.Keystroke.Key {
	case "enter":
		commit()
	case "backspace":
		backspace()
	default:
		if ev.Keystroke.KeyChar != "" {
			insert(ev.Keystroke.KeyChar)
		}
	}
	w.Refresh()
})
```

For complete keyboard command handling with named actions and multi-key
sequences, see [Actions and keymaps](keymaps.md). `OnKeyDown` is the direct,
per-element path.

## Scroll

`OnScroll` receives wheel, trackpad and touch-pan input:

```go
type ScrollEvent struct {
	Position   geometry.Point[geometry.Pixels]
	Delta      platform.ScrollDelta
	Modifiers  keymap.Modifiers
	TouchPhase platform.TouchPhase
	Source     platform.ScrollSource
}
```

A scroll delta is expressed in either pixels or lines:

```go
pane.OnScroll(func(ev platform.ScrollEvent, w *core.Window) {
	offset += ev.Delta.Pixels.Y.AsF32()
	offset += ev.Delta.Lines.Y * 18 // approximately one line
})
```

Use `ev.Delta.PixelDelta(lineHeight)` when you want a single value regardless
of how the device reported the scroll.

Most scroll containers do not hand-roll this. Set `OverflowYScroll()` and the
element maintains an offset, draws a scrollbar and consumes wheel input. Use
`ScrollHandle` to control or observe it:

```go
scroll := elements.NewScrollHandle()

pane := elements.NewDiv().
	ID(elements.ButtonID("log")).
	OverflowYScroll().
	TrackScroll(scroll).
	Child(content)

scroll.ScrollToBottom()
scroll.ScrollTopBy(-40)
top := scroll.Top()
```

`ScrollHandle` also exposes `MaxTop`, `ContentSize`, `ViewportSize`,
`ScrollToTop`, `SetTop` and `Autoscroll`/`StopAutoscroll`. Requests apply on
the next prepaint, so a handler can request a scroll and refresh in any order.

## Drag and drop

Dragging starts when a left press moves more than `elements.DragThreshold`
logical pixels. A source element describes the drag; targets receive the
payload on release.

```go
type FilePayload struct {
	Name string
}

source := elements.NewDiv().
	ID(elements.ButtonID("file-row")).
	Drag(func(w *core.Window) *core.DragState {
		return &core.DragState{
			Payload: FilePayload{Name: "notes.txt"},
			Content: "notes.txt", // chip painted under the cursor
		}
	})

target := elements.NewDiv().
	ID(elements.ButtonID("trash")).
	OnDropType("main.FilePayload", func(payload any, w *core.Window) {
		file := payload.(FilePayload)
		deleteFile(file.Name)
		w.Refresh()
	}).
	DragOverStyle(func(s *style.StyleRefinement) {
		s.BgColor(dangerSurface)
	})
```

`DragState` carries:

| Field | Meaning |
| --- | --- |
| `Payload any` | The typed value being dragged. |
| `Content string` | Short label painted when `View` is nil. |
| `View Element` | Custom element painted under the cursor. |
| `Origin Point` | Where the press started. |
| `CursorOffset Point` | Offset of the pointer inside the drag view. |

`DragState.Type()` returns the payload's type name, which is what
`OnDropType` compares. Use it when the payload type is defined in a different
package and its name is not obvious.

For a payload-only source:

```go
source.OnDragStart(func(w *core.Window) any {
	return FilePayload{Name: selected}
})
```

`OnDragStarted(f)` runs when the drag actually leaves the source and is the
place to change the source's appearance. The window paints the drag view; you
do not draw it yourself.

Drop targets accept any payload with `OnDrop`. Compatibility also considers the
element's hitbox: the pointer must be over the target when the button is
released.

## Touch and gestures

Touch input is recognized by the portable gesture layer. Taps synthesize mouse
presses and releases, so click handlers work unchanged. The explicit touch
handlers give you the raw phases:

| Handler | Event |
| --- | --- |
| `OnPinch(f)` | `platform.PinchEvent` with `Delta` and `Phase`. |
| `OnLongPress(f)` | `platform.LongPressEvent`. |
| `OnTouchDrag(f)` | `platform.TouchDragEvent`. |
| `OnBackGesture(f)` | `platform.BackGestureEvent`, with `Progress` in `[0, 1]`. |
| `OnFileDrop(f)` | `platform.FileDropEvent` for external file drags. |

```go
undoBar.OnBackGesture(func(ev platform.BackGestureEvent, w *core.Window) {
	progress = ev.Progress
	if ev.Phase == platform.BackGestureCommitted {
		goBack()
	}
	w.Refresh()
})
```

`platform.SetGestureTuning` adjusts recognition thresholds and physics for the
whole process; most applications accept the defaults.

## Drag files from the desktop

`OnFileDrop` reports three phases:

```go
type FileDropEvent struct {
	Kind     platform.FileDropKind
	Position geometry.Point[geometry.Pixels]
	Paths    []string
}
```

`Kind` is `FileDropEntered`, `FileDropPending`, `FileDropSubmit`,
`FileDropExited` or `FileDropEnded`. Entered and Pending report the paths
hovering over the window, Submit is the release, and Exited/Ended close the
interaction. The paths are absolute. Use a full-window overlay to highlight the
drop zone while `Kind` is `Entered` or `Pending`.

## Accessibility actions

Assistive technology can invoke actions on an element without a pointer. The
element declares a role and label, then listens for the action:

```go
elements.NewDiv().
	A11y(core.AccessibilityButton, "Clear finished tasks").
	TabStop(true).
	OnA11yAction(core.AccessibilityActionDefault, func(_ any, w *core.Window) {
		clearDone()
		w.Refresh()
	})
```

See [Elements](elements.md#accessibility) for the role list and the ARIA state
methods.

## Writing a handler

Handlers are ordinary Go closures. Three patterns keep them manageable.

**Capture the state owner once during render.** A typed view's updater is the
normal way to change state:

```go
func (v *TaskList) render(w *core.Window, cx *app.Context[TaskList]) core.Element {
	update := cx.Updater()
	return elements.NewDiv().
		Child(elements.NewDiv().
			OnClick(func(_ core.ClickEvent, w *core.Window) {
				update(func(v *TaskList) { v.showDone = !v.showDone })
			}).
			Child(elements.NewText("Toggle finished")))
}
```

**Stop propagation only when you mean it.** A handler on a row and a handler on
a delete button inside that row will both fire unless the button stops the
event:

```go
deleteButton.OnClick(func(_ core.ClickEvent, w *core.Window) {
	remove(rowID)
	w.StopPropagation()
	w.Refresh()
})
```

**Refresh once per change.** A handler may mutate several values; call
`w.Refresh()` at the end. Repeated refreshes are coalesced, but the single call
is clearer.

## Input in tests

The headless platform delivers synthetic input through the same dispatch path:

```go
hw := hp.LastWindow() // hp is the headless platform from the harness
hw.DispatchInput(platform.MouseDownEvent{
	Button:   platform.ButtonLeft,
	Position: geometry.PointPixels(40, 20),
})
hw.DispatchInput(platform.MouseUpEvent{
	Button:   platform.ButtonLeft,
	Position: geometry.PointPixels(40, 20),
})
```

See [Testing](testing.md) for a complete harness.

## Next steps

- [Actions and keymaps](keymaps.md): named commands and shortcut sequences.
- [State and reactivity](reactivity.md): turning handler mutations into redraws.
- [Elements](elements.md): the full interaction surface of `Div`.
