# Tutorial: build a task list

This tutorial builds a small but complete application: a task list with text
input, click and keyboard interaction, focus handling, a confirmation prompt and
a close veto. It introduces every layer of go-gpui once, in the order you need
them.

The finished program is
[`examples/tutorial/main.go`](../examples/tutorial/main.go). Run it with:

```sh
go run ./examples/tutorial
```

What you will build:

- A header with an item count.
- A single-line text input driven by key events.
- A task list with hover, selection and per-row delete.
- Tab focus between the input and the list.
- A modal prompt before clearing finished tasks.
- A modal prompt when closing the window with unfinished work.

The snippets below use a small theme. The values are defined in step 8; assume
they are in scope while reading the earlier steps.

## 1. The window and a static layout

Start with an `Application` and a typed view. `core.OpenView` builds the state
once, calls your render method for the first frame, and returns a handle.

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

type task struct {
	title string
	done  bool
}

type taskList struct {
	tasks []task
	draft string
}

func (s *taskList) render(w *core.Window, cx *app.Context[taskList]) core.Element {
	return elements.NewDiv().
		Flex().FlexCol().FlexGrow(1).
		BgColor(gc.RGB(0x1e1e2e).Hsla()).
		TextColor(gc.RGB(0xcdd6f4).Hsla()).
		Child(elements.NewDiv().
			Flex().ItemsCenter().JustifyBetween().
			Px_4().Py_2().
			Child(elements.NewText("Tasks")).
			Child(elements.NewText(fmt.Sprintf("%d items", len(s.tasks))))).
		Child(elements.NewDiv().
			Flex().FlexCol().Gap_2().P_4().
			Children(rows(s.tasks)...))
}

func rows(tasks []task) []core.Element {
	out := make([]core.Element, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, elements.NewText(t.title))
	}
	return out
}

func main() {
	plat, err := auto.New()
	if err != nil {
		log.Fatal(err)
	}
	appl := core.NewApplication(plat)

	bounds := platform.WindowedBounds(geometry.BoundsPixels(0, 0, 420, 520))
	_, err = core.OpenView(
		appl,
		platform.WindowOptions{Title: "Tasks", WindowBounds: &bounds},
		func(w *core.Window, cx *app.Context[taskList]) taskList {
			return taskList{tasks: []task{
				{title: "Read the tutorial", done: true},
				{title: "Build an app"},
			}}
		},
		(*taskList).render,
	)
	if err != nil {
		log.Fatal(err)
	}
	appl.Run()
}
```

There is no stylesheet: layout and appearance are methods on the element. The
tree is rebuilt from `s` on every frame.

## 2. State and updates

The view state is a plain Go struct owned by the app. To change it, capture an
updater during render and call it from a handler:

```go
func (s *taskList) addTask(update func(func(*taskList))) {
	title := strings.TrimSpace(s.draft)
	if title == "" {
		return
	}
	update(func(state *taskList) {
		state.tasks = append(state.tasks, task{title: title})
		state.draft = ""
	})
}
```

`update` applies the mutation and calls `cx.Notify()`, which marks the view dirty
and schedules another frame. Never mutate `s` directly in a handler: the window
does not know the state changed.

For state that is not tied to a view, `app.Entity[T]` provides the same update
and notification model. See [State and reactivity](reactivity.md).

## 3. A text input from primitives

go-gpui does not ship a text-input widget; text input is composed from a focus
handle, a key handler and a caret. That keeps the input behavior explicit and
lets you decide exactly which keys do what.

Add two focus handles to the state. Create them once, in the constructor:

```go
type taskList struct {
	tasks      []task
	draft      string
	selected   int
	inputFocus core.FocusHandle
	listFocus  core.FocusHandle
}

