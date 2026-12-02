package elements

import (
	"testing"

	"github.com/FlameInTheDark/go-gpui/geometry"
)

func TestListStateBoundsAndScrolling(t *testing.T) {
	state := NewListState(100, ListAlignmentTop, geometry.Px(40)).WithUniformItemHeight(geometry.Px(20))
	state.inner.lastWidth = 300
	state.inner.lastHeight = 100

	if got := state.ItemCount(); got != 100 {
		t.Fatalf("item count = %d", got)
	}
	if got := state.ContentHeight(); got != 2000 {
		t.Fatalf("content height = %v", got)
	}
	bounds, ok := state.BoundsForItem(10)
	if !ok || bounds.Origin.Y != 200 || bounds.Size.Height != 20 || bounds.Size.Width != 300 {
		t.Fatalf("bounds for item 10 = %+v, %v", bounds, ok)
	}

	state.ScrollBy(geometry.Px(50))
	bounds, _ = state.BoundsForItem(10)
	if bounds.Origin.Y != 150 {
		t.Fatalf("scrolled item origin = %v", bounds.Origin.Y)
	}
	if got := state.ScrollOffset(); got != 50 {
		t.Fatalf("scroll offset = %v", got)
	}
	if offset := state.LogicalScrollTop(); offset.ItemIx != 2 || offset.OffsetInItem != 10 {
		t.Fatalf("logical scroll top = %+v", offset)
	}

	if atEnd, known := state.IsScrolledToEnd(); !known || atEnd {
		t.Fatalf("scrolled to end = %v, %v", atEnd, known)
	}
	state.ScrollToEnd()
	state.inner.lastHeight = 100
	state.inner.scrollTop = state.maxScrollTop()
	state.inner.scroll = -state.inner.scrollTop
	if atEnd, known := state.IsScrolledToEnd(); !known || !atEnd {
		t.Fatalf("after scroll to end = %v, %v", atEnd, known)
	}
}

func TestListStateSpliceAndFollow(t *testing.T) {
	state := NewListState(10, ListAlignmentTop, geometry.Px(20)).WithUniformItemHeight(geometry.Px(10))
	state.inner.itemHeights[2] = 42
	state.Splice(2, 4, 1)
	if got := state.ItemCount(); got != 9 {
		t.Fatalf("item count after splice = %d", got)
	}
	if got := state.inner.itemHeights[3]; got != 10 {
		t.Fatalf("shifted height = %v", got)
	}
	if _, ok := state.inner.itemHeights[2]; ok {
		t.Fatal("spliced range should be unmeasured")
	}

	state.SetFollowMode(FollowTail)
	if state.FollowMode() != FollowTail || !state.IsFollowingTail() {
		t.Fatalf("follow mode = %v following=%v", state.FollowMode(), state.IsFollowingTail())
	}
	state.PauseFollowingTail()
	if state.IsFollowingTail() {
		t.Fatal("pause should stop following")
	}

	state.ResetWithUniformHeight(4, geometry.Px(8))
	if state.ItemCount() != 4 || state.ContentHeight() != 32 {
		t.Fatalf("reset state = %d / %v", state.ItemCount(), state.ContentHeight())
	}
}

func TestUniformListScrollHandle(t *testing.T) {
	h := NewUniformListScrollHandle()
	h.ScrollToItem(8, ScrollCenter)
	if p := h.takePending(); p == nil || p.itemIndex != 8 || p.strategy != ScrollCenter {
		t.Fatalf("pending scroll = %+v", p)
	}
	h.ScrollToItemStrictWithOffset(3, ScrollBottom, 2)
	if p := h.takePending(); p == nil || !p.strict || p.offset != 2 {
		t.Fatalf("strict pending = %+v", p)
	}

	h.publish(uniformState{scroll: -100, scrollMax: 400, itemHeight: 20}, 50, 200)
	if h.LogicalScrollTopIndex() != 5 {
		t.Fatalf("logical top = %d", h.LogicalScrollTopIndex())
	}
	if !h.IsScrollable() {
		t.Fatal("handle should be scrollable")
	}
	if atEnd, known := h.IsScrolledToEnd(); !known || atEnd {
		t.Fatalf("handle at end = %v, %v", atEnd, known)
	}
	h.ScrollToBottom()
	if p := h.takePending(); p == nil || p.itemIndex != 49 {
		t.Fatalf("scroll to bottom = %+v", p)
	}
}
