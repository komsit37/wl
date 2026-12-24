package render

import (
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
	"github.com/mattn/go-runewidth"

	"github.com/komsit37/wl/pkg/wl/columns"
	"github.com/komsit37/wl/pkg/wl/types"
)

type TableRenderer struct{}

func NewTableRenderer() *TableRenderer { return &TableRenderer{} }

func (r *TableRenderer) Render(w io.Writer, lists []types.Watchlist, opts RenderOptions) error {
	if len(lists) == 0 {
		return nil
	}
	const columnGap = 4
	gapStr := strings.Repeat(" ", columnGap)
	multi := len(lists) > 1
	type renderedBlock struct {
		lines []string
		width int
	}
	blocks := make([]renderedBlock, 0, len(lists))
	maxBlockWidth := 0

	for _, list := range lists {
		cols := list.Columns

		var nameLine string
		if multi && strings.TrimSpace(list.Name) != "" {
			nameLine = TermSafe(strings.ToUpper(list.Name))
			if opts.Color {
				nameLine = text.Bold.Sprint(nameLine)
			}
		}

		// Same layout with or without color; --no-color drops every ANSI code.
		style := table.StyleColoredDark
		if !opts.Color {
			style.Color = table.ColorOptions{}
		}
		tw := table.NewWriter()
		tw.SetStyle(style)
		tw.Style().Options.DrawBorder = false
		tw.Style().Options.SeparateRows = false
		tw.Style().Options.SeparateColumns = false

		// Column header row
		hdr := make(table.Row, len(cols))
		for i, c := range cols {
			hdr[i] = TermSafe(strings.ToUpper(c))
		}
		tw.AppendHeader(hdr)

		// We'll compute dynamic per-column alignment after gathering row values.
		// Then we set the ColumnConfigs before appending rows.

		// Compute sort keys from data supplied by the pipeline.
		type rowData struct {
			it      types.Item
			raw     map[string]any
			sortKey sortKey
		}

		rows := make([]rowData, 0, len(list.Items))
		for _, it := range list.Items {
			m := it.Raw
			rd := rowData{it: it, raw: m}
			if strings.TrimSpace(opts.SortBy) != "" {
				rd.sortKey = computeSortKey(opts.SortBy, it, m)
			}
			rows = append(rows, rd)
		}

		// Sort if requested
		if strings.TrimSpace(opts.SortBy) != "" {
			sort.SliceStable(rows, func(i, j int) bool {
				return sortLess(rows[i].sortKey, rows[j].sortKey, opts.SortDesc)
			})
		}

		// Build matrix of row cells and track numeric vs text for dynamic alignment.
		// We'll decide to right-align a column if its displayed non-empty values
		// are predominantly numeric-like (numbers, percents, K/M/B/T).
		type colStat struct{ nums, texts int }
		stats := make([]colStat, len(cols))
		cells := make([][]string, len(rows))
		for ri, rdata := range rows {
			it, m := rdata.it, rdata.raw
			line := make([]string, len(cols))
			for ci, c := range cols {
				key := c
				if k, ok := columns.Canonical(c); ok {
					key = k
				}
				// If column has a custom renderer, use it; else default renderFromRaw.
				var val string
				if def, ok := columns.GetDef(key); ok && def.Render != nil {
					ctx := columns.CellContext{Key: key, Item: it, Raw: m}
					val = strings.TrimSpace(def.Render(ctx))
				} else {
					val = strings.TrimSpace(renderFromRaw(key, it, m))
				}
				val = TermSafe(val)
				line[ci] = val
				if val != "" {
					if _, ok := parseFormattedNumber(val); ok {
						stats[ci].nums++
					} else {
						stats[ci].texts++
					}
				}
			}
			cells[ri] = line
		}

		// Column configs: wrap text at word boundaries to MaxColWidth (default 40), no truncation.
		maxWidth := opts.MaxColWidth
		if maxWidth <= 0 {
			maxWidth = 40
		}
		cfgs := make([]table.ColumnConfig, 0, len(cols))
		for i := range cols {
			cfg := table.ColumnConfig{Number: i + 1, WidthMax: maxWidth, WidthMaxEnforcer: wrapSoftLines}
			// Respect explicit per-column alignment if provided in ColumnDef
			if def, ok := columns.GetDef(cols[i]); ok {
				switch def.Align {
				case columns.AlignLeft:
					cfg.Align = text.AlignLeft
					cfg.AlignHeader = text.AlignLeft
				case columns.AlignCenter:
					cfg.Align = text.AlignCenter
					cfg.AlignHeader = text.AlignCenter
				case columns.AlignRight:
					cfg.Align = text.AlignRight
					cfg.AlignHeader = text.AlignRight
				}
			} else {
				// Attempt canonical lookup then
				if k, ok := columns.Canonical(cols[i]); ok {
					if def, ok := columns.GetDef(k); ok {
						switch def.Align {
						case columns.AlignLeft:
							cfg.Align = text.AlignLeft
							cfg.AlignHeader = text.AlignLeft
						case columns.AlignCenter:
							cfg.Align = text.AlignCenter
							cfg.AlignHeader = text.AlignCenter
						case columns.AlignRight:
							cfg.Align = text.AlignRight
							cfg.AlignHeader = text.AlignRight
						}
					}
				}
			}
			// If no explicit align set, decide alignment: right-align if numerics dominate among non-empty cells.
			if cfg.Align == text.AlignDefault {
				if stats[i].nums > 0 && stats[i].nums >= stats[i].texts {
					cfg.Align = text.AlignRight
					cfg.AlignHeader = text.AlignRight
				}
			}
			cfgs = append(cfgs, cfg)
		}
		if len(cfgs) > 0 {
			tw.SetColumnConfigs(cfgs)
		}

		// Render rows, applying color where applicable.
		for ri, rdata := range rows {
			m := rdata.raw
			row := make(table.Row, len(cols))
			for ci, c := range cols {
				key := c
				if k, ok := columns.Canonical(c); ok {
					key = k
				}
				val := cells[ri][ci]
				cell := any(val)
				// Apply per-column Style if defined
				if opts.Color {
					if def, ok := columns.GetDef(key); ok && def.Style != nil {
						var numPtr *float64
						if f, ok := parseFormattedNumber(val); ok {
							numPtr = &f
						}
						ctx := columns.CellContext{Key: key, Item: rdata.it, Raw: m, Display: val, Numeric: numPtr}
						st := def.Style(ctx)
						if styled := styleWithTextColors(val, st); styled != nil {
							cell = styled
						}
					}
				}
				row[ci] = cell
			}
			tw.AppendRow(row)
		}

		rendered := strings.TrimRight(tw.Render(), "\n")
		lines := make([]string, 0, len(cols)+len(rows)+1)
		if nameLine != "" {
			lines = append(lines, nameLine)
		}
		if rendered != "" {
			lines = append(lines, strings.Split(rendered, "\n")...)
		}
		blockWidth := 0
		for _, line := range lines {
			if w := visibleWidth(line); w > blockWidth {
				blockWidth = w
			}
		}
		blocks = append(blocks, renderedBlock{lines: lines, width: blockWidth})
		if blockWidth > maxBlockWidth {
			maxBlockWidth = blockWidth
		}
	}

	columnCount := 1
	if opts.TermWidth > 0 && maxBlockWidth > 0 && len(blocks) > 1 {
		if opts.TermWidth > maxBlockWidth*3 {
			columnCount = 3
		} else if opts.TermWidth > maxBlockWidth*2 {
			columnCount = 2
		}
		for columnCount > 1 {
			required := columnCount*maxBlockWidth + (columnCount-1)*columnGap
			if required <= opts.TermWidth {
				break
			}
			columnCount--
		}
	}

	if columnCount == 1 {
		for i, block := range blocks {
			for _, line := range block.lines {
				fmt.Fprintln(w, line)
			}
			if i < len(blocks)-1 {
				fmt.Fprintln(w)
			}
		}
		return nil
	}

	for i := 0; i < len(blocks); i += columnCount {
		end := i + columnCount
		if end > len(blocks) {
			end = len(blocks)
		}
		group := blocks[i:end]
		height := 0
		for _, block := range group {
			if len(block.lines) > height {
				height = len(block.lines)
			}
		}
		for rowIdx := 0; rowIdx < height; rowIdx++ {
			parts := make([]string, len(group))
			for ci, block := range group {
				var line string
				if rowIdx < len(block.lines) {
					line = block.lines[rowIdx]
				}
				padding := block.width - visibleWidth(line)
				if padding > 0 {
					line += strings.Repeat(" ", padding)
				}
				parts[ci] = line
			}
			fmt.Fprintln(w, strings.Join(parts, gapStr))
		}
		if end < len(blocks) {
			fmt.Fprintln(w)
		}
	}
	return nil
}

