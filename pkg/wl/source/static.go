package source

import (
	"context"

	"github.com/komsit37/wl/pkg/wl/types"
)

// StaticSource supplies lists created from command-line symbols.
type StaticSource []types.Watchlist

func (s StaticSource) Load(context.Context, any) ([]types.Watchlist, error) {
	return []types.Watchlist(s), nil
}