func newTaskList(*core.Window, *app.Context[taskList]) taskList {
	return taskList{
		tasks: []task{
			{title: "Read the tutorial", done: true},
			{title: "Build an app"},
		},
		selected:   1,
		inputFocus: core.NewFocusHandle(),
		listFocus:  core.NewFocusHandle(),
	}
}
```

Render the input as a focusable box:

```go
func (s *taskList) renderInput(w *core.Window, update func(func(*taskList))) core.Element {
	placeholder := "Add a task and press Enter..."
	value := elements.NewText(placeholder).WithTextColor(dim)
	if s.draft != "" {
		value = elements.NewText(s.draft).WithTextColor(text)
	}

	return elements.NewDiv().
		ID(elements.ButtonID("task-input")).
		Flex().ItemsCenter().Gap_2().
		Mx_4().Mt_4().Px_4().Py_2().
		BgColor(surface).Rounded_Lg().CursorText().
		TrackFocus(s.inputFocus).
		OnKeyDown(func(ev platform.KeyDownEvent, w *core.Window) {
			ks := ev.Keystroke
			if ks.Modifiers.Control || ks.Modifiers.Alt || ks.Modifiers.Platform {
				return
			}
			switch ks.Key {
			case "backspace":
				update(func(state *taskList) {
					if state.draft != "" {
						r := []rune(state.draft)
						state.draft = string(r[:len(r)-1])
					}
				})
			case "enter", "return":
				s.addTask(update)
			case "tab":
				w.Focus(s.listFocus)
			case "escape":
				update(func(state *taskList) { state.draft = "" })
			default:
				if ch := ks.KeyChar; ch != "" && len([]rune(ch)) == 1 {
					update(func(state *taskList) { state.draft += ch })
				}
			}
		}).
		Child(value).
		Child(elements.NewDiv().
			W_Px().H_3p5().
			BgColor(accent))
}
```

Details that are easy to miss:

- `TrackFocus` makes a click on the box focus the handle and adds it to the tab
  order. Without it, `OnKeyDown` never fires.
- `KeyChar` is the character the key would type. It is empty for navigation and
  modifier combinations, so check it rather than mapping key names to letters.
- `Key` is lowercase and uses names such as `"backspace"`, `"enter"`, `"tab"`,
  `"escape"`, `"left"`, `"space"`.
- The caret is just a 1 px div. It is not a separate widget.

## 4. Rows, clicks and hover

A row is a `Div` with an id, hover styling and a click handler. Give every row a
stable id derived from its index so hit testing and transitions survive
re-renders:

```go
func (s *taskList) renderRow(ix int, t task, update func(func(*taskList))) core.Element {
	bg := surface
	if ix == s.selected {
		bg = hover
	}
	titleColor := text
	if t.done {
		titleColor = dim
	}

	return elements.NewDiv().
		ID(elements.ButtonID(fmt.Sprintf("task-row-%d", ix))).
		Flex().ItemsCenter().JustifyBetween().
		Px_4().Py_2().Rounded_Lg().BgColor(bg).
		Hover(func(r *style.StyleRefinement) { r.BgColor(hover) }).
		Transition(style.Transition{
			DurationMS: 120,
			Properties: style.TransitionColor,
		}).
		OnClick(func(_ core.ClickEvent, w *core.Window) {
			update(func(state *taskList) {
				if ix < len(state.tasks) {
					state.tasks[ix].done = !state.tasks[ix].done
				}
			})
		}).
		Child(elements.NewText(t.title).WithTextColor(titleColor)).
		Child(elements.NewDiv().
			ID(elements.ButtonID(fmt.Sprintf("task-del-%d", ix))).
			Px_2().CursorPointer().
			Child(elements.NewText("x").WithTextColor(red)).
			OnClick(func(_ core.ClickEvent, w *core.Window) {
				w.StopPropagation()
				update(func(state *taskList) {
					state.tasks = append(state.tasks[:ix], state.tasks[ix+1:]...)
				})
			}))
}
```

`StopPropagation` is essential on the delete button: without it, the click
continues to the row and toggles the task that was just removed.

## 5. Keyboard selection and focus

The list container tracks a second focus handle. `Tab` moves focus from the input
to the list; arrow keys move the selection; Space toggles; Delete removes.

```go
func (s *taskList) renderList(w *core.Window, update func(func(*taskList))) core.Element {
	rows := elements.NewDiv().Flex().FlexCol().Gap_2().P_4().FlexGrow(1)
	for i, t := range s.tasks {
		rows = rows.Child(s.renderRow(i, t, update))
	}

	return elements.NewDiv().
		ID(elements.ButtonID("task-list")).
		Flex().FlexCol().FlexGrow(1).OverflowHidden().
		TrackFocus(s.listFocus).
		OnKeyDown(func(ev platform.KeyDownEvent, w *core.Window) {
			ks := ev.Keystroke
			if ks.Modifiers.Control || ks.Modifiers.Alt {
				return
			}
			update(func(state *taskList) {
				switch ks.Key {
				case "up":
					if state.selected > 0 {
						state.selected--
					}
				case "down":
					if state.selected < len(state.tasks)-1 {
						state.selected++
					}
				case "space":
					if state.selected >= 0 && state.selected < len(state.tasks) {
						state.tasks[state.selected].done = !state.tasks[state.selected].done
					}
				case "delete", "backspace":
					if state.selected >= 0 && state.selected < len(state.tasks) {
						state.tasks = append(state.tasks[:state.selected], state.tasks[state.selected+1:]...)
						if state.selected >= len(state.tasks) {
							state.selected = len(state.tasks) - 1
						}
					}
				case "tab":
					if ks.Modifiers.Shift {
						w.Focus(state.inputFocus)
					}
				}
			})
		}).
		Child(rows)
}
```

Focus is explicit. `w.Focus(handle)` moves keyboard focus; `w.Focused()` reads the
current handle; `w.ContainsFocused(handle)` tests whether the handle or one of
its descendants has focus. There is no implicit input focus.

For a visible focus ring, add a focus style:

```go
.FocusStyle(func(r *style.StyleRefinement) {
	r.Border_2().BorderColor(accent)
})
```

## 6. Modal prompts

`Window.Prompt` shows a modal dialog and returns a response channel. The
response can arrive many frames later, so wait for it off the UI path:

```go
func (s *taskList) promptClearDone(w *core.Window, update func(func(*taskList)), dispatch func(func())) {
	if s.remaining() == len(s.tasks) {
		return
	}
	resp := w.Prompt(
		core.PromptLevelWarning,
		"Clear finished tasks?",
		fmt.Sprintf("%d finished tasks will be removed.", len(s.tasks)-s.remaining()),
		"",
		[]core.PromptAction{{Label: "Clear"}, {Label: "Cancel"}},
	)
	if resp == nil {
		return // an identical prompt is already open
	}
	go func() {
		<-resp.Changed()
		if idx, ok := resp.Index(); ok && idx == 0 {
			// This goroutine must not touch UI state; hand the update back.
			dispatch(func() {
				update(func(state *taskList) { state.clearFinished() })
			})
		}
	}()
}