// wrapSoftLines wraps each line of a cell at word boundaries. go-pretty's
// WrapSoft alone joins the lines of a paragraph it has to wrap, which would
// merge the lines of a multi-line YAML note or Yahoo summary.
func wrapSoftLines(s string, maxLen int) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = text.WrapSoft(line, maxLen)
	}
	return strings.Join(lines, "\n")
}

var ansiColorRx = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// TermSafe makes text from YAML files or Yahoo responses safe to print on a
// terminal: control characters (ESC, BEL, CR, C1 controls...) could otherwise
// move the cursor, clear the screen or set the window title. Newlines stay,
// so multi-line cells still wrap; tabs become spaces.
func TermSafe(s string) string {
	if strings.IndexFunc(s, isUnsafeControl) < 0 {
		return s
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case r == '\r':
			return -1 // CRLF line ends: keep the \n only
		case isUnsafeControl(r):
			return '\uFFFD'
		}
		return r
	}, s)
}

func isUnsafeControl(r rune) bool { return r != '\n' && unicode.IsControl(r) }

func visibleWidth(s string) int {
	if s == "" {
		return 0
	}
	clean := ansiColorRx.ReplaceAllString(s, "")
	return runewidth.StringWidth(clean)
}

// styleWithTextColors maps columns.CellStyle to go-pretty text.Colors and returns a formatted Sprintf wrapper.
func styleWithTextColors(val string, st columns.CellStyle) any {
	var colors []text.Color
	switch st.FgColor {
	case columns.ColorRed:
		colors = append(colors, text.FgRed)
	case columns.ColorGreen:
		colors = append(colors, text.FgGreen)
	case columns.ColorYellow:
		colors = append(colors, text.FgYellow)
	case columns.ColorBlue:
		colors = append(colors, text.FgBlue)
	case columns.ColorMagenta:
		colors = append(colors, text.FgMagenta)
	case columns.ColorCyan:
		colors = append(colors, text.FgCyan)
	}
	switch st.BgColor {
	case columns.ColorRed:
		colors = append(colors, text.BgRed)
	case columns.ColorGreen:
		colors = append(colors, text.BgGreen)
	case columns.ColorYellow:
		colors = append(colors, text.BgYellow)
	case columns.ColorBlue:
		colors = append(colors, text.BgBlue)
	case columns.ColorMagenta:
		colors = append(colors, text.BgMagenta)
	case columns.ColorCyan:
		colors = append(colors, text.BgCyan)
	}
	if len(colors) == 0 {
		return nil
	}
	return text.Colors(colors).Sprintf("%v", val)
}

