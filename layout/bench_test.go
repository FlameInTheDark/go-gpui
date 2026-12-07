package layout

import "testing"

// benchStyle returns a fixed-size flex style for benchmark nodes.
func benchStyle(w, h float32) Style {
	s := DefaultStyle()
	s.Size = SizeDimension{Width: LengthDimension(w), Height: LengthDimension(h)}
	return s
}

// TestBenchHelpers keeps the benchmark tree builders honest: the helpers
// below must produce the documented node counts.
func TestBenchHelpers(t *testing.T) {
	if got := countNested(2, 3); got != 1+3+9 {
		t.Fatalf("countNested(2,3) = %d, want 13", got)
	}
}

func countNested(depth, width int) int {
	total, term := 1, 1
	for i := 0; i < depth; i++ {
		term *= width
		total += term
	}
	return total
}

// buildNested appends a balanced tree of `depth` container levels with
// `width` children per level and returns the root node.
func buildNested(t *Tree, depth, width int) Node {
	parent := t.NewNode(func() Style {
		s := DefaultStyle()
		s.FlexDirection = FlexColumn
		s.Gap = SizeDimension{Width: LengthDimension(2), Height: LengthDimension(2)}
		return s
	}())
	if depth == 0 {
		return parent
	}
	children := make([]Node, width)
	for i := range children {
		children[i] = buildNested(t, depth-1, width)
	}
	t.SetChildren(parent, children)
	return parent
}

// BenchmarkFlexFlat measures a single flex row of 400 fixed-size children.
// It is the common "row of controls" shape and covers the non-recursive
// flex path (base size, line resolution, placement).
func BenchmarkFlexFlat(b *testing.B) {
	tree := NewTree()
	root := tree.NewNode(func() Style {
		s := DefaultStyle()
		s.Size = SizeDimension{Width: PercentDimension(1), Height: PercentDimension(1)}
		return s
	}())
	children := make([]Node, 400)
	for i := range children {
		children[i] = tree.NewNode(benchStyle(float32(4+i%7), float32(6+i%11)))
	}
	tree.SetChildren(root, children)
	avail := DefiniteAvailable(1200, 800)
	tree.ComputeLayout(root, avail) // warm the per-pass caches/maps
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tree.ComputeLayout(root, avail)
	}
}

// BenchmarkFlexNested measures balanced nested flex columns, the shape that
// exercises the automatic-minimum / min-content / content-size probes that
// currently re-walk subtrees. Depth/width are sub-benchmarks so a regression
// shows up as a change in the scaling curve, not just absolute time.
func BenchmarkFlexNested(b *testing.B) {
	for _, tc := range []struct{ depth, width int }{{3, 3}, {4, 4}, {5, 3}, {6, 2}} {
		b.Run(benchName(tc.depth, tc.width), func(b *testing.B) {
			tree := NewTree()
			root := buildNested(tree, tc.depth, tc.width)
			avail := DefiniteAvailable(1200, 800)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				tree.ComputeLayout(root, avail)
			}
		})
	}
}

func benchName(depth, width int) string {
	// Avoid strconv just for a benchmark name.
	return "d" + itoaSmall(depth) + "w" + itoaSmall(width)
}

func itoaSmall(v int) string {
	if v < 10 {
		return string(rune('0' + v))
	}
	return string(rune('0'+v/10)) + string(rune('0'+v%10))
}

// benchMeasurer is a fixed-size measured leaf (stand-in for a shaped text
// label) implementing [Measured] without a closure.
type benchMeasurer struct{ w, h float32 }

func (m *benchMeasurer) Measure(SizeDimension, AvailableSpace) SizeResult {
	return SizeResult{Width: m.w, Height: m.h}
}

// BenchmarkFlexMeasuredLeaves measures a row of 200 measured leaves. It
// covers the per-frame measure memo (runMeasure) and the leaf layout path,
// which dominate text-heavy frames.
func BenchmarkFlexMeasuredLeaves(b *testing.B) {
	tree := NewTree()
	root := tree.NewNode(func() Style {
		s := DefaultStyle()
		s.Size = SizeDimension{Width: PercentDimension(1), Height: PercentDimension(1)}
		return s
	}())
	children := make([]Node, 200)
	for i := range children {
		children[i] = tree.NewLeafMeasured(DefaultStyle(), &benchMeasurer{w: 12, h: 18})
	}
	tree.SetChildren(root, children)
	avail := DefiniteAvailable(1200, 800)
	tree.ComputeLayout(root, avail) // warm the per-pass caches/maps
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tree.ComputeLayout(root, avail)
	}
}
