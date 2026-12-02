# State and reactivity

go-gpui uses a small, explicit runtime. State lives in ordinary Go structs owned
by the application. Views read that state during render, event handlers change
it, and a notification tells the window to draw again. There is no virtual
DOM, no signal graph to set up and no hidden dependency tracking.

The `app` package supplies the pieces: entities (state owned by the
application), contexts (typed access to one entity), notifications, typed
events, globals and executors.

This page covers the state model, how to change state from handlers, observers,
events, background work and the threading rules.

## The state model

A *view* is any type you pass to `gpui.OpenView`. It holds the data the window
needs, plus whatever helper values are convenient.

```go
type Counter struct {
	count int
}

func (c *Counter) render(w *core.Window, cx *app.Context[Counter]) core.Element {
	return elements.NewDiv().
		Flex().FlexCol().Gap_2().P_4().
		Child(elements.NewText(fmt.Sprintf("Count: %d", c.count))).
		Child(elements.NewDiv().
			Px_3().Py_2().Rounded_Md().BgColor(accent).
			OnClick(func(_ core.ClickEvent, w *core.Window) {
				// mutation happens through the updater captured below
			}).
			Child(elements.NewText("Add")))
}
```

The render method receives `*Counter` directly and may read it. It must not
mutate it: the tree is built during the layout pass, and changing state there
would leave the frame inconsistent. Mutations belong in handlers.

The application owns the entity that stores the view. `OpenView` creates it:

```go
handle, err := gpui.OpenView(
	application,
	platform.WindowOptions{Title: "Counter"},
	func(w *core.Window, cx *app.Context[Counter]) Counter {
		return Counter{}
	},
	(*Counter).render,
)
```

From then on, `handle.View` is a typed handle to the state and `handle.Window`
is the window.

## Changing state: the updater

An event handler runs after render, so it cannot hold a `*Counter` (the pointer
is only valid during the update that produced it). Capture an updater during
render:

```go
func (c *Counter) render(w *core.Window, cx *app.Context[Counter]) core.Element {
	update := cx.Updater()

	return elements.NewDiv().
		P_4().
		Child(elements.NewText(fmt.Sprintf("Count: %d", c.count))).
		Child(elements.NewDiv().
			ID(elements.ButtonID("increment")).
			Px_3().Py_2().Rounded_Md().BgColor(accent).
			CursorPointer().
			OnClick(func(_ core.ClickEvent, w *core.Window) {
				update(func(c *Counter) {
					c.count++
				})
			}).
			Child(elements.NewText("Add one")))
}
```

`update` does three things in one step: it leases the entity, runs your
function on the state, and calls `cx.Notify()` so observers and the window are
scheduled. Use it from click, key, drag and prompt handlers.

The rule "do not call the updater during render" matters. The entity is
already leased while render runs, and a nested update panics with
`cannot update entity while it is already being updated`.

If you have a live `*app.Context[T]` and a value, `cx.Entity().Update` and
`cx.Notify` are the lower-level equivalents. Most code should prefer the
updater because it cannot forget the notification.

### Loading state without subscribing

`Entity.Read(app)` returns a pointer for a synchronous read. Treat it as
read-only and do not keep it across frames:

```go
state := handle.View.Read(application.App)
```

`Entity.Write` replaces the value without notifying. Use it only when some
other mechanism already schedules a redraw.

## Notifications and observers

`Notify` does not redraw a window by itself. It schedules the entity's
observers and marks windows that read the entity as dirty. A window that
rendered `handle.View` during its last frame is refreshed automatically.

For state shared between views, register an observer:

```go
func NewSidebar(cx *app.Context[Sidebar], doc app.Entity[Document]) Sidebar {
	s := Sidebar{}
	app.Observe(cx, doc, func(s *Sidebar, doc app.Entity[Document], cx *app.Context[Sidebar]) {
		s.title = doc.Read(cx).Title()
		cx.Notify()
	})
	return s
}
```

`Observe` receives the observer's state, a handle to the observed entity, and
the observer's context. It fires whenever the observed entity notifies. The
subscription auto-cancels when either entity is released.

| Function | Fires when |
| --- | --- |
| `app.Observe(cx, entity, f)` | `entity` notifies. |
| `app.ObserveSelf(cx, f)` | The current entity notifies. |
| `app.ObserveGlobal(app, f)` | A global value changes. |
| `app.ObserveNew(app, f)` | An entity of type `T` is created. |
| `app.OnRelease(cx, entity, f)` | The last strong handle is dropped. |

Registration is deferred: the subscription becomes active at the end of the
current update. A notification that happens before activation is not
delivered, which matches the "state is ready after construction" model.

### Subscription lifetime

Subscriptions are explicit because Go has no destructors:

```go
sub := app.Observe(cx, doc, onDocChanged)
defer sub.Cancel()
```

Discarding the returned `Subscription` does **not** cancel it. Keep it on the
struct that owns the observer and cancel it in a shutdown path, or rely on the
auto-cancel that happens when an observed entity is released.

`Subscription.Join` merges several handles into one. `Detach` marks a handle
as intentionally kept; cancellation still has to be called on a retained copy.

## Typed events

Notifications say "something changed on this entity". Events carry a value:

```go
type DocumentSaved struct {
	Path string
}

// Publisher
cx.Emit(DocumentSaved{Path: path})

// Listener
app.Subscribe(cx, docEntity, func(ev *DocumentSaved, doc app.Entity[Document], cx *app.Context[Listener]) {
	toast("Saved " + ev.Path)
	cx.Notify()
})
```

Subscription matches the event's **exact dynamic type**. `DocumentSaved` and
`*DocumentSaved` are different events. Emit values consistently; a pointer
event will not reach a value subscriber.