// renderFromRaw extracts a value for a canonical key from raw map, with fallbacks.
func renderFromRaw(key string, it types.Item, m map[string]any) string {
	if def, ok := columns.GetDef(key); ok && def.Render != nil {
		ctx := columns.CellContext{Key: key, Item: it, Raw: m}
		return def.Render(ctx)
	}
	switch key {
	case "sym":
		return it.Sym
	case "name":
		if it.Name != "" {
			return it.Name
		}
		if v, ok := columns.Extract(m, "price.shortName|price.longName"); ok {
			return v
		}
		return ""
	default:
		// 1) Built-in/YF-backed columns via registered path
		if def, ok := columns.GetDef(key); ok && strings.TrimSpace(def.Path) != "" {
			if v, ok := columns.Extract(m, def.Path); ok {
				return v
			}
		}
		// 2) Custom YAML fields: fall back to item fields (case-insensitive)
		if it.Fields != nil {
			if v, ok := it.Fields[key]; ok && v != nil {
				return strings.TrimSpace(fmt.Sprint(v))
			}
			lk := strings.ToLower(key)
			for k, v := range it.Fields {
				if strings.ToLower(k) == lk && v != nil {
					return strings.TrimSpace(fmt.Sprint(v))
				}
			}
		}
		return ""
	}
}

// sortKey is a row's value for --sort: numbers compare numerically, text
// case-insensitively, and the classes never mix (see sortLess).
type sortKey struct {
	disp    string
	num     float64
	hasNum  bool
	missing bool
}

