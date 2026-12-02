package elements

import (
	"github.com/FlameInTheDark/go-gpui/geometry"
)

// ListAlignment controls whether the list scrolls from top to bottom or from
// bottom to top (ListAlignment).
type ListAlignment uint8

const (
	// ListAlignmentTop scrolls from top to bottom, like most lists.
	ListAlignmentTop ListAlignment = iota
	// ListAlignmentBottom scrolls from bottom to top, like a chat log.
	ListAlignmentBottom
)

// FollowMode controls whether the list automatically follows new content at
// the end (FollowMode).
type FollowMode uint8

const (
	// FollowNormal disables automatic following.
	FollowNormal FollowMode = iota
	// FollowTail auto-scrolls along with the tail while the view is at the
	// bottom, and re-engages once the user returns to the bottom.
	FollowTail
)

// ListScrollEvent describes a scroll in terms of the list's items (
// ListScrollEvent).
type ListScrollEvent struct {
	// VisibleRange is the [first, last) range of visible items after the
	// scroll event.
	VisibleRange [2]int
	// Count is the number of visible items.
	Count int
	// IsScrolled reports whether the list was scrolled.
	IsScrolled bool
	// IsFollowingTail reports whether tail-follow is active.
	IsFollowingTail bool
}

// ListState is the persistent state a view holds on behalf of a virtualized
// List (ListState). Construct it with NewListState and pass it to
// NewListWithState.
type ListState struct {
	inner         *listState
	itemCount     int
	alignment     ListAlignment
	overdraw      geometry.Pixels
	measureAll    bool
	uniformHint   geometry.Pixels
	scrollHandler func(ListScrollEvent)
	follow        FollowMode
	width         float32
	height        float32
}

// NewListState creates a list state with itemCount items. overdraw is the
// extra pixel margin measured above and below the viewport, which keeps fast
// scrolls from popping in content.
func NewListState(itemCount int, alignment ListAlignment, overdraw geometry.Pixels) *ListState {
	if itemCount < 0 {
		itemCount = 0
	}
	return &ListState{
		inner:     &listState{itemHeights: map[int]float32{}, scrollTo: -1},
		itemCount: itemCount,
		alignment: alignment,
		overdraw:  overdraw,
	}
}

// NewListWithState creates a virtualized list backed by an external state.
func NewListWithState(state *ListState, renderItem ListItemRender) *List {
	l := NewList(0, renderItem)
	l.AttachState(state)
	return l
}

// AttachState shares external list state with this element.
func (l *List) AttachState(state *ListState) *List {
	l.sharedState = state
	if state != nil {
		l.syncFromState()
	}
	return l
}

// State returns the shared state, or nil for a standalone list.
func (l *List) State() *ListState { return l.sharedState }

// MeasureAll makes the list measure every item during layout so scrollbar
// extents are exact from the first frame (ListState.measure_all).
func (s *ListState) MeasureAll() *ListState {
	s.measureAll = true
	return s
}

// WithUniformItemHeight pre-populates every unmeasured item with a uniform
// height hint, so the scrollbar thumb is correctly sized from the first frame
// (ListState.with_uniform_item_height).
func (s *ListState) WithUniformItemHeight(height geometry.Pixels) *ListState {
	s.uniformHint = height
	s.applyUniformHeight()
	return s
}

// Reset replaces the item count and clears scroll/measurement state (
// ListState.reset).
func (s *ListState) Reset(itemCount int) {
	if itemCount < 0 {
		itemCount = 0
	}
	s.itemCount = itemCount
	*s.inner = listState{itemHeights: map[int]float32{}, scrollTo: -1}
	s.applyUniformHeight()
}

// ResetWithUniformHeight resets the list and applies a uniform height hint.
func (s *ListState) ResetWithUniformHeight(itemCount int, height geometry.Pixels) {
	s.uniformHint = height
	s.Reset(itemCount)
}

func (s *ListState) applyUniformHeight() {
	if s.uniformHint <= 0 {
		return
	}
	if s.inner.itemHeights == nil {
		s.inner.itemHeights = map[int]float32{}
	}
	for i := 0; i < s.itemCount; i++ {
		if _, ok := s.inner.itemHeights[i]; !ok {
			s.inner.itemHeights[i] = s.uniformHint.AsF32()
		}
	}
}