func (s *taskList) remaining() int {
	n := 0
	for _, t := range s.tasks {
		if !t.done {
			n++
		}
	}
	return n
}

func (s *taskList) clearFinished() {
	kept := s.tasks[:0]
	for _, t := range s.tasks {
		if !t.done {
			kept = append(kept, t)
		}
	}
	s.tasks = kept
}
```

`dispatch` is the platform's `DispatchOnMainThread`, captured once at startup:

```go
plat, _ := auto.New()
// ...
func(w *core.Window, cx *app.Context[taskList]) taskList {
	return taskList{dispatch: plat.DispatchOnMainThread}
}
```

With the native backends it queues work onto the UI loop; the headless backend
runs it inline. There is also `Window.PromptForInput` for a one-line text prompt.
Both APIs are documented in [Applications and windows](windows.md#prompts).

## 7. Vetoing a close

Register a close callback when the window is created. Returning `false` keeps
the window open; then ask the user what to do. The callback can fire during
window creation, before the handle exists, so route it through a function
variable assigned after the window is open:

```go
var shouldClose func() bool

handle, err := core.OpenViewWith(
	appl,
	platform.WindowOptions{Title: "Tasks", WindowBounds: &bounds},
	newTaskList,
	(*taskList).render,
	func(callbacks *platform.WindowCallbacks) {
		callbacks.OnShouldClose = func() bool {
			if shouldClose == nil {
				return true
			}
			return shouldClose()
		}
	},
)
if err != nil {
	log.Fatal(err)
}

