package pipeline_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jedib0t/go-pretty/v6/text"
	"github.com/komsit37/wl/pkg/wl/pipeline"
	"github.com/komsit37/wl/pkg/wl/render"
	"github.com/komsit37/wl/pkg/wl/source"
	"github.com/komsit37/wl/pkg/wl/types"
	yfgo "github.com/komsit37/yf-go"
)

type fakeFetcher struct {
	mu    sync.Mutex
	calls map[string][]yfgo.QuoteSummaryModule
}

func (f *fakeFetcher) QuoteSummary(_ context.Context, sym string, mods []yfgo.QuoteSummaryModule) (any, error) {
	f.mu.Lock()
	f.calls[sym] = append([]yfgo.QuoteSummaryModule(nil), mods...)
	f.mu.Unlock()
	if sym == "BAD" {
		return nil, errors.New("quote unavailable")
	}
	return map[string]any{"price": map[string]any{"longName": "Yahoo " + sym, "regularMarketPrice": map[string]any{"raw": 2310.5, "fmt": "2,310.50"}, "regularMarketChangePercent": map[string]any{"raw": -1.23, "fmt": "-1.23%"}}}, nil
}
func checkGolden(t *testing.T, name, actual string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll("testdata", 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(actual), 0644); err != nil {
			t.Fatal(err)
		}
	}
	expected, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if actual != string(expected) {
		t.Errorf("%s mismatch:\n%s", name, actual)
	}
}
func run(t *testing.T, src source.Source, spec any, columns []string, rnd render.Renderer) (string, *fakeFetcher) {
	t.Helper()
	var b bytes.Buffer
	f := &fakeFetcher{calls: map[string][]yfgo.QuoteSummaryModule{}}
	r := pipeline.Runner{Source: src, Renderer: rnd, Writer: &b, Fetcher: f}
	if err := r.Execute(context.Background(), spec, pipeline.ExecuteOptions{Columns: columns, Color: false, PrettyJSON: true, MaxColWidth: 40}); err != nil {
		t.Fatal(err)
	}
	return b.String(), f
}
func TestJSONGoldens(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		input string
		cols  []string
	}{
		{"flat", map[string]string{"flat.yaml": "columns: [sym, name, price, chg%, cost, note]\nwatchlist:\n  - sym: 6503.T\n    name: YAML name\n    cost: 1850\n    note: thesis\n    price: 999\n  - sym: BAD\n    cost: 12\n"}, "flat.yaml", nil},
		{"nested", map[string]string{"nested.yaml": "watchlist:\n  - name: activists\n    watchlist:\n      - name: Elliott\n        watchlist:\n          - sym: 6503.T\n            cost: 1850\n"}, "nested.yaml", []string{"sym", "name", "price", "chg%", "yaml"}},
		{"directory", map[string]string{"Japan/activists.yaml": "watchlist:\n  - name: Elliott\n    watchlist:\n      - sym: 6503.T\n        note: position\n", "US/core.yml": "watchlist:\n  - sym: AAPL\n    cost: 200\n"}, "", []string{"sym", "name", "price", "chg%", "yaml"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for rel, body := range tc.files {
				path := filepath.Join(dir, rel)
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0644); err != nil {
					t.Fatal(err)
				}
			}
			spec := dir
			if tc.input != "" {
				spec = filepath.Join(dir, tc.input)
			}
			out, f := run(t, source.YAMLSource{}, spec, tc.cols, render.NewJSONRenderer())
			checkGolden(t, tc.name+".json", out)
			if tc.name == "flat" {
				if !reflect.DeepEqual(f.calls["6503.T"], []yfgo.QuoteSummaryModule{yfgo.ModulePrice}) {
					t.Fatalf("modules: %v", f.calls)
				}
				if !strings.Contains(out, `"error": "quote unavailable"`) {
					t.Fatal("missing per-symbol error")
				}
			}
		})
	}
}
func TestQuoteSource(t *testing.T) {
	src := source.StaticSource{{Name: "quote", Group: []string{}, Items: []types.Item{{Sym: "AAPL", Fields: map[string]any{}}, {Sym: "7203.T", Fields: map[string]any{}}}}}
	cols := []string{"sym", "name", "price", "chg%"}
	out, _ := run(t, src, nil, cols, render.NewJSONRenderer())
	checkGolden(t, "quote.json", out)

}

func TestSampleTableGolden(t *testing.T) {
	table, _ := run(t, source.YAMLSource{}, filepath.Join("..", "..", "..", "samples", "simple.yaml"), []string{"sym", "name", "price", "chg%", "note", "good"}, render.NewTableRenderer())
	checkGolden(t, "table.txt", text.StripEscape(table))
}

func TestFetchErrorsReportedOnce(t *testing.T) {
	src := source.StaticSource{
		{Name: "a", Items: []types.Item{{Sym: "BAD", Fields: map[string]any{}}, {Sym: "AAPL", Fields: map[string]any{}}}},
		{Name: "b", Items: []types.Item{{Sym: "BAD", Fields: map[string]any{}}}},
	}
	var out, errs bytes.Buffer
	f := &fakeFetcher{calls: map[string][]yfgo.QuoteSummaryModule{}}
	r := pipeline.Runner{Source: src, Renderer: render.NewTableRenderer(), Writer: &out, Fetcher: f, Errors: &errs}
	if err := r.Execute(context.Background(), nil, pipeline.ExecuteOptions{Columns: []string{"sym", "price"}}); err != nil {
		t.Fatal(err)
	}
	if got, want := errs.String(), "wl: BAD: quote unavailable\n"; got != want {
		t.Fatalf("errors = %q, want %q", got, want)
	}
	if !strings.Contains(out.String(), "2,310.50") {
		t.Fatalf("good symbol not rendered: %q", out.String())
	}
}