`Subscribe` listens to events from a specific entity. `SubscribeSelf` listens
to the current entity. The current implementation of `SubscribeSelf` has a
reference-counting caveat, so prefer `Subscribe` with an explicit entity
handle when both are possible.

Events are queued and delivered when effects flush, after the outermost
update finishes. A handler can therefore emit an event without worrying that
half of the current mutation is visible to listeners.

## Ordering and deferred work

All state changes in one update are coalesced, and effects run in FIFO order
after the outermost update. Two consequences:

- Calling `Notify` five times in one handler produces one observer pass.
- Work scheduled with `Defer` runs after the current update, so it sees the
  final state, not an intermediate one.

```go
func (v *View) Render(w *core.Window, cx *app.Context[View]) core.Element {
	cx.Defer(func(a *app.App) {
		// runs after this frame's update finishes
	})
	return v.build()
}
```

`Defer` is the right tool for work that must happen after layout, such as
focusing an element that was just created or measuring text. Do not use it to
work around an update-in-progress panic; restructure the code instead.

## Globals

A global is a single app-wide value, useful for services that are not tied to
one view: a theme, a settings store, a cache. Globals are typed by their Go
type, so two values of the same type cannot both be global.

```go
app.SetGlobal(application.App, Theme{accent: blue})

theme := app.Global[Theme](application.App)
app.UpdateGlobal(application.App, func(t *Theme) {
	t.accent = green
})

sub := app.ObserveGlobal(application.App, func(t *Theme, a *app.App) {
	// repaint or update local copies
})
```

`TryGlobal` returns `(value, bool)` when the global may be absent.
`UpdateGlobal` notifies global observers; plain assignment through
`SetGlobal` also notifies.

## Windows and refresh

There are two refresh paths:

- **Entity-driven.** Changing an entity through its updater or calling
  `cx.Notify()` marks the windows that read it as dirty. This is the normal
  path for views.
- **Window-driven.** `w.Refresh()` marks the window dirty directly. Use it
  after changing plain state that is not stored in an entity, or after
  changing something the window itself owns, such as focus.

`w.Refresh()` is cheap; repeated calls in one handler are coalesced. Prefer it
when the state is local to a single render function, and the entity path when
state is shared.

`w.IsDirty()` reports whether a redraw is pending.

## Foreground work

`app.Spawn` queues a function for the app thread. The queue is drained by the
application's pump between frames:

```go
cx.Spawn(func(cx *app.Context[View]) {
	cx.Notify()
})
```

`app.SpawnForeground` is the cancellable form:

```go
task := application.App.SpawnForeground(func(a *app.App) {
	// app-thread work
})
task.Cancel() // prevents the closure if it has not started
```

Both must be called on the app thread. They are not a worker-to-UI handoff.

## Background work

CPU work belongs on the background executor:

```go
task := application.App.Background().Spawn(func() {
	result := indexFiles(paths)
	// do not touch app state here
	_ = result
})
```

The executor runs handlers on a four-goroutine pool. Its callbacks run
concurrently with the app thread, so they must not read or write entities,
contexts, globals or element trees. Publish results back through the platform
dispatcher:

```go
app.SetMainThreadDispatcher(application.Platform.DispatchOnMainThread)

background.Spawn(func() {
	result := indexFiles(paths)
	app.DispatchOnMainThread(func() {
		// now on the app thread
		handle.View.Update(application.App, func(v *View, cx *app.Context[View]) any {
			v.results = result
			cx.Notify()
			return nil
		})
	})
})
```

`BackgroundExecutor.Timer` schedules a callback after a duration. The returned
`BackgroundTask` has `Cancel`, `Done` and `Detach`. Cancellation is cooperative;
a task must observe its context to stop early.

The headless platform dispatches inline on the calling goroutine. Do not use it
to test cross-goroutine handoff; the callback would run on the worker and the
test would not exercise the real ordering.

## Choosing where state lives

| Scope | Where to keep it |
| --- | --- |
| One window's screen state | A field on the typed view. |
| Shared document or model | A separate entity, observed by views. |
| Application settings or theme | A global. |
| Large immutable data | A field or global; wrap in an entity only when it changes. |
| Ephemeral hover/focus | The element state or a view field, depending on lifetime. |

Element state is the cheapest place for hover, pressed and scroll offsets.
View state is for anything that survives a frame and affects logic. Entities
are for sharing across windows. Globals are for app-wide singletons.

Avoid package-level mutable state. Two windows can render the same view type,
and a package variable would couple them in ways the type system cannot see.

## Lifecycle

An entity is created with `app.NewEntity` or by `OpenView`/`OpenWindow`. It is
released when its last strong handle is dropped. Views created by the window
are released when the window closes.

If you create entities yourself, release the handle when the owner is done:

```go
doc := app.NewEntity(application.App, func(cx *app.Context[Document]) Document {
	return Document{Title: "Untitled"}
})
// ... later
doc.Release()
```

Handles are values: copying one does not increment the reference count. Use
`Clone` before storing a handle in two owners, and release each owned reference
exactly once. `OnRelease` is the place to clean up resources tied to an
entity.

## Common mistakes

- **Updating during render.** Capture the updater and call it from a handler.
- **Forgetting to notify.** A direct field write in a handler does not
  schedule a frame; call the updater or `w.Refresh()`.
- **Keeping a `*T` across frames.** Read it inside the update that needs it.
- **Touching state from a goroutine.** Marshal back through the platform
  dispatcher first.
- **Mixing pointer and value events.** Subscribers match the exact type.
- **Discarding a subscription and expecting cancellation.** Call `Cancel`.

## Next steps

- [Events and input](events.md): the handlers that change state.
- [Applications and windows](windows.md): how views are opened and closed.
- [Actions and keymaps](keymaps.md): commands that update shared state.