shouldClose = func() bool {
	state := handle.View.Read(appl.App)
	if state.remaining() == 0 {
		return true
	}
	resp := handle.Window.Prompt(
		core.PromptLevelWarning,
		"Quit?",
		"There are unfinished tasks.",
		"",
		[]core.PromptAction{{Label: "Quit"}, {Label: "Cancel"}},
	)
	if resp == nil {
		return false
	}
	go func() {
		<-resp.Changed()
		if idx, ok := resp.Index(); ok && idx == 0 {
			plat.DispatchOnMainThread(plat.Quit)
		}
	}()
	return false
}
```

## 8. Theme and polish

Centralize colors and text styles so the UI stays consistent:

```go
var (
	windowBg = gc.RGB(0x1e1e2e).Hsla()
	surface  = gc.RGB(0x313244).Hsla()
	accent   = gc.RGB(0x89b4fa).Hsla()
	hover    = gc.RGB(0x45475a).Hsla()
	text     = gc.RGB(0xcdd6f4).Hsla()
	dim      = gc.RGB(0x6c7086).Hsla()
	red      = gc.RGB(0xf38ba8).Hsla()
)

var uiFont = font.Font{Family: "Monospace"}
```

Apply the font once at the root so it is inherited by every descendant:

```go
elements.NewDiv().
	Flex().FlexCol().FlexGrow(1).
	BgColor(windowBg).
	TextColor(text).
	Font(uiFont).
	Child(header).
	Child(input).
	Child(list)
```

Add accessibility annotations while the structure is fresh:

```go
elements.NewDiv().
	A11y(core.AccessibilityButton, "Delete task").
	Child(elements.NewText("x"))
```

Accessibility roles and ARIA-style states are covered in
[Elements](elements.md#accessibility).

## 9. Test without a display

Switch the platform to headless and drive the same UI through synthetic input.
Focus the input first, then send keys:

```go
func TestAddTask(t *testing.T) {
	hp := headless.New(geometry.SizePixels(420, 520))
	appl := core.NewApplication(hp)

	handle, err := core.OpenView(
		appl,
		platform.WindowOptions{Title: "Tasks"},
		newTaskList,
		(*taskList).render,
	)
	if err != nil {
		t.Fatal(err)
	}

	state := handle.View.Read(appl.App)
	handle.Window.Focus(state.inputFocus)

	hw := hp.LastWindow()
	for _, r := range "abc" {
		hw.DispatchInput(platform.KeyDownEvent{
			Keystroke: keymap.Keystroke{Key: string(r), KeyChar: string(r)},
		})
	}
	hw.DispatchInput(platform.KeyDownEvent{
		Keystroke: keymap.Keystroke{Key: "enter", KeyChar: "\n"},
	})

	if got := len(handle.View.Read(appl.App).tasks); got != 3 {
		t.Fatalf("tasks = %d, want 3", got)
	}
	if hw.Image() == nil {
		t.Fatal("no frame was rendered")
	}
}
```

[Testing](testing.md) covers pixel assertions, PNG snapshots and input at
specific coordinates.

## Where to go next

- [Elements](elements.md): every element and its builder methods.
- [Layout](layout.md): sizing, flexbox, grid and scrolling.
- [Styling](styling.md): colors, borders, shadows and state styles.
- [Events and input](events.md): the complete event surface.
- [State and reactivity](reactivity.md): entities, observers and background
  work.