// sortLess orders numbers first, then text, then missing values; --desc
// reverses the order within numbers and within text only. Keeping the classes
// apart keeps the order transitive when a column mixes numbers and text.
func sortLess(a, b sortKey, desc bool) bool {
	class := func(k sortKey) int {
		switch {
		case k.missing:
			return 2
		case k.hasNum:
			return 0
		}
		return 1
	}
	if ca, cb := class(a), class(b); ca != cb {
		return ca < cb
	}
	if a.missing {
		return false
	}
	if desc {
		a, b = b, a
	}
	if a.hasNum {
		if a.num != b.num {
			return a.num < b.num
		}
		return a.disp < b.disp
	}
	if al, bl := strings.ToLower(a.disp), strings.ToLower(b.disp); al != bl {
		return al < bl
	}
	return a.disp < b.disp
}

// computeSortKey derives the display string and best-effort numeric value for sorting.
// It handles known YF-backed columns (preferring raw values), YAML custom fields,
// formatted strings (currency, K/M/B/T), and percentages like chg%.
func computeSortKey(col string, it types.Item, m map[string]any) sortKey {
	key := col
	if k, ok := columns.Canonical(col); ok {
		key = k
	}
	// Display value using render to ensure consistent fallback behavior
	disp := renderFromRaw(key, it, m)
	d := strings.TrimSpace(disp)
	if d == "" {
		return sortKey{disp: disp, missing: true}
	}
	// A registered Yahoo column sorts on its raw value: every ".fmt" fallback
	// path maps to its ".raw" twin.
	if def, ok := columns.GetDef(key); ok && strings.Contains(def.Path, ".fmt") {
		if v, ok := columns.Extract(m, strings.ReplaceAll(def.Path, ".fmt", ".raw")); ok {
			if f, err := parseFloatStrict(v); err == nil {
				return sortKey{disp: disp, num: f, hasNum: true}
			}
		}
	}
	// Formatted text (currency, percent, K/M/B/T), including YAML fields.
	if f, ok := parseFormattedNumber(d); ok {
		return sortKey{disp: disp, num: f, hasNum: true}
	}
	return sortKey{disp: disp}
}

// parseFloatStrict tries to parse a plain float string.
func parseFloatStrict(s string) (float64, error) {
	return strconv.ParseFloat(strings.TrimSpace(s), 64)
}

// formattedNumberRx matches a whole cell that is one number as Yahoo or a
// YAML file formats it: optional "~", sign and currency ("$", "¥", "￥", "€",
// "£", "A$", "US$"), digits with optional thousands commas and decimals, an
// optional multiplier (K/M/B/T, bn, mn) and an optional unit (%, x, 円, €).
// Examples: "$1,234.56", "1.2B", "-3.4%", "4.37k", "12.5x", "1,850円", "~1.2bn".
var formattedNumberRx = regexp.MustCompile(`^~?([+-])?(?:[A-Z]{0,2}[$]|[¥￥€£])?([+-])?((?:\d{1,3}(?:,\d{3})+|\d+)(?:\.\d+)?|\.\d+)(bn|mn|[KMBTkmbt])?(?:%|x|円|€)?$`)

// parseFormattedNumber parses a cell that is a single formatted number, such
// as "$1,234.56", "1.2B", "-3.4%", "12.5x" or "(5.6)". Text that merely contains digits
// ("up 12%", "Sony 2025", a date) is not a number. Percent values stay in
// percent units (5.3% => 5.3).
func parseFormattedNumber(s string) (float64, bool) {
	t := strings.Join(strings.Fields(s), "")
	neg := false
	if strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")") {
		neg = true
		t = t[1 : len(t)-1]
	}
	// Plain Go float text, e.g. a large YAML number printed as "1.5e+07".
	if f, err := strconv.ParseFloat(t, 64); err == nil && strings.ContainsAny(t, "0123456789") && !math.IsInf(f, 0) && !math.IsNaN(f) {
		if neg {
			f = -f
		}
		return f, true
	}
	g := formattedNumberRx.FindStringSubmatch(t)
	if g == nil {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(g[3], ",", ""), 64)
	if err != nil {
		return 0, false
	}
	if g[1] == "-" || g[2] == "-" {
		neg = !neg
	}
	switch g[4] {
	case "K", "k":
		f *= 1e3
	case "M", "m", "mn":
		f *= 1e6
	case "B", "b", "bn":
		f *= 1e9
	case "T", "t":
		f *= 1e12
	}
	if neg {
		f = -f
	}
	return f, true
}
