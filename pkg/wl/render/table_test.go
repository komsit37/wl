package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/komsit37/wl/pkg/wl/types"
)

func renderTable(t *testing.T, lists []types.Watchlist, color bool) string {
	t.Helper()
	var b bytes.Buffer
	if err := NewTableRenderer().Render(&b, lists, RenderOptions{Color: color, MaxColWidth: 40}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestTableNoColorHasNoEscapes(t *testing.T) {
	lists := []types.Watchlist{
		{Name: "a", Columns: []string{"sym", "note"}, Items: []types.Item{{Sym: "7203.T", Fields: map[string]any{"note": "core"}}}},
		{Name: "b", Columns: []string{"sym"}, Items: []types.Item{{Sym: "AAPL"}}},
	}
	if out := renderTable(t, lists, false); strings.ContainsRune(out, '\x1b') {
		t.Fatalf("--no-color output contains ANSI escapes: %q", out)
	}
	if out := renderTable(t, lists, true); !strings.ContainsRune(out, '\x1b') {
		t.Fatalf("color output has no ANSI escapes: %q", out)
	}
}

func TestTableStripsTerminalControls(t *testing.T) {
	// A YAML note or Yahoo text could set the window title (OSC) or clear the screen.
	lists := []types.Watchlist{
		{Name: "x\x1b[2J", Columns: []string{"sym", "note"}, Items: []types.Item{{Sym: "X\x1b]0;pwned\a", Fields: map[string]any{"note": "a\x1b[31mred\r\x9b2J\tz"}}}},
		{Name: "b", Columns: []string{"sym"}, Items: []types.Item{{Sym: "AAPL"}}},
	}
	out := renderTable(t, lists, false)
	if strings.ContainsAny(out, "\x1b\a\r\u009b\t") {
		t.Fatalf("control characters reached the terminal: %q", out)
	}
	if !strings.Contains(out, "a\uFFFD[31mred\uFFFD\uFFFD2J z") {
		t.Fatalf("note not sanitized as expected: %q", out)
	}
	if got := TermSafe("line1\nline2"); got != "line1\nline2" {
		t.Fatalf("newlines must survive for multi-line cells: %q", got)
	}
}
