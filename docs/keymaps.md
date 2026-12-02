# Actions and keymaps

Actions are named commands. A key binding maps a keystroke sequence to an
action, and listeners react to the action instead of to raw key events. This
keeps shortcuts configurable, lets several widgets answer the same command, and
makes menu items, toolbar buttons and keyboard shortcuts share one code path.

The `action` package defines commands and the `keymap` package matches
keystrokes to them. This page covers defining actions, binding keys, listening,
context predicates, multi-key sequences and menus.

## Define an action

A command without data is a zero-sized type that embeds `action.Unit` and
implements `Name`:

```go
type Save struct{ action.Unit[Save] }

func (Save) Name() string { return "app.Save" }
```

`Unit[T]` supplies `BoxedClone` and `PartialEq`, both of which compare actions
by name. The name should be namespaced (`app.Save`, `editor.MoveUp`) so
different packages cannot collide.

An action with data is a struct that implements `action.Action` directly:

```go
type OpenFile struct {
	Path string
}

func (OpenFile) Name() string            { return "app.OpenFile" }
func (a OpenFile) BoxedClone() action.Action { return a }
func (a OpenFile) PartialEq(other action.Action) bool {
	o, ok := other.(OpenFile)
	return ok && o.Path == a.Path
}
```

Actions are dispatched by value or pointer consistently. `PartialEq` decides
whether two values are the same command; use it for actions that represent a
parameterised operation.

### Register the Go type

`gpui.OnAction` keys listeners by Go type. `Window.DispatchAction` looks up a
listener by the action's *name*. Connect the two once at startup:

```go
gpui.RegisterActionName(Save{}, "app.Save")
gpui.RegisterActionName(OpenFile{}, "app.OpenFile")
```

`RegisterActionName` accepts a value or a pointer as the exemplar. Without it,
the type falls back to its Go type string (`main.Save`), and a keymap binding
that names `"app.Save"` would not find the listener. If you use actions and
bindings together, register every type.

### The action registry

The `action.Registry` builds actions from JSON, which is useful when keymaps
or commands come from configuration:

```go
reg := action.NewRegistry()
reg.Register(func() action.Action { return Save{} })

act, err := reg.BuildAction("app.Save", nil)
```

`reg.AllNames()` and `reg.SortedNames()` list registered names.
`reg.LookupType(action)` maps an instance back to its registered name.

## Bind keystrokes

```go
km := keymap.New(keymap.OSLinux)

binding, err := keymap.NewBinding("ctrl-s", Save{}, "", keymap.OSLinux)
if err != nil {
	// invalid keystroke sequence
}
km.AddBindings(binding)
w.SetKeymap(km)
```

`NewBinding` has four arguments:

| Argument | Meaning |
| --- | --- |
| `keystrokes` | A space-separated sequence such as `"ctrl-k ctrl-s"`. |
| `action` | The command to dispatch. |
| `context` | An optional predicate such as `"Editor && mode == insert"`. |
| `os` | `keymap.OSMac`, `keymap.OSLinux` or `keymap.OSWindows`. |

Modifiers are `ctrl`, `alt`, `shift`, `fn`, `cmd`, `super` and `win`.
`secondary` resolves to `cmd` on macOS and `ctrl` elsewhere, which is the
portable choice for a "primary" shortcut.

Key names are lowercase. Single characters are written directly (`a`, `1`,
`-`, `=`); named keys include `space`, `enter`, `tab`, `escape`, `backspace`,
`delete`, `left`, `right`, `up`, `down`, `home`, `end`, `pageup` and
`pagedown`.

```go
// Sequence: ctrl-k, then ctrl-s.
km.AddBindings(mustBinding("ctrl-k ctrl-s", Save{}))
km.AddBindings(mustBinding("ctrl-z", Undo{}))
km.AddBindings(mustBinding("secondary-shift-p", CommandPalette{}))
```

A binding sequence is matched incrementally. If the first keystroke of a
two-key sequence matches, the window holds the input and waits for the next
one. `w.PendingKeystrokes()` and `w.HasPendingKeystrokes()` expose the pending
state, and `w.PossibleBindingsForInput()` returns the candidates for
displaying a shortcut hint.

Bindings are checked in order, and a later binding can shadow an earlier one.
Context-specific bindings outrank unrestricted ones when both match.

