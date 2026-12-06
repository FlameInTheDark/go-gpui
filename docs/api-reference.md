# API map

This page is a guided index of the exported API, grouped by package. It links
each group to the guide that explains it. For the complete signature-level
reference, including every method and constant, use
[pkg.go.dev](https://pkg.go.dev/github.com/FlameInTheDark/go-gpui).

Import path convention used below:

```go
import (
	gpui "github.com/FlameInTheDark/go-gpui"      // convenience root
	core "github.com/FlameInTheDark/go-gpui/gpui" // application and window
)
```

## Packages

| Package | Stable | Purpose |
| --- | --- | --- |
| root | Yes | One-window convenience layer. |
| `gpui` | Yes | Applications, windows, elements, input, focus, prompts, menus. |
| `app` | Yes | Entities, contexts, observers, events, globals, executors. |
| `elements` | Yes | Concrete elements and element helpers. |
| `style` | Yes | Resolved style model and refinements. |
| `layout` | Yes | Layout tree, style and measurement primitives. |
| `geometry` | Yes | Lengths, points, sizes, bounds and transforms. |
| `color` | Yes | RGBA/HSLA colors, backgrounds and palettes. |
| `font`, `text` | Yes | Font descriptors, shaping, wrapping and metrics. |
| `render` | Yes | Scene primitives, paths, atlases and rasterization. |
| `platform` | Yes | Backend interfaces, input events and window options. |
| `platform/auto` | Yes | Native backend selection. |
| `platform/headless` | Yes | Off-screen backend for tests. |
| `action`, `keymap` | Yes | Commands, bindings and context predicates. |
| `motion`, `spring` | Yes | Time sampling, springs and animated values. |
| `gestures` | Yes | Touch gesture recognition. |
| `text/sfnt` | Yes | Low-level font parsing used by `text`. |
| `platform/windows`, `platform/x11`, `platform/wayland` | Yes | Concrete native backends. |
| `cmd/*`, `examples/*` | No | Tools and sample programs. |
| `platform/internal/*` | No | Implementation detail. |

## Root package

The root package is a small facade. It aliases the core types so values
interchange without conversion.

| Exported | Kind | Guide |
| --- | --- | --- |
| `Run(opts, render) error` | function | [Getting started](getting-started.md) |
| `Div`, `Row`, `Column`, `Text` | constructors | [Elements](elements.md) |
| `Px`, `RGB` | helpers | [Layout](layout.md#units), [Styling](styling.md#colors) |
| `Element`, `Window`, `ClickEvent`, `WindowOptions` | aliases | [Windows](windows.md) |

`Run` selects the native backend, opens one window and runs the event loop. It
is the shortest path to a window; everything else lives in the subpackages.

## `gpui` (core)

### Application and windows

| Exported | Kind | Guide |
| --- | --- | --- |
| `NewApplication(platform.Platform) *Application` | constructor | [Windows](windows.md#the-application) |
| `Application.Run()` | method | [Windows](windows.md#the-application) |
| `Application.WindowCount() int32` | method | [Windows](windows.md#multiple-windows) |
| `OpenView[T]`, `OpenViewWith[T]` | functions | [Windows](windows.md#openview) |
| `OpenWindow[T]`, `OpenWindowWith[T]` | functions | [Windows](windows.md#openwindow) |
| `WindowHandle[T]` (`View`, `Window`, `Update`) | type | [Windows](windows.md#the-handle) |
| `Render` interface | interface | [Windows](windows.md#openwindow) |
| `Window` | type | [Windows](windows.md#window-controls) |

### `Window`

`Window` is large. Its methods fall into these groups:

| Group | Representative methods | Guide |
| --- | --- | --- |
| Lifecycle | `Draw`, `Refresh`, `ScheduleFrame`, `OnNextFrame`, `ScheduleAfter`, `Close`, `App`, `PlatformWindow` | [Windows](windows.md), [Animation](animation.md#frame-callbacks) |
| State | `IsDirty`, `DrawCount`, `NowMilliseconds`, `ScaleFactor`, `TextSystem` | [Performance](performance.md) |
| Focus | `Focus`, `Focused`, `Blur`, `FocusHandle`, `WithinFocused`, `WithTabGroup` | [Events](events.md#keyboard-focus) |
| Painting | `PaintQuad`, `PaintPath`, `PaintGlyph`, `PaintImage`, `PaintDropShadow`, `PaintLayer`, `Scene`, `RenderedScene` | [Rendering](rendering.md#paint-helpers) |
| Geometry | `ElementBounds`, `ContentMask`, `WithContentMask`, `WithElementOffset` | [Rendering](rendering.md#coordinates-and-scale) |
| Input registration | `OnMouseEvent`, `OnKeyEvent`, `OnAction`, `InsertHitbox`, `InsertTabStop` | [Events](events.md) |
| Actions | `SetKeymap`, `DispatchAction`, `BindingsForActionName`, `WithKeyContext` | [Keymaps](keymaps.md) |
| Prompts | `Prompt`, `PromptForInput`, `DismissPrompt`, `PromptAnswer` | [Windows](windows.md#prompts) |
| Menus | `SetAppMenu`, `AppMenu` | [Windows](windows.md#application-menus) |
| Text and rem | `SetRemSize`, `RemSize`, `WithRemSize`, `WithTextStyle` | [Text](text.md) |
| Assets | `SetAssetSource`, `AssetSource` | [Rendering](rendering.md#images) |
| Capture and debug | `RenderToImage`, `SetDebugOverlay`, `DebugSummaryLines`, `RecordedAccessibility` | [Testing](testing.md) |
| Accessibility | `WithAccessibility`, `SetAccessibilityValue`, `PerformA11yAction` | [Events](events.md#accessibility-actions) |

`Element` is the interface an element implements:

```go
type Element interface {
	ElementID() ElementId
	RequestLayout(w *Window)
	Prepaint(w *Window, bounds geometry.Bounds[geometry.Pixels])
	Paint(w *Window)
}
```

`ParentElement` extends it for containers. See
[Architecture](architecture.md) for the frame phases.

### Input and element types

| Type | Meaning | Guide |
| --- | --- | --- |
| `ElementId`, `GlobalElementId` | Stable identity across frames. | [Elements](elements.md#children-and-identity) |
| `Hitbox`, `HitboxID`, `HitboxBehavior` | Interactive region recorded in prepaint. | [Events](events.md#pointer-events) |
| `TabStop` | One entry in the Tab order. | [Events](events.md#keyboard-focus) |
| `FocusHandle`, `FocusID` | Comparable focus target. | [Events](events.md#keyboard-focus) |
| `ClickEvent`, `DragEvent`, `DragState` | Pointer event payloads. | [Events](events.md#pointer-events) |
| `DispatchPhase`, `DrawPhase` | Capture/bubble and frame phase. | [Events](events.md#the-event-flow) |
| `Menu`, `MenuItem` | Platform-neutral menu model. | [Windows](windows.md#application-menus) |
| `PromptLevel`, `PromptAction`, `PromptResponse`, `PromptInputResponse` | Modal dialog API. | [Windows](windows.md#prompts) |
| `AccessibilityNode`, `AccessibilityTree`, `AccessibilityRole`, `AccessibilityAction` | Recorded semantic tree. | [Events](events.md#accessibility-actions) |

### Actions and state helpers

| Exported | Kind | Guide |
| --- | --- | --- |
| `OnAction[A]`, `OnActionCapture[A]`, `OnActionScoped[A]`, `OnActionWhen[A]` | functions | [Keymaps](keymaps.md#listen-for-an-action) |
| `RegisterActionName(exemplar, name)` | function | [Keymaps](keymaps.md#define-an-action) |
| `WithElementState[S]`, `UseElementState[S]`, `UpdateElementStateAt[S]` | functions | [Elements](elements.md#custom-elements) |
| `ImageToRGBA`, `LayoutStyleOf` | helpers | [Rendering](rendering.md), [Layout](layout.md) |

## `app`

The reactive core. Everything here is confined to the UI thread except the
explicitly concurrent helpers.

| Exported | Kind | Guide |
| --- | --- | --- |
| `App`, `New()`, `NewTestApp()` | type and constructors | [Reactivity](reactivity.md#the-state-model) |
| `Context[T]` (`Updater`, `Notify`, `Emit`) | type | [Reactivity](reactivity.md#changing-state-the-updater) |
| `Entity[T]`, `AnyEntity`, `WeakEntity[T]` | handles | [Reactivity](reactivity.md#the-state-model) |
| `EntityID`, `EntityIDOf`, `EntityIDFromU64` | identity | [Reactivity](reactivity.md#the-state-model) |
| `EntityMap` | map storage | [Reactivity](reactivity.md) |
| `NewEntity`, `ReserveEntity`, `DowncastEntity` | functions | [Reactivity](reactivity.md#the-state-model) |
| `Subscription`, `NewSubscription` | lifetime handle | [Reactivity](reactivity.md#subscription-lifetime) |
| `Observe`, `ObserveSelf`, `ObserveGlobal`, `ObserveNew`, `OnRelease` | functions | [Reactivity](reactivity.md#notifications-and-observers) |
| `Subscribe[T,W,E]`, `SubscribeSelf[T,E]` | functions | [Reactivity](reactivity.md#typed-events) |
| `Global[T]`, `TryGlobal[T]`, `HasGlobal[T]`, `SetGlobal[T]`, `UpdateGlobal[T]`, `ObserveGlobal` | functions | [Reactivity](reactivity.md#globals) |
| `SetMainThreadDispatcher`, `DispatchOnMainThread`, `MainDispatcherInstalled` | functions | [Reactivity](reactivity.md#background-work) |
| `BackgroundExecutor`, `NewBackgroundExecutor`, `BackgroundTask` | worker execution | [Reactivity](reactivity.md#background-work) |
| `ForegroundTask`, `Priority` | UI queue | [Reactivity](reactivity.md#foreground-work) |
| `ManagedWindow`, `WindowID` | window integration | [Windows](windows.md) |

## `elements`

Constructors return concrete element types. Every element has `StyleRef()` for
properties without a generated forwarder.

| Constructor | Element | Guide |
| --- | --- | --- |
| `NewDiv()` | `*Div` | [Elements](elements.md#div) |
| `NewText(value)` | `*Text` | [Text](text.md#the-text-elements) |
| `NewTextWithID(id, value)` | `*Text` | [Text](text.md#the-text-elements) |
| `NewStyledText(value)` | `*StyledText` | [Text](text.md#runs) |
| `NewInteractiveText(id, styled)` | `*InteractiveText` | [Text](text.md#measuring-and-hit-testing) |
| `NewInteractiveTextFromText(id, text)` | `*InteractiveText` | [Text](text.md#measuring-and-hit-testing) |
| `NewImage(img)` | `*Image` | [Rendering](rendering.md#images) |
| `NewImg()`, `NewImgFromPath`, `NewImgFromPNG`, `NewImgFromURI` | `*Img` | [Rendering](rendering.md#images) |
| `NewSurface()` | `*Surface` | [Rendering](rendering.md#images) |
| `NewSvg(path)`, `NewSvgFromData(data)` | `*Svg` | [Rendering](rendering.md#svg) |
| `NewCanvas(prepaint, paint)` | `*Canvas` | [Rendering](rendering.md#canvas) |
| `NewWebView()` | `*WebView` | [Elements](elements.md#webview) |
| `NewList(count, renderItem)` | `*List` | [Elements](elements.md#lists) |
| `NewUniformList(count, renderItem)` | `*UniformList` | [Elements](elements.md#lists) |
| `NewListState()`, `NewListWithState` | list state | [Elements](elements.md#external-list-state) |
| `NewScrollHandle`, `NewUniformListScrollHandle` | scroll handles | [Elements](elements.md#list-controls) |
| `NewDeferred(child, priority)` | `*Deferred` | [Elements](elements.md#deferred) |
| `NewAnchored(...)` | `*Anchored` | [Elements](elements.md#anchored) |
| `NewTooltip(...)` | `*Tooltip` | [Elements](elements.md#tooltips) |
| `NewContainerQuery(...)` | `*ContainerQuery` | [Elements](elements.md#containerquery) |
| `NewMenuBar()` | `*MenuBar` | [Elements](elements.md#menubar) |
| `NewAnimation(ms)`, `NewMotionAnimation(m)` | `*Animation` | [Animation](animation.md#animated-elements) |
| `NewAnimationElement(id, child, anim, animator)` | `*AnimationElement` | [Animation](animation.md#animated-elements) |

Other exported helpers:

| Exported | Purpose |
| --- | --- |
| `ButtonID(name)` | A stable `ElementId` for a button. |
| `RegisterAnchor(w, id, element)` | Register an anchor target for positioning. |
| `EvaluateAlignmentWidth`, `EvaluateWrapWidth` | Layout measurement helpers for custom elements. |
| `ImgExtensions` | Recognized image extensions. |
| `InvalidateImageCache(w)` | Drop decoded-image caches. |
| `DragThreshold`, `DefaultTooltipShowDelay`, `ImgLoadingDelay` | Tuning constants. |
| `Ease*` functions, `Bounce`, `EaseHeartbeat` | Easing curves. |

`BoxShadow`, `Overflow` and `TextOverflow` are aliases of `style` types.

## `style`

| Group | Types | Guide |
| --- | --- | --- |
| Resolved model | `Style`, `DefaultStyle()`, `StyleRefinement`, `NewStyleRefinement()` | [Styling](styling.md#how-styles-compose) |
| Text | `TextStyle`, `TextStyleRefinement`, `DefaultTextStyle()`, `HighlightStyle` | [Styling](styling.md#text-appearance) |
| Decorations | `BoxShadow`, `NewBoxShadow`, `RingStyle`, `UnderlineStyle`, `StrikethroughStyle` | [Styling](styling.md#shadows) |
| Animation | `Transition`, `TransitionProperty` | [Animation](animation.md#style-transitions) |
| Enums | `Display`, `FlexDirection`, `FlexWrap`, `AlignItems`, `AlignContent`, `Position`, `Overflow`, `Visibility`, `WhiteSpace`, `TextAlign`, `TextOverflow`, `ObjectFit`, `CursorStyle`, `MouseCursor`, `BorderStyle` | [Layout](layout.md), [Styling](styling.md) |
| Grid | `GridTemplate`, `GridTemplateMinSize` | [Layout](layout.md#grid) |
| Filters | `Filter`, `FiltersAreIdentity` | [Styling](styling.md#filters) |

`StyleRefinement` is the builder-facing struct. Generated `Div` methods cover
the common properties; use `d.StyleRef().Set...` for anything without a
forwarder.

## `layout` and `geometry`

| Package | Exported | Guide |
| --- | --- | --- |
| `layout` | `Style`, `Tree`, `Node`, `Layout`, `Measurer`, `Measured` | [Layout](layout.md), [Architecture](architecture.md) |
| `layout` | `AvailableSpace`, `Dimension`, `SizeDimension`, `SizeResult`, `EdgeDimension` | [Layout](layout.md#sizing) |
| `layout` | `GridSection`, `GridTrack`, `GridTrackFn`, `GridPlacement`, `GridAutoFlow` | [Layout](layout.md#grid) |
| `geometry` | `Pixels`, `DevicePixels`, `ScaledPixels`, `Rems`, `Percentage`, `Radians` | [Layout](layout.md#units) |
| `geometry` | `Length`, `DefiniteLength`, `AbsoluteLength`, `PixelsLength`, `LengthFromPixels`, `LengthFromRems` | [Layout](layout.md#units) |
| `geometry` | `Point[T]`, `Size[T]`, `Bounds[T]`, `Edges[T]`, `Corners[T]` | [Layout](layout.md#the-layout-model) |
| `geometry` | `NewPoint`, `NewSize`, `NewBounds`, `BoundsPixels`, `PointPixels`, `CenteredAt`, `FromCorners` | [Layout](layout.md) |
| `geometry` | `AllCorners`, `AllEdges`, `ClampCornerRadii`, `IntersectBounds`, `JoinBounds` | [Styling](styling.md#corners) |
| `geometry` | `TransformationMatrix`, `Rotate`, `IdentityMatrix` | [Rendering](rendering.md#coordinates-and-scale) |

## `color`

| Exported | Meaning | Guide |
| --- | --- | --- |
| `Hsla`, `Rgba`, `HSLA`, `RGB`, `RGBA`, `ParseRgba` | Color values and parsing. | [Styling](styling.md#colors) |
| `Black`, `White`, `Red`, `Green`, `Blue`, `Yellow`, `OpaqueGrey`, `TransparentBlack`, `TransparentWhite` | Named colors. | [Styling](styling.md#colors) |
| `Background`, `SolidBackground`, `LinearGradient`, `NewLinearColorStop`, `Checkerboard`, `PatternSlash` | Backgrounds. | [Styling](styling.md#backgrounds) |
| `WindowAppearance`, `DefaultAppearance`, `ColorsForAppearance`, `LightColors`, `DarkColors` | System appearance palettes. | [Platforms](platform.md#appearance) |
| `ContrastRatio`, `RelativeLuminance` | Accessibility checks. | [Styling](styling.md#colors) |

## `font` and `text`

| Exported | Meaning | Guide |
| --- | --- | --- |
| `font.Font`, `font.New`, `font.Default` | Font descriptors. | [Text](text.md#fonts) |
| `FontWeight`, `FontWidth`, `FontStyle` and constants | Font attributes. | [Text](text.md#fonts) |
| `FontFeatures`, `ParseFeatures`, `DisableLigatures` | OpenType feature list. | [Text](text.md#fonts) |
| `FontFallbacks`, `FallbacksFrom` | Ordered fallback families. | [Text](text.md#family-resolution) |
| `SystemFamilyFor` | Generic-family resolution. | [Text](text.md#family-resolution) |
| `text.System` (`AddFonts`, `LoadDir`, `FontID`, `LayoutLine`, `Ascent`, `Descent`, `LineHeight`) | Text system. | [Text](text.md#the-shaping-api) |
| `LineLayout`, `WrappedLineLayout`, `TextRun`, `FontRun` | Shaped lines and wrapping. | [Text](text.md#the-shaping-api) |
| `text.NewSystemWithSystemFonts` | Build a system from installed fonts. | [Text](text.md#fonts) |
| `BreakOpportunities`, `WrapWithIndent`, `IsRTL`, `VisualText` | Text utilities. | [Text](text.md#the-shaping-api) |
| `text.SystemFontDirs` | Platform font directories. | [Text](text.md#fonts) |

## `render`

| Exported | Meaning | Guide |
| --- | --- | --- |
| `Scene` | One frame's primitive list. | [Rendering](rendering.md#the-scene-type) |
| `Quad`, `Shadow`, `Underline`, `MonochromeSprite`, `PolychromeSprite`, `SubpixelSprite`, `PaintedPath`, `BackdropFilter` | Primitives. | [Rendering](rendering.md#the-scene-type) |
| `PathBuilder`, `NewPathBuilder`, `Path`, `PathCurve` | Path construction. | [Rendering](rendering.md#paths) |
| `ScalePath`, `TransformPath`, `PathBounds` | Path conversion. | [Rendering](rendering.md#paths) |
| `Atlas`, `NewAtlas`, `AtlasKey`, `AtlasTile` | Glyph and image atlas. | [Architecture](architecture.md) |
| `Rasterizer`, `NewRasterizer` | Software rasterizer. | [Architecture](architecture.md) |
| `BuildGpuFrameInto`, `GpuFrame`, `GpuBatch`, `GpuInstance` | GPU frame building. | [Architecture](architecture.md) |
| `RenderImage` | RGBA frame buffer. | [Rendering](rendering.md#capturing-a-frame) |
| `ContentMask`, `DirtyRegion` | Clipping and damage. | [Rendering](rendering.md#coordinates-and-scale) |

## `platform`

| Group | Exported | Guide |
| --- | --- | --- |
| Backends | `Platform`, `PlatformWindow`, `WindowRenderer`, `EventLoopBackend`, `Input`, `InputHandler`, `TextSystem` | [Platforms](platform.md#writing-a-backend) |
| Options | `WindowOptions`, `WindowBounds`, `WindowedBounds`, `WindowBoundsKind`, `WindowKind`, `WindowDecorations`, `WindowBackgroundAppearance`, `WindowCallbacks`, `TitlebarOptions` | [Platforms](platform.md#window-options) |
| Monitors | `Display` | [Platforms](platform.md#displays-and-scale) |
| Input | `MouseDownEvent`, `MouseUpEvent`, `MouseMoveEvent`, `MouseExitEvent`, `ScrollEvent`, `ScrollDelta`, `KeyDownEvent`, `KeyUpEvent`, `ModifiersChangedEvent`, `CompositionEvent`, `FileDropEvent`, `TouchEvent`, `TouchDragEvent`, `PinchEvent`, `LongPressEvent`, `BackGestureEvent` | [Events](events.md) |
| Enums | `MouseButton`, `MouseCursorStyle`, `ScrollSource`, `TouchPhase`, `CompositionPhase`, `FileDropKind`, `NavigationDirection`, `BackGesturePhase` | [Events](events.md) |
| System services | `ClipboardItem`, `Notification`, `FileDialogOptions` | [Platforms](platform.md#clipboard) |
| Webviews | `WebView`, `WebViewProvider` | [Platforms](platform.md#native-webviews) |
| Results | `DispatchEventResult`, `RenderImage` | [Testing](testing.md) |

`platform/auto` exports `New() (Platform, error)`. `platform/headless` exports
`New(viewport) *Platform` plus a `Window` with `Image`, `PNG`, `Draw` and
`DispatchInput`.

## `action` and `keymap`

| Exported | Meaning | Guide |
| --- | --- | --- |
| `Action` interface, `Unit[T]`, `Buildable` | Command definitions. | [Keymaps](keymaps.md#define-an-action) |
| `Registry`, `NewRegistry` | Name/type registry for configuration. | [Keymaps](keymaps.md#the-action-registry) |
| `NoAction`, `Unbind`, `IsNoAction`, `IsUnbind` | Disable commands and bindings. | [Keymaps](keymaps.md#unbinding) |
| `keymap.New(os)`, `Keymap` | Binding table. | [Keymaps](keymaps.md#bind-keystrokes) |
| `NewBinding(keys, action, context, os)` | Parse a binding. | [Keymaps](keymaps.md#bind-keystrokes) |
| `ParseKeystroke`, `Keystroke`, `Modifiers` | Keystroke parsing. | [Keymaps](keymaps.md#bind-keystrokes) |
| `KeyContext`, `NewContext`, `ParsePredicate`, `PredicateEnabled` | Context predicates. | [Keymaps](keymaps.md#contexts) |
| `Binding`, `AllBindingsForInput`, `BindingsForInput`, `PossibleNextBindings` | Matching. | [Keymaps](keymaps.md#bind-keystrokes) |
| `OS`, `OSMac`, `OSLinux`, `OSWindows` | Platform modifier rules. | [Keymaps](keymaps.md#bind-keystrokes) |

## `motion` and `spring`

| Exported | Meaning | Guide |
| --- | --- | --- |
| `motion.New(d)`, `motion.Spring(cfg)` | Motion constructors. | [Animation](animation.md#the-motion-package) |
| `Motion`, `MotionSample`, `Progress`, `Direction`, `Playback`, `Iterations` | Sampling. | [Animation](animation.md#the-motion-package) |
| `Animated[T]`, `NewAnimated`, `NewFloatAnimated`, `NewHslaAnimated`, `NewPixelsAnimated` | Stateful animated values. | [Animation](animation.md#animated-values) |
| `LerpFloat`, `LerpHsla`, `LerpPixels`, `LinearEasing` | Helpers. | [Animation](animation.md#animated-values) |
| `spring.Config`, `spring.NewConfig`, `spring.State`, `spring.Phase` | Spring model. | [Animation](animation.md#springs) |

## `gestures`

| Exported | Meaning | Guide |
| --- | --- | --- |
| `TouchGestureRecognizer`, `NewTouchGestureRecognizer` | Portable touch recognizer. | [Events](events.md#touch-and-gestures) |
| `GestureTuning`, `DefaultGestureTuning`, `GestureKinds`, `NoGestureKinds`, `AllGestureKinds` | Configuration. | [Events](events.md#touch-and-gestures) |
| `ScrollPhysics`, `IOSScrollPhysics`, `AndroidScrollPhysics`, `ExponentialScrollPhysics`, `FrictionSplineScrollPhysics` | Momentum models. | [Events](events.md#touch-and-gestures) |
| `RecognizedGesture`, `OngoingScroll`, `Axis` | Results. | [Events](events.md#touch-and-gestures) |

## Next steps

- [Getting started](getting-started.md): build a first app.
- [Architecture](architecture.md): how the packages fit together.
- [Troubleshooting](troubleshooting.md): symptoms and fixes.
