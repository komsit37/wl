package pipeline

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"

	yfgo "github.com/komsit37/yf-go"

	"github.com/komsit37/wl/pkg/wl/columns"
	"github.com/komsit37/wl/pkg/wl/filter"
	"github.com/komsit37/wl/pkg/wl/render"
	"github.com/komsit37/wl/pkg/wl/source"
	"github.com/komsit37/wl/pkg/wl/types"
)

type Runner struct {
	Source   source.Source
	Renderer render.Renderer
	Writer   io.Writer
	Fetcher  Fetcher
	// Errors receives one line per symbol whose quote fetch failed, after
	// rendering (the table shows such rows blank). Nil discards them.
	Errors io.Writer
}

// Fetcher is the part of the Yahoo client needed by the pipeline.
type Fetcher interface {
	QuoteSummary(context.Context, string, []yfgo.QuoteSummaryModule) (any, error)
}

type ExecuteOptions struct {
	Columns     []string
	Filter      filter.Filter
	Color       bool
	PrettyJSON  bool
	MaxColWidth int
	TermWidth   int
	// Sorting
	SortBy   string
	SortDesc bool
}

func (r *Runner) Execute(ctx context.Context, spec any, opts ExecuteOptions) error {
	lists, err := r.Source.Load(ctx, spec)
	if err != nil {
		return err
	}

	// Apply filter by list name
	var filt filter.Filter = filter.Always(true)
	if opts.Filter != nil {
		filt = opts.Filter
	}
	filtered := make([]types.Watchlist, 0, len(lists))
	for _, l := range lists {
		if filt.Match(l.Name) {
			filtered = append(filtered, l)
		}
	}
	lists = filtered

	// Compute columns per list, honoring explicit and overrides
	for i, l := range lists {
		var cols []string
		if len(opts.Columns) > 0 {
			cols = columns.Compute(opts.Columns, l.Items)
		} else {
			cols = columns.Compute(l.Columns, l.Items)
		}
		lists[i].Columns = cols
	}
	if r.Fetcher != nil {
		// Keep a small bounded number of requests in flight. Each item owns its
		// result, so failures do not affect other symbols or the process exit.
		var wg sync.WaitGroup
		sem := make(chan struct{}, 8)
		for li := range lists {
			needed := append([]string(nil), lists[li].Columns...)
			if strings.TrimSpace(opts.SortBy) != "" {
				needed = append(needed, opts.SortBy)
			}
			mods := columns.RequiredModules(needed)
			if len(mods) == 0 {
				continue
			}
			for ii := range lists[li].Items {
				item := &lists[li].Items[ii]
				if strings.TrimSpace(item.Sym) == "" {
					continue
				}
				wg.Add(1)
				sem <- struct{}{}
				go func(item *types.Item, mods []yfgo.QuoteSummaryModule) {
					defer wg.Done()
					defer func() { <-sem }()
					raw, err := r.Fetcher.QuoteSummary(ctx, item.Sym, mods)
					if err != nil {
						message := strings.TrimSpace(strings.SplitN(err.Error(), "\n", 2)[0])
						if chars := []rune(message); len(chars) > 200 {
							message = string(chars[:200])
						}
						item.Error = message
						return
					}
					item.Raw = columns.RawToMap(raw)
				}(item, mods)
			}
		}
		wg.Wait()
	}

	if err := r.Renderer.Render(r.Writer, lists, render.RenderOptions{
		Columns:     opts.Columns,
		Color:       opts.Color,
		PrettyJSON:  opts.PrettyJSON,
		MaxColWidth: opts.MaxColWidth,
		TermWidth:   opts.TermWidth,
		SortBy:      opts.SortBy,
		SortDesc:    opts.SortDesc,
	}); err != nil {
		return err
	}
	r.reportFetchErrors(lists)
	return nil
}

// reportFetchErrors writes each failed symbol once, in list order.
func (r *Runner) reportFetchErrors(lists []types.Watchlist) {
	if r.Errors == nil {
		return
	}
	seen := map[string]bool{}
	for _, l := range lists {
		for _, it := range l.Items {
			if it.Error == "" || seen[it.Sym] {
				continue
			}
			seen[it.Sym] = true
			fmt.Fprintf(r.Errors, "wl: %s: %s\n", render.TermSafe(it.Sym), render.TermSafe(it.Error))
		}
	}
}