### Install the keymap

Each window has its own keymap:

```go
w.SetKeymap(km)
```

The keymap is consulted at input time, so it can be replaced between frames.
`w.KeymapOf()` returns the active keymap. A nil keymap disables binding
dispatch; `OnKeyDown` still sees raw key events.

`w.BindingsForActionName("app.Save")` returns the bindings that target an
action name, and `w.HighestPrecedenceBindingForAction(name)` returns the one
that would win. These are useful for rendering shortcut hints in menus and
tooltips.

## Listen for an action

Register listeners during paint. `OnAction` is typed, so the callback only runs
for values of that action type:

```go
func (v *Editor) Render(w *core.Window, cx *app.Context[Editor]) core.Element {
	update := cx.Updater()

	core.OnAction(w, func(_ Save, phase core.DispatchPhase, w *core.Window) {
		if phase != core.BubblePhase {
			return
		}
		update(func(v *Editor) { v.save() })
	})

	return v.build(w, cx)
}
```

`OnAction` must be called during paint so the listener exists for the frame in
which input is dispatched. Registering it in `main` does not work: there is no
paint scope, and the listener is not part of the dispatch tree.

The phase argument is `CapturePhase` or `BubblePhase`. Most commands act on the
bubble phase, after focused children had a chance to handle them. A capture
listener can intercept a command before it reaches the focused element:

```go
core.OnAction(w, func(_ Save, phase core.DispatchPhase, w *core.Window) {
	if phase == core.CapturePhase && modalOpen {
		// Keep the editor from saving behind the modal.
		w.StopPropagation()
	}
})
```

Dispatch walks from the outermost element to the target on capture, then back
out on bubble. `StopPropagation` ends the walk.

### Dispatch an action directly

Menus, toolbars and tests can invoke a command without a keystroke:

```go
w.DispatchAction(Save{})
```

This uses the same listener path as a binding. `w.IsActionAvailable("app.Save")`
reports whether any listener is registered for the name, and
`w.AvailableActions()` lists the registered names.

## Contexts

A binding can require a context, which is how one key means different things
in different widgets:

```go
km.AddBindings(mustBinding("ctrl-n", NewDocument{}))
km.AddBindings(mustBinding("ctrl-n", NewLine{}, "Editor"))
```

Push a context while painting the subtree it describes:

```go
elements.NewDiv().
	Child(editorPane).
	OnPrepaint(func(w *core.Window) {
		w.WithKeyContext("Editor mode=insert", func() {
			w.PaintElement(editorPane)
		})
	})
```

Usually the element that owns the context paints its children inside the
callback. `WithKeyContext` can also be called from a custom element's
`Prepaint`:

```go
func (e *EditorElement) Prepaint(w *core.Window, bounds geometry.Bounds[geometry.Pixels]) {
	w.WithKeyContext("Editor mode=insert", func() {
		e.child.Prepaint(w, bounds)
	})
}
```

Context syntax supports:

| Form | Meaning |
| --- | --- |
| `Editor` | The identifier is present. |
| `mode == insert` | A key/value entry has that value. |
| `mode != insert` | The value differs or the key is absent. |
| `A && B` | Both predicates hold. |
| `A \|\| B` | Either predicate holds. |
| `!A` | The predicate does not hold. |
| `A > B` | `A` is deeper in the context stack than `B`. |

Contexts are pushed during prepaint and become the stack for the next input
dispatch. An empty or unparsable context is ignored rather than failing the
frame.

`keymap.KeyContext` and `keymap.ParsePredicate` are available when you need to
evaluate a predicate yourself, for example in a shortcut editor.

## Unbinding

`action.NoAction` and `action.Unbind` remove shortcuts. A `NoAction` binding
suppresses the keystrokes it matches at the highest precedence:

```go
km.AddBindings(keymap.Binding{
	Keystroke: mustKeystrokes("ctrl-w"),
	Action:    action.NoAction{},
})
```

`action.Unbind{Target: "app.Save"}` removes bindings whose action name matches,
regardless of context. Use it to let a user configuration disable a default
shortcut.

## Menus

Menus display commands and their shortcuts. The window owns the menu bar, so a
menu item can dispatch the same action as a key binding:

```go
save := core.MenuAction("Save", Save{}).MenuKeystroke("ctrl+s")
quit := core.MenuHandler("Quit", func(w *core.Window) { w.App().Quit() })

w.SetAppMenu([]core.Menu{
	core.NewMenu("File", save, core.MenuSeparator(), quit),
	core.NewMenu("Edit",
		core.MenuAction("Undo", Undo{}),
		core.MenuAction("Redo", Redo{}).MenuDisabled(),
	),
})
```

`MenuAction(label, action)` dispatches a typed action. `MenuHandler(label, fn)`
runs a function directly when the action is nil. `MenuItem.MenuKeystroke`
sets the right-aligned hint, and `MenuDisabled` greys an entry out.

On platforms with a native menu bar, `Window.SetAppMenu` installs it; elsewhere
`elements.NewMenuBar()` renders the `Window.AppMenu()` list inside the window.
The same `Menu` values drive both.

## A complete setup

```go
package main

import (
	"log"

	"github.com/FlameInTheDark/go-gpui/app"
	"github.com/FlameInTheDark/go-gpui/action"
	"github.com/FlameInTheDark/go-gpui/elements"
	"github.com/FlameInTheDark/go-gpui/gpui"
	"github.com/FlameInTheDark/go-gpui/keymap"
	"github.com/FlameInTheDark/go-gpui/platform"
	"github.com/FlameInTheDark/go-gpui/platform/auto"
)

type Save struct{ action.Unit[Save] }

func (Save) Name() string { return "app.Save" }

type View struct {
	saved bool
}

func (v *View) Render(w *gpui.Window, cx *app.Context[View]) gpui.Element {
	update := cx.Updater()

	gpui.OnAction(w, func(_ Save, phase gpui.DispatchPhase, w *gpui.Window) {
		if phase != gpui.BubblePhase {
			return
		}
		update(func(v *View) { v.saved = true })
	})

	label := "Not saved"
	if v.saved {
		label = "Saved"
	}
	return elements.NewDiv().
		Size_Full().Flex().ItemsCenter().JustifyCenter().
		Child(elements.NewText(label))
}

func main() {
	backend, err := auto.New()
	if err != nil {
		log.Fatal(err)
	}
	appl := gpui.NewApplication(backend)

	gpui.RegisterActionName(Save{}, "app.Save")

	handle, err := gpui.OpenView(
		appl,
		platform.WindowOptions{Title: "Keymap"},
		func(w *gpui.Window, cx *app.Context[View]) View { return View{} },
		(*View).Render,
	)
	if err != nil {
		log.Fatal(err)
	}

	km := keymap.New(keymap.OSLinux)
	binding, err := keymap.NewBinding("ctrl-s", Save{}, "", keymap.OSLinux)
	if err != nil {
		log.Fatal(err)
	}
	km.AddBindings(binding)
	handle.Window.SetKeymap(km)

	appl.Run()
}
```

`auto.New` selects the native backend for the current operating system. See
[Applications and windows](windows.md).

## Shortcut hints

A menu or tooltip can show the binding that would trigger an action:

```go
for _, b := range w.BindingsForActionName("app.Save") {
	if len(b.Keystroke) == 0 {
		continue
	}
	hint := b.Keystroke[0].Display(keymap.OSLinux)
	for _, k := range b.Keystroke[1:] {
		hint += " " + k.Display(keymap.OSLinux)
	}
	_ = hint
}
```

`Keystroke.Display(os)` renders platform-appropriate symbols and modifier
names. `Binding.ActionInput` holds the raw JSON input for actions loaded from
configuration.

## Testing bindings

Install the keymap on a headless window, then dispatch key events:

```go
hw := headlessPlatform.LastWindow()
ks, _ := keymap.ParseKeystroke("ctrl-s", keymap.OSLinux)
hw.DispatchInput(platform.KeyDownEvent{Keystroke: ks})
hw.DispatchInput(platform.KeyUpEvent{Keystroke: ks})
```

The listener runs during dispatch, exactly as it would in a real window. See
[Testing](testing.md).

## Next steps

- [Events and input](events.md): focus and raw key handlers.
- [State and reactivity](reactivity.md): what action listeners typically change.
- [Windows](windows.md): menus and application setup.
