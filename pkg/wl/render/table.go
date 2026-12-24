package render

import (
	"fmt"
	"io"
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
			it       types.Item
			raw      map[string]any
			dispSort string
			numSort  float64
			hasNum   bool
			missing  bool
		}

		rows := make([]rowData, 0, len(list.Items))
		for _, it := range list.Items {
			m := it.Raw
			rd := rowData{it: it, raw: m}
			if strings.TrimSpace(opts.SortBy) != "" {
				rd.dispSort, rd.numSort, rd.hasNum, rd.missing = computeSortKey(opts.SortBy, it, m)
			}
			rows = append(rows, rd)
		}

		// Sort if requested
		if strings.TrimSpace(opts.SortBy) != "" {
			sort.SliceStable(rows, func(i, j int) bool {
				a, b := rows[i], rows[j]
				// Missing values sort last
				if a.missing && b.missing {
					return false
				}
				if a.missing {
					return false
				}
				if b.missing {
					return true
				}
				// Numeric compare when both numeric
				if a.hasNum && b.hasNum {
					if opts.SortDesc {
						if a.numSort == b.numSort {
							return strings.Compare(a.dispSort, b.dispSort) > 0
						}
						return a.numSort > b.numSort
					}
					if a.numSort == b.numSort {
						return strings.Compare(a.dispSort, b.dispSort) < 0
					}
					return a.numSort < b.numSort
				}
				// Fallback to case-insensitive lexicographic compare
				ad, bd := strings.ToLower(a.dispSort), strings.ToLower(b.dispSort)
				if opts.SortDesc {
					if ad == bd {
						return a.dispSort > b.dispSort
					}
					return ad > bd
				}
				if ad == bd {
					return a.dispSort < b.dispSort
				}
				return ad < bd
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

		// Column configs: wrap text to MaxColWidth (default 40), no truncation.
		maxWidth := opts.MaxColWidth
		if maxWidth <= 0 {
			maxWidth = 40
		}
		cfgs := make([]table.ColumnConfig, 0, len(cols))
		for i := range cols {
			cfg := table.ColumnConfig{Number: i + 1, WidthMax: maxWidth}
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

// computeSortKey derives display string and best-effort numeric value for sorting.
// It handles known YF-backed columns (preferring raw values), YAML custom fields,
// formatted strings (currency, K/M/B/T), and percentages like chg%.
func computeSortKey(col string, it types.Item, m map[string]any) (disp string, num float64, hasNum bool, missing bool) {
	key := col
	if k, ok := columns.Canonical(col); ok {
		key = k
	}
	// Display value using render to ensure consistent fallback behavior
	disp = renderFromRaw(key, it, m)
	d := strings.TrimSpace(disp)
	if d == "" {
		return disp, 0, false, true
	}

	// Try to extract numeric raw for known keys
	// Special-case chg%
	if key == "chg%" {
		if v, ok := columns.Extract(m, "price.regularMarketChangePercent.raw"); ok {
			if f, err := parseFloatStrict(v); err == nil {
				return disp, f, true, false
			}
		}
	}
	// If key has a registered def with a .fmt path, try .raw first
	if def, ok := columns.GetDef(key); ok && strings.Contains(def.Path, ".fmt") {
		rawPath := strings.Replace(def.Path, ".fmt", ".raw", 1)
		if v, ok := columns.Extract(m, rawPath); ok {
			if f, err := parseFloatStrict(v); err == nil {
				return disp, f, true, false
			}
		}
	}

	// Fallback: parse formatted text (currency, percent, K/M/B/T)
	if f, ok := parseFormattedNumber(d); ok {
		return disp, f, true, false
	}

	// YAML custom fields may be numeric; try to parse directly from item.Fields case-insensitively
	if it.Fields != nil {
		lkey := strings.ToLower(key)
		for fk, fv := range it.Fields {
			if strings.ToLower(fk) == lkey {
				s := strings.TrimSpace(fmt.Sprint(fv))
				if s != "" {
					if f, err := parseFloatStrict(s); err == nil {
						return disp, f, true, false
					}
					if f, ok := parseFormattedNumber(s); ok {
						return disp, f, true, false
					}
				}
				break
			}
		}
	}

	// Not numeric; use display string for lexicographic sort
	return disp, 0, false, false
}

// parseFloatStrict tries to parse a plain float string.
func parseFloatStrict(s string) (float64, error) {
	return strconv.ParseFloat(strings.TrimSpace(s), 64)
}

// parseFormattedNumber parses values like "$1,234.56", "1.2B", "-3.4%", "(5.6)", etc.
func parseFormattedNumber(s string) (float64, bool) {
	if s == "" {
		return 0, false
	}
	t := strings.TrimSpace(s)
	// Handle parentheses for negatives
	neg := false
	if strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")") {
		neg = true
		t = strings.TrimSpace(t[1 : len(t)-1])
	}
	// Strip currency symbols and spaces
	// Keep digits, signs, dot, percent, and K/M/B/T suffixes
	cleaned := make([]rune, 0, len(t))
	for _, r := range t {
		if (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '+' || r == '%' || r == 'K' || r == 'M' || r == 'B' || r == 'T' || r == 'k' || r == 'm' || r == 'b' || r == 't' {
			cleaned = append(cleaned, r)
		}
	}
	u := string(cleaned)
	if u == "" {
		return 0, false
	}
	// Percent
	isPct := strings.HasSuffix(u, "%")
	if isPct {
		u = strings.TrimSuffix(u, "%")
	}
	// Suffix multiplier
	mult := 1.0
	if len(u) > 0 {
		last := u[len(u)-1]
		switch last {
		case 'K', 'k':
			mult = 1e3
			u = u[:len(u)-1]
		case 'M', 'm':
			mult = 1e6
			u = u[:len(u)-1]
		case 'B', 'b':
			mult = 1e9
			u = u[:len(u)-1]
		case 'T', 't':
			mult = 1e12
			u = u[:len(u)-1]
		}
	}
	f, err := strconv.ParseFloat(u, 64)
	if err != nil {
		return 0, false
	}
	if neg {
		f = -f
	}
	if isPct {
		// Keep as percentage value (e.g., 5.3% => 5.3)
		// Do not convert to fraction; sorting by displayed percent is expected
	}
	return f * mult, true
}