// Remeasure invalidates every measured height while preserving scroll.
func (s *ListState) Remeasure() {
	s.RemeasureItems(0, s.itemCount)
}

// RemeasureItems invalidates the heights in [start, end).
func (s *ListState) RemeasureItems(start, end int) {
	if start < 0 {
		start = 0
	}
	if end > s.itemCount {
		end = s.itemCount
	}
	for i := start; i < end; i++ {
		delete(s.inner.itemHeights, i)
	}
	s.applyUniformHeight()
}

// ItemCount returns the number of items.
func (s *ListState) ItemCount() int { return s.itemCount }

// SetItemCount replaces the item count without changing scroll anchor
// (ListState.reset with the same anchor semantics).
func (s *ListState) SetItemCount(count int) {
	if count < 0 {
		count = 0
	}
	s.itemCount = count
	s.applyUniformHeight()
}

// Splice informs the state that items in [start, end) were replaced by count
// new items (ListState.splice).
func (s *ListState) Splice(start, end, count int) {
	if start < 0 {
		start = 0
	}
	if end < start {
		end = start
	}
	if end > s.itemCount {
		end = s.itemCount
	}
	oldLen := end - start
	newCount := s.itemCount - oldLen + count
	if newCount < 0 {
		newCount = 0
	}
	heights := make(map[int]float32, len(s.inner.itemHeights))
	for i, h := range s.inner.itemHeights {
		switch {
		case i < start:
			heights[i] = h
		case i >= end:
			heights[i+count-oldLen] = h
		}
	}
	s.inner.itemHeights = heights
	s.itemCount = newCount
	if s.inner.scrollTo >= end {
		s.inner.scrollTo += count - oldLen
	} else if s.inner.scrollTo >= start {
		s.inner.scrollTo = start
	}
}

// SpliceFocusable is Splice for callers that also supply focusable handles;
// this implementation does not track per-item focus handles, so the handles are ignored.
func (s *ListState) SpliceFocusable(start, end, count int) { s.Splice(start, end, count) }

// IsScrolledToEnd reports whether the view is at the end and whether the
// content height is known (returns None when it is not).
func (s *ListState) IsScrolledToEnd() (atEnd bool, known bool) {
	if s.viewportHeight() <= 0 {
		return false, false
	}
	max := s.maxScrollTop()
	if max <= 0 {
		return false, false
	}
	return s.inner.scrollTop >= max-0.5, true
}

// SetScrollHandler installs a handler invoked after each paint.
func (s *ListState) SetScrollHandler(handler func(ListScrollEvent)) {
	s.scrollHandler = handler
}

// LogicalScrollTop returns the item index at the top of the viewport and how
// far into it the viewport starts (ListState.logical_scroll_top).
func (s *ListState) LogicalScrollTop() ListOffset {
	return s.offsetAt(s.inner.scrollTop)
}

func (s *ListState) offsetAt(top float32) ListOffset {
	if top <= 0 {
		return ListOffset{}
	}
	acc := float32(0)
	for i := 0; i < s.itemCount; i++ {
		h := s.heightAt(i)
		if acc+h > top {
			return ListOffset{ItemIx: i, OffsetInItem: top - acc}
		}
		acc += h
	}
	return ListOffset{ItemIx: s.itemCount}
}

func (s *ListState) heightAt(i int) float32 {
	if h, ok := s.inner.itemHeights[i]; ok && h > 0 {
		return h
	}
	if s.uniformHint > 0 {
		return s.uniformHint.AsF32()
	}
	return averageItemHeight(s.inner.itemHeights, s.itemCount)
}

// ScrollBy scrolls by distance; positive values move toward the end.
func (s *ListState) ScrollBy(distance geometry.Pixels) {
	if distance == 0 {
		return
	}
	if distance < 0 {
		s.inner.following = false
	}
	max := s.maxScrollTop()
	s.inner.scrollTop += distance.AsF32()
	if s.inner.scrollTop < 0 {
		s.inner.scrollTop = 0
	}
	if s.inner.scrollTop > max {
		s.inner.scrollTop = max
	}
	s.inner.scroll = -s.inner.scrollTop
}

