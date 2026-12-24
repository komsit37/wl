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
	if !strings.Contains(out, "a\uFFFD[31mred\uFFFD2J z") {
		t.Fatalf("note not sanitized as expected: %q", out)
	}
	if got := TermSafe("line1\nline2"); got != "line1\nline2" {
		t.Fatalf("newlines must survive for multi-line cells: %q", got)
	}
}

func TestParseFormattedNumber(t *testing.T) {
	nums := map[string]float64{
		"2,310.50": 2310.5, "-1.23%": -1.23, "1.2B": 1.2e9, "38.57T": 38.57e12, "4.37k": 4370,
		"$1,234.56": 1234.56, "¥1,850": 1850, "￥1,850": 1850, "1,850円": 1850, "12.5x": 12.5, "15x": 15,
		"12€": 12, "A$5": 5, "US$3": 3, "1.2bn": 1.2e9, "~1.2B": 1.2e9, "3mn": 3e6, "(5.6)": -5.6, "+3%": 3, "1.5e+07": 1.5e7, ".5": 0.5, "1850": 1850,
	}
	for in, want := range nums {
		if got, ok := parseFormattedNumber(in); !ok || got != want {
			t.Errorf("%q = %v, %v; want %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"up 12%", "Sony 2025", "2026-11-12", "Q3", "Inf", "NaN", "-", "", "1,23", "core", "x", "円", "N/A", "∞", "5 years"} {
		if got, ok := parseFormattedNumber(in); ok {
			t.Errorf("%q parsed as number %v", in, got)
		}
	}
}

func TestSortLessIsTransitiveOverMixedValues(t *testing.T) {
	// "2" < "10" numerically, but "10" < "1x" < "2" as text: mixing the two
	// comparisons made a cycle. Numbers sort before text in both directions.
	keys := map[string]sortKey{
		"2": {disp: "2", num: 2, hasNum: true}, "10": {disp: "10", num: 10, hasNum: true},
		"1x": {disp: "1x"}, "abc": {disp: "abc"}, "": {missing: true},
	}
	order := func(desc bool, names ...string) {
		t.Helper()
		for i := 0; i < len(names); i++ {
			for j := 0; j < len(names); j++ {
				if got, want := sortLess(keys[names[i]], keys[names[j]], desc), i < j; got != want {
					t.Errorf("desc=%v: less(%q, %q) = %v, want %v", desc, names[i], names[j], got, want)
				}
			}
		}
	}
	order(false, "2", "10", "1x", "abc", "")
	order(true, "10", "2", "abc", "1x", "")
}

func TestSortByYAMLColumn(t *testing.T) {
	items := []types.Item{
		{Sym: "A", Fields: map[string]any{"cost": "n/a"}},
		{Sym: "B", Fields: map[string]any{"cost": 1850}},
		{Sym: "C", Fields: map[string]any{}},
		{Sym: "D", Fields: map[string]any{"cost": 200}},
	}
	var b bytes.Buffer
	lists := []types.Watchlist{{Columns: []string{"sym"}, Items: items}}
	if err := NewTableRenderer().Render(&b, lists, RenderOptions{SortBy: "cost", SortDesc: true}); err != nil {
		t.Fatal(err)
	}
	got := strings.Fields(b.String())
	if want := []string{"SYM", "B", "D", "A", "C"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("sort order %v, want %v", got, want)
	}
}

func TestLongCellsWrapAtWords(t *testing.T) {
	lists := []types.Watchlist{{Columns: []string{"note"}, Items: []types.Item{{Fields: map[string]any{"note": "President, CEO & Representative Director"}}}}}
	var b bytes.Buffer
	if err := NewTableRenderer().Render(&b, lists, RenderOptions{MaxColWidth: 20}); err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"President,", "Representative"} {
		if !strings.Contains(b.String(), word) {
			t.Fatalf("word %q split across lines:\n%s", word, b.String())
		}
	}
}

func TestTermSafeDropsCR(t *testing.T) {
	if got := TermSafe("a\r\nb"); got != "a\nb" {
		t.Fatalf("CRLF: %q", got)
	}
}

func TestMultiLineCellsKeepLineBreaksWhenWrapped(t *testing.T) {
	note := "line one\nline two which is quite a bit longer than twenty"
	lists := []types.Watchlist{{Columns: []string{"note"}, Items: []types.Item{{Fields: map[string]any{"note": note}}}}}
	var b bytes.Buffer
	if err := NewTableRenderer().Render(&b, lists, RenderOptions{MaxColWidth: 20}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(b.String(), "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[1]) != "line one" {
		t.Fatalf("first note line merged with the next:\n%s", b.String())
	}
}
