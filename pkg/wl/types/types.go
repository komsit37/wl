package types

// Watchlist represents a named list with optional explicit column order.
type Watchlist struct {
	Name    string
	File    string
	Group   []string
	Columns []string
	Items   []Item
}

// Item represents a symbol entry and arbitrary fields.
// Fields may be used to store precomputed values for rendering.
type Item struct {
	Sym    string
	Name   string
	Fields map[string]any
	Raw    map[string]any
	Error  string
}