// ScrollToEnd pins the view past the last item (
// ListState.scroll_to_end), so a growing tail always shows its bottom.
func (s *ListState) ScrollToEnd() {
	s.inner.scrollTo = s.itemCount
	s.inner.scrollStrategy = ScrollTop
	s.inner.scrollStrict = false
	s.inner.following = s.follow == FollowTail
}

// SetFollowMode sets the follow policy. Tail mode engages following and snaps
// to the end immediately.
func (s *ListState) SetFollowMode(mode FollowMode) {
	s.follow = mode
	s.inner.follow = mode == FollowTail
	if mode == FollowTail {
		s.inner.following = true
		s.inner.scrollTo = s.itemCount
		s.inner.scrollStrategy = ScrollTop
	} else {
		s.inner.following = false
	}
}

// FollowMode returns the configured follow policy.
func (s *ListState) FollowMode() FollowMode { return s.follow }

// PauseFollowingTail freezes the current position while keeping Tail mode, so
// following resumes when the view returns to the bottom.
func (s *ListState) PauseFollowingTail() { s.inner.following = false }

// IsFollowingTail reports whether following is active and Tail mode is set.
func (s *ListState) IsFollowingTail() bool {
	return s.follow == FollowTail && s.inner.following
}

// Alignment returns the configured alignment.
func (s *ListState) Alignment() ListAlignment { return s.alignment }

// BoundsForItem returns the item's viewport-relative bounds when its geometry
// is known. Unmeasured items use the uniform hint or average measured height.
func (s *ListState) BoundsForItem(index int) (geometry.Bounds[geometry.Pixels], bool) {
	if index < 0 || index >= s.itemCount {
		return geometry.Bounds[geometry.Pixels]{}, false
	}
	top := float32(0)
	for i := 0; i < index; i++ {
		top += s.heightAt(i)
	}
	height := s.heightAt(index)
	width := s.width
	if width <= 0 {
		width = s.inner.lastWidth
	}
	if width <= 0 {
		width = s.height
	}
	bounds := geometry.Bounds[geometry.Pixels]{
		Origin: geometry.Point[geometry.Pixels]{
			X: 0,
			Y: geometry.Px(top - s.inner.scrollTop),
		},
		Size: geometry.Size[geometry.Pixels]{
			Width:  geometry.Px(width),
			Height: geometry.Px(height),
		},
	}
	if s.alignment == ListAlignmentBottom && s.viewportHeight() > 0 && s.maxScrollTop() <= 0 {
		bounds.Origin.Y = geometry.Px(s.viewportHeight() - s.contentHeight() + top)
	}
	return bounds, true
}

// ViewportBounds returns the viewport-relative bounds of the visible region.
func (s *ListState) ViewportBounds() (geometry.Bounds[geometry.Pixels], bool) {
	if s.viewportHeight() <= 0 {
		return geometry.Bounds[geometry.Pixels]{}, false
	}
	return geometry.Bounds[geometry.Pixels]{
		Origin: geometry.Point[geometry.Pixels]{},
		Size: geometry.Size[geometry.Pixels]{
			Width:  geometry.Px(s.width),
			Height: geometry.Px(s.height),
		},
	}, true
}

// ContentHeight returns the total height of all items.
func (s *ListState) ContentHeight() geometry.Pixels {
	return geometry.Px(s.contentHeight())
}

func (s *ListState) contentHeight() float32 {
	total := float32(0)
	for i := 0; i < s.itemCount; i++ {
		total += s.heightAt(i)
	}
	return total
}

func (s *ListState) maxScrollTop() float32 {
	if s.viewportHeight() <= 0 {
		return 0
	}
	max := s.contentHeight() - s.viewportHeight()
	if max < 0 {
		return 0
	}
	return max
}

// ScrollOffset returns the current positive scroll offset.
func (s *ListState) ScrollOffset() geometry.Pixels {
	return geometry.Px(s.inner.scrollTop)
}

