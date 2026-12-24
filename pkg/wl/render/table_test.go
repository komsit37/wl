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
