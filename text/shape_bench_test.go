package text

import (
	"fmt"
	"testing"

	"github.com/FlameInTheDark/go-gpui/font"
	"github.com/FlameInTheDark/go-gpui/geometry"
)

// loadBenchFonts registers the system fonts so the shaping benchmarks run on
// every supported OS (the previous benchmarks hardcoded a Linux font path and
// skipped on Windows).
func loadBenchFonts(b *testing.B, sys *System) {
	b.Helper()
	for _, dir := range SystemFontDirs() {
		_ = sys.LoadDir(dir)
		if len(sys.faces) > 0 {
			return
		}
	}
	b.Skip("no system fonts available")
}

// BenchmarkLayoutLineEditor measures shaping a typical editor line, the
// per-frame cost reported by the Windows editor (roughly one second of
// delay per keystroke). The line repeats, so it measures the hot cache path.
func BenchmarkLayoutLineEditor(b *testing.B) {
	sys := NewSystem()
	loadBenchFonts(b, sys)
	line := "func (ws *Workspace) Render(handle *gpui.WindowHandle[Workspace], cx *app.App, w *gpui.Window) gpui.Element {"
	runs := []FontRun{{Len: len(line), FontID: 0}}
	size := geometry.Px(14)

	// Warm-up.
	_ = sys.LayoutLine(line, size, runs)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = sys.LayoutLine(line, size, runs)
	}
}

// BenchmarkLayoutLineMiss measures shaping distinct lines, which misses the
// layout cache every call (the cold path after an edit).
func BenchmarkLayoutLineMiss(b *testing.B) {
	sys := NewSystem()
	loadBenchFonts(b, sys)
	runs := []FontRun{{Len: 1, FontID: 0}}
	size := geometry.Px(14)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		line := fmt.Sprintf("ws.scrolls = append(ws.scrolls, %d) // adjust the visible row", i)
		runs[0].Len = len(line)
		_ = sys.LayoutLine(line, size, runs)
	}
}

// BenchmarkWorkspaceFrame estimates a full editor frame: 45 visible code
// lines + 45 gutter numbers shaped twice per frame (measure + prepaint),
// which is what the editor's RenderPane does today.
func BenchmarkWorkspaceFrame(b *testing.B) {
	sys := NewSystem()
	loadBenchFonts(b, sys)
	lines := make([]string, 90)
	for i := range lines {
		lines[i] = fmt.Sprintf("\tws.scrolls = append(ws.scrolls, %d) // adjust the visible row", i)
	}
	runs := make([]FontRun, 1)
	size := geometry.Px(14)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, l := range lines {
			runs[0] = FontRun{Len: len(l), FontID: 0}
			_ = sys.LayoutLine(l, size, runs)
			_ = sys.LayoutLine(l, size, runs) // prepaint shapes again
		}
	}
}

var _ = font.Font{}