// syncFromState adopts the shared state before a frame.
func (l *List) syncFromState() {
	if l.sharedState == nil {
		return
	}
	if l.sharedState.inner == nil {
		l.sharedState.inner = &listState{itemHeights: map[int]float32{}, scrollTo: -1}
	}
	l.state = l.sharedState.inner
	l.itemCount = l.sharedState.itemCount
	l.overscroll = l.sharedState.overdraw.AsF32()
	l.followMode = l.sharedState.follow == FollowTail
}

// syncToState publishes frame results to the shared state.
func (l *List) syncToState() {
	if l.sharedState == nil || l.state == nil {
		return
	}
	l.sharedState.itemCount = l.itemCount
	l.sharedState.width = l.state.lastWidth
	l.sharedState.height = l.state.lastHeight
}

// UniformListScrollHandle is the shareable scroll handle for a UniformList
// (UniformListScrollHandle). Attach it with UniformList.TrackScroll.
type UniformListScrollHandle struct {
	pending        *deferredScroll
	scroll         float32
	scrollMax      float32
	itemHeight     float32
	itemCount      int
	viewportHeight float32
	yFlipped       bool
}

// NewUniformListScrollHandle creates an empty scroll handle.
func NewUniformListScrollHandle() *UniformListScrollHandle {
	return &UniformListScrollHandle{}
}

// ScrollToItem scrolls an item into view with the given strategy.
func (h *UniformListScrollHandle) ScrollToItem(index int, strategy ScrollStrategy) {
	h.pending = &deferredScroll{itemIndex: index, strategy: strategy}
}

// ScrollToItemStrict scrolls an item into view even when already visible.
func (h *UniformListScrollHandle) ScrollToItemStrict(index int, strategy ScrollStrategy) {
	h.pending = &deferredScroll{itemIndex: index, strategy: strategy, strict: true}
}

// ScrollToItemWithOffset scrolls an item into view reserving offset items.
func (h *UniformListScrollHandle) ScrollToItemWithOffset(index int, strategy ScrollStrategy, offset int) {
	h.pending = &deferredScroll{itemIndex: index, strategy: strategy, offset: offset}
}

// ScrollToItemStrictWithOffset is the strict variant of
// ScrollToItemWithOffset.
func (h *UniformListScrollHandle) ScrollToItemStrictWithOffset(index int, strategy ScrollStrategy, offset int) {
	h.pending = &deferredScroll{itemIndex: index, strategy: strategy, offset: offset, strict: true}
}

// YFlipped reports whether the associated list renders vertically flipped.
func (h *UniformListScrollHandle) YFlipped() bool { return h.yFlipped }

// LogicalScrollTopIndex returns the index of the item at the top of the
// viewport.
func (h *UniformListScrollHandle) LogicalScrollTopIndex() int {
	if h.itemHeight <= 0 {
		return 0
	}
	ix := int(-h.scroll / h.itemHeight)
	if ix < 0 {
		return 0
	}
	if ix >= h.itemCount {
		return h.itemCount
	}
	return ix
}

// IsScrollable reports whether the content exceeds the viewport.
func (h *UniformListScrollHandle) IsScrollable() bool { return h.scrollMax > 0 }

// IsScrolledToEnd reports whether the view is at the end and whether the
// extent is known.
func (h *UniformListScrollHandle) IsScrolledToEnd() (atEnd bool, known bool) {
	if h.scrollMax <= 0 {
		return false, false
	}
	return -h.scroll >= h.scrollMax-0.5, true
}

// ScrollToBottom scrolls to the final item.
func (h *UniformListScrollHandle) ScrollToBottom() {
	if h.itemCount > 0 {
		h.ScrollToItem(h.itemCount-1, ScrollBottom)
	}
}

func (h *UniformListScrollHandle) takePending() *deferredScroll {
	p := h.pending
	h.pending = nil
	return p
}

func (h *UniformListScrollHandle) publish(state uniformState, itemCount int, viewportHeight float32) {
	h.scroll = state.scroll
	h.scrollMax = state.scrollMax
	h.itemHeight = state.itemHeight
	h.itemCount = itemCount
	h.viewportHeight = viewportHeight
}

func (s *ListState) viewportHeight() float32 {
	if s.height > 0 {
		return s.height
	}
	return s.inner.lastHeight
}
