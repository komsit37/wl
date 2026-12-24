package columns

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	yfgo "github.com/komsit37/yf-go"

	"github.com/komsit37/wl/pkg/wl/types"
)

// ColumnDef describes a column mapping to a Yahoo module and JSON path.
type ColumnDef struct {
	Key     string
	Aliases []string
	Module  yfgo.QuoteSummaryModule
	Path    string // dot path with '|' fallbacks, terminal len() for arrays

	// Styling/formatting hooks
	Align  Align                           // explicit align; if AlignAuto, renderer may apply heuristics
	Render func(ctx CellContext) string    // custom renderer; if nil, use Path/YAML fallback
	Style  func(ctx CellContext) CellStyle // dynamic per-cell style; if nil, no styling
}

var (
	defsByKey  = map[string]ColumnDef{}
	aliasToKey = map[string]string{}
)

// Align is a renderer-agnostic alignment enum.
type Align int

const (
	AlignAuto Align = iota
	AlignLeft
	AlignCenter
	AlignRight
)

// Color is a minimal terminal color enum for foreground/background.
type Color int

const (
	ColorNone Color = iota
	ColorRed
	ColorGreen
	ColorYellow
	ColorBlue
	ColorMagenta
	ColorCyan
)

// CellStyle describes how to style a cell.
type CellStyle struct {
	FgColor Color
	BgColor Color
	Bold    bool
	Faint   bool
}

// CellContext gives render/style funcs access to the row/cell data.
type CellContext struct {
	Key     string         // canonical key
	Item    types.Item     // YAML item
	Raw     map[string]any // Yahoo raw map (Extract-able)
	Display string         // display string computed so far (may be empty)
	RawPath string         // raw path related to Path (e.g., .fmt -> .raw)
	Numeric *float64       // parsed numeric if available
}

// RegisterDef registers a column definition and its aliases.
func RegisterDef(def ColumnDef) {
	k := strings.ToLower(def.Key)
	defsByKey[k] = def
	aliasToKey[k] = k
	for _, a := range def.Aliases {
		a = strings.ToLower(strings.TrimSpace(a))
		if a != "" {
			aliasToKey[a] = k
		}
	}
}

// Canonical resolves a provided name to its canonical key.
func Canonical(col string) (string, bool) {
	lc := strings.ToLower(strings.TrimSpace(col))
	if lc == "" {
		return "", false
	}
	if k, ok := aliasToKey[lc]; ok {
		return k, true
	}
	return lc, false
}

// AvailableByModule returns canonical columns grouped by module name.
func AvailableByModule() map[string][]string {
	groups := map[string][]string{}
	for k, def := range defsByKey {
		grp := string(def.Module)
		if grp == "" {
			grp = "base"
		}
		groups[grp] = append(groups[grp], k)
	}
	for grp := range groups {
		sort.Strings(groups[grp])
	}
	return groups
}

// registerMeta defines all built-in columns in one place.
func registerMeta() {
	// Base
	RegisterDef(ColumnDef{Key: "sym", Align: AlignLeft})
	RegisterDef(ColumnDef{Key: "name", Module: yfgo.ModulePrice, Path: "price.shortName|price.longName", Align: AlignLeft})

	// Price
	RegisterDef(ColumnDef{Key: "price", Module: yfgo.ModulePrice, Path: "price.regularMarketPrice.fmt",
		Style: ColorBySign("price.regularMarketChangePercent.raw"),
	})
	RegisterDef(ColumnDef{Key: "chg%", Module: yfgo.ModulePrice, Path: "price.regularMarketChangePercent.fmt",
		Style: ColorBySign("price.regularMarketChangePercent.raw"),
	})

	// AssetProfile
	RegisterDef(ColumnDef{Key: "sector", Module: yfgo.ModuleAssetProfile, Path: "assetProfile.sector"})
	RegisterDef(ColumnDef{Key: "industry", Module: yfgo.ModuleAssetProfile, Path: "assetProfile.industry"})
	RegisterDef(ColumnDef{Key: "employees", Module: yfgo.ModuleAssetProfile, Path: "assetProfile.fullTimeEmployees"})
	RegisterDef(ColumnDef{Key: "website", Module: yfgo.ModuleAssetProfile, Path: "assetProfile.website"})
	RegisterDef(ColumnDef{Key: "ir", Module: yfgo.ModuleAssetProfile, Path: "assetProfile.irWebsite"})
	RegisterDef(ColumnDef{Key: "officers_count", Module: yfgo.ModuleAssetProfile, Path: "assetProfile.companyOfficers.len()"})
	RegisterDef(ColumnDef{Key: "avg_officer_age", Module: yfgo.ModuleAssetProfile, Render: renderAvgOfficerAge}) // derived
	RegisterDef(ColumnDef{Key: "business_summary", Module: yfgo.ModuleAssetProfile, Path: "assetProfile.longBusinessSummary"})
	RegisterDef(ColumnDef{Key: "hq", Module: yfgo.ModuleAssetProfile, Render: renderHQ})   // derived
	RegisterDef(ColumnDef{Key: "ceo", Module: yfgo.ModuleAssetProfile, Render: renderCEO}) // derived
	RegisterDef(ColumnDef{Key: "address1", Module: yfgo.ModuleAssetProfile, Path: "assetProfile.address1"})
	RegisterDef(ColumnDef{Key: "city", Module: yfgo.ModuleAssetProfile, Path: "assetProfile.city"})
	RegisterDef(ColumnDef{Key: "zip", Module: yfgo.ModuleAssetProfile, Path: "assetProfile.zip"})
	RegisterDef(ColumnDef{Key: "country", Module: yfgo.ModuleAssetProfile, Path: "assetProfile.country"})
	RegisterDef(ColumnDef{Key: "phone", Module: yfgo.ModuleAssetProfile, Path: "assetProfile.phone"})

	// FinancialData
	RegisterDef(ColumnDef{Key: "cr", Module: yfgo.ModuleFinancialData, Path: "financialData.currentRatio.fmt"})
	RegisterDef(ColumnDef{Key: "qr", Module: yfgo.ModuleFinancialData, Path: "financialData.quickRatio.fmt"})
	RegisterDef(ColumnDef{Key: "de%", Module: yfgo.ModuleFinancialData, Path: "financialData.debtToEquity.fmt"})
	RegisterDef(ColumnDef{Key: "roa%", Module: yfgo.ModuleFinancialData, Path: "financialData.returnOnAssets.fmt"})
	RegisterDef(ColumnDef{Key: "roe%", Module: yfgo.ModuleFinancialData, Path: "financialData.returnOnEquity.fmt"})
	RegisterDef(ColumnDef{Key: "pm%", Module: yfgo.ModuleFinancialData, Path: "financialData.profitMargins.fmt"})
	RegisterDef(ColumnDef{Key: "om%", Module: yfgo.ModuleFinancialData, Path: "financialData.operatingMargins.fmt"})
	RegisterDef(ColumnDef{Key: "gm%", Module: yfgo.ModuleFinancialData, Path: "financialData.grossMargins.fmt"})
	RegisterDef(ColumnDef{Key: "rev_g%", Module: yfgo.ModuleFinancialData, Path: "financialData.revenueGrowth.fmt",
		Style: ColorBySign("financialData.revenueGrowth.raw"),
	})
	RegisterDef(ColumnDef{Key: "earn_g%", Module: yfgo.ModuleFinancialData, Path: "financialData.earningsGrowth.fmt",
		Style: ColorBySign("financialData.earningsGrowth.raw"),
	})
	RegisterDef(ColumnDef{Key: "rev_ps", Module: yfgo.ModuleFinancialData, Path: "financialData.revenuePerShare.fmt"})
	RegisterDef(ColumnDef{Key: "cash", Module: yfgo.ModuleFinancialData, Path: "financialData.totalCash.fmt"})
	RegisterDef(ColumnDef{Key: "debt", Module: yfgo.ModuleFinancialData, Path: "financialData.totalDebt.fmt"})
	RegisterDef(ColumnDef{Key: "fcf", Module: yfgo.ModuleFinancialData, Path: "financialData.freeCashflow.fmt",
		Style: ColorBySign("financialData.freeCashflow.raw"),
	})
	RegisterDef(ColumnDef{Key: "ocf", Module: yfgo.ModuleFinancialData, Path: "financialData.operatingCashflow.fmt",
		Style: ColorBySign("financialData.operatingCashflow.raw"),
	})
	RegisterDef(ColumnDef{Key: "tgt_mean", Module: yfgo.ModuleFinancialData, Path: "financialData.targetMeanPrice.fmt"})
	RegisterDef(ColumnDef{Key: "reco", Module: yfgo.ModuleFinancialData, Path: "financialData.recommendationKey"})
	RegisterDef(ColumnDef{Key: "analysts", Module: yfgo.ModuleFinancialData, Path: "financialData.numberOfAnalystOpinions.raw"})

	// SummaryDetail
	RegisterDef(ColumnDef{Key: "mktcap", Aliases: []string{"marketcap", "MarketCap", "market_cap"}, Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.marketCap.fmt|price.marketCap.fmt"})
	RegisterDef(ColumnDef{Key: "beta", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.beta.fmt"})
	RegisterDef(ColumnDef{Key: "div_yield%", Aliases: []string{"div%"}, Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.dividendYield.fmt"})
	RegisterDef(ColumnDef{Key: "div_rate", Aliases: []string{"div"}, Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.dividendRate.fmt"})
	RegisterDef(ColumnDef{Key: "payout%", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.payoutRatio.fmt"})
	RegisterDef(ColumnDef{Key: "pe_ttm", Aliases: []string{"pe"}, Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.trailingPE.fmt"})
	RegisterDef(ColumnDef{Key: "pe_fwd", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.forwardPE.fmt"})
	RegisterDef(ColumnDef{Key: "ps_ttm", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.priceToSalesTrailing12Months.fmt"})
	RegisterDef(ColumnDef{Key: "avg_vol", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.averageVolume.fmt|summaryDetail.volume.fmt"})
	RegisterDef(ColumnDef{Key: "avg_vol10d", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.averageDailyVolume10Day.fmt|summaryDetail.averageVolume10days.fmt"})
	RegisterDef(ColumnDef{Key: "vol", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.regularMarketVolume.fmt|summaryDetail.volume.fmt"})
	RegisterDef(ColumnDef{Key: "open", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.open.fmt"})
	RegisterDef(ColumnDef{Key: "prev_close", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.previousClose.fmt"})
	RegisterDef(ColumnDef{Key: "50d_avg", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.fiftyDayAverage.fmt"})
	RegisterDef(ColumnDef{Key: "200d_avg", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.twoHundredDayAverage.fmt"})
	RegisterDef(ColumnDef{Key: "day_high", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.dayHigh.fmt"})
	RegisterDef(ColumnDef{Key: "day_low", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.dayLow.fmt"})
	RegisterDef(ColumnDef{Key: "52w_high", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.fiftyTwoWeekHigh.fmt"})
	RegisterDef(ColumnDef{Key: "52w_low", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.fiftyTwoWeekLow.fmt"})
	RegisterDef(ColumnDef{Key: "ath", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.allTimeHigh.fmt"})
	RegisterDef(ColumnDef{Key: "atl", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.allTimeLow.fmt"})
	RegisterDef(ColumnDef{Key: "ex_div", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.exDividendDate.fmt"})
	RegisterDef(ColumnDef{Key: "5y_avg_div_yield", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.fiveYearAvgDividendYield.fmt"})
	RegisterDef(ColumnDef{Key: "ccy", Module: yfgo.ModuleSummaryDetail, Path: "summaryDetail.currency|price.currency"}) // plain string, not a {raw,fmt} object
}

func init() {
	registerMeta()
	BuildDefaultSetsFromDefs()
}

// GetDef returns a column definition by canonical key.
func GetDef(key string) (ColumnDef, bool) {
	def, ok := defsByKey[key]
	return def, ok
}

// FormatFloat prints float with fixed decimals.
func FormatFloat(v float64, decimals int) string {
	return fmt.Sprintf("%."+strconv.Itoa(decimals)+"f", v)
}

// RawToMap converts yf-go raw to a map for path extraction.
func RawToMap(v any) map[string]any {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil
	}
	return m
}

// ColorBySign returns a Style func that colors by numeric sign using a raw JSON path.
// It prefers the raw value at rawPath; if unavailable, it uses ctx.Numeric when provided.
func ColorBySign(rawPath string) func(ctx CellContext) CellStyle {
	return func(ctx CellContext) CellStyle {
		if strings.TrimSpace(rawPath) != "" && ctx.Raw != nil {
			if v, ok := Extract(ctx.Raw, rawPath); ok {
				if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
					if f < 0 {
						return CellStyle{FgColor: ColorRed}
					} else if f > 0 {
						return CellStyle{FgColor: ColorGreen}
					}
				}
			}
		}
		if ctx.Numeric != nil {
			if *ctx.Numeric < 0 {
				return CellStyle{FgColor: ColorRed}
			} else if *ctx.Numeric > 0 {
				return CellStyle{FgColor: ColorGreen}
			}
		}
		return CellStyle{}
	}
}

// Extract gets a string for a dot path with fallbacks separated by '|'.
// Supports terminal len() to get array length.
func Extract(m map[string]any, path string) (string, bool) {
	if m == nil || strings.TrimSpace(path) == "" {
		return "", false
	}
	for _, alt := range strings.Split(path, "|") {
		alt = strings.TrimSpace(alt)
		if alt == "" {
			continue
		}
		if v, ok := walkOnce(m, alt); ok {
			switch t := v.(type) {
			case string:
				if strings.TrimSpace(t) != "" {
					return t, true
				}
			case json.Number:
				return t.String(), true
			default:
				return strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(stringify(t), "\""), "\"")), true
			}
		}
	}
	return "", false
}

// ExtractValue returns the original value at the first populated path.
func ExtractValue(m map[string]any, path string) (any, bool) {
	if m == nil {
		return nil, false
	}
	for _, alt := range strings.Split(path, "|") {
		v, ok := walkOnce(m, strings.TrimSpace(alt))
		if !ok || v == nil {
			continue
		}
		if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
			continue
		}
		return v, true
	}
	return nil, false
}

func stringify(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func walkOnce(m map[string]any, path string) (any, bool) {
	cur := any(m)
	parts := strings.Split(path, ".")
	for i, p := range parts {
		if p == "len()" {
			if arr, ok := cur.([]any); ok {
				return float64(len(arr)), true
			}
			return nil, false
		}
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		v, ok := mm[p]
		if !ok {
			return nil, false
		}
		if i == len(parts)-1 {
			return v, true
		}
		cur = v
	}
	return cur, true
}

// RequiredModules returns unique yf-go modules for the given columns.
func RequiredModules(cols []string) []yfgo.QuoteSummaryModule {
	set := map[yfgo.QuoteSummaryModule]struct{}{}
	for _, c := range cols {
		if k, ok := Canonical(c); ok {
			if def, ok := defsByKey[k]; ok {
				if def.Module != "" {
					set[def.Module] = struct{}{}
				}
			}
		}
	}
	order := []yfgo.QuoteSummaryModule{yfgo.ModulePrice, yfgo.ModuleAssetProfile, yfgo.ModuleFinancialData, yfgo.ModuleSummaryDetail}
	out := make([]yfgo.QuoteSummaryModule, 0, len(set))
	for _, o := range order {
		if _, ok := set[o]; ok {
			out = append(out, o)
		}
	}
	return out
}

// Compute determines final column order from explicit list or inferred from item fields.
func Compute(explicit []string, items []types.Item) []string {
	if len(explicit) > 0 {
		// Expand special token "yaml" into all custom YAML fields
		// present across items (case-insensitive, excluding sym/name).
		// Preserve the order of tokens, de-duplicating as we go.
		customSet := map[string]struct{}{}
		for _, it := range items {
			for k := range it.Fields {
				lk := strings.ToLower(k)
				if lk == "sym" || lk == "name" {
					continue
				}
				customSet[k] = struct{}{}
			}
		}
		// Build a stable, sorted list of custom keys
		customKeys := make([]string, 0, len(customSet))
		for k := range customSet {
			customKeys = append(customKeys, k)
		}
		sort.Strings(customKeys)

		seen := map[string]struct{}{}
		out := make([]string, 0, len(explicit)+len(customKeys))
		for _, tok := range explicit {
			t := strings.TrimSpace(tok)
			if t == "" {
				continue
			}
			if strings.EqualFold(t, "yaml") {
				// Inline expand custom YAML fields at this position
				for _, ck := range customKeys {
					if _, dup := seen[ck]; dup {
						continue
					}
					seen[ck] = struct{}{}
					out = append(out, ck)
				}
				continue
			}
			if _, dup := seen[t]; dup {
				continue
			}
			seen[t] = struct{}{}
			out = append(out, t)
		}
		return out
	}
	set := map[string]struct{}{}
	for _, it := range items {
		for k := range it.Fields {
			set[k] = struct{}{}
		}
		if it.Sym != "" {
			set["sym"] = struct{}{}
		}
		if it.Name != "" {
			set["name"] = struct{}{}
		}
	}
	keys := make([]string, 0, len(set))
	if _, ok := set["sym"]; ok {
		keys = append(keys, "sym")
		delete(set, "sym")
	}
	rest := make([]string, 0, len(set))
	for k := range set {
		rest = append(rest, k)
	}
	sort.Strings(rest)
	keys = append(keys, rest...)

	// ensure name/price/chg% after sym when inferred
	symIdx := -1
	for i, k := range keys {
		if k == "sym" {
			symIdx = i
			break
		}
	}
	if symIdx >= 0 {
		if !contains(keys, "name") {
			keys = insertAfter(keys, symIdx, "name")
		}
		insertAfterIdx := symIdx
		for i, k := range keys {
			if k == "name" {
				insertAfterIdx = i
				break
			}
		}
		if !contains(keys, "price") {
			keys = insertAfter(keys, insertAfterIdx, "price")
		}
		priceIdx := indexOf(keys, "price")
		if priceIdx >= 0 && !contains(keys, "chg%") {
			keys = insertAfter(keys, priceIdx, "chg%")
		}
	}
	return keys
}

func contains(s []string, v string) bool {
	for _, e := range s {
		if e == v {
			return true
		}
	}
	return false
}

func indexOf(s []string, v string) int {
	for i, e := range s {
		if e == v {
			return i
		}
	}
	return -1
}

func insertAfter(s []string, idx int, v string) []string {
	if idx < 0 || idx >= len(s) {
		return append(s, v)
	}
	s = append(s, "")
	copy(s[idx+2:], s[idx+1:])
	s[idx+1] = v
	return s
}

func renderAvgOfficerAge(ctx CellContext) string {
	if ctx.Raw == nil {
		return ""
	}
	val, ok := walkOnce(ctx.Raw, "assetProfile.companyOfficers")
	if !ok {
		return ""
	}
	arr, ok := val.([]any)
	if !ok || len(arr) == 0 {
		return ""
	}
	var sum float64
	var cnt int
	for _, elem := range arr {
		m, ok := elem.(map[string]any)
		if !ok {
			continue
		}
		switch v := m["age"].(type) {
		case float64:
			sum += v
			cnt++
		case json.Number:
			if f, err := v.Float64(); err == nil {
				sum += f
				cnt++
			}
		case string:
			if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
				sum += f
				cnt++
			}
		}
	}
	if cnt == 0 {
		return ""
	}
	return FormatFloat(sum/float64(cnt), 1)
}

func renderHQ(ctx CellContext) string {
	city, _ := Extract(ctx.Raw, "assetProfile.city")
	country, _ := Extract(ctx.Raw, "assetProfile.country")
	phone, _ := Extract(ctx.Raw, "assetProfile.phone")
	ir, _ := Extract(ctx.Raw, "assetProfile.irWebsite")
	web, _ := Extract(ctx.Raw, "assetProfile.website")

	loc := strings.TrimSpace(strings.Join(filterNonEmpty([]string{city, country}), ", "))
	parts := make([]string, 0, 3)
	if loc != "" {
		parts = append(parts, loc)
	}
	if phone != "" {
		parts = append(parts, phone)
	}
	if host := hostOnly(firstNonEmpty(ir, web)); host != "" {
		parts = append(parts, host)
	}
	return strings.Join(parts, " · ")
}

func renderCEO(ctx CellContext) string {
	if ctx.Raw == nil {
		return ""
	}
	val, ok := walkOnce(ctx.Raw, "assetProfile.companyOfficers")
	if !ok {
		return ""
	}
	arr, ok := val.([]any)
	if !ok || len(arr) == 0 {
		return ""
	}
	// Pick the officer with the strongest chief-executive title; fall back to
	// the first officer (its title is shown, so the fallback is visible).
	bestIdx, bestRank := 0, 4
	for i, elem := range arr {
		m, ok := elem.(map[string]any)
		if !ok {
			continue
		}
		title, _ := m["title"].(string)
		if rank := ceoTitleRank(title); rank < bestRank {
			bestIdx, bestRank = i, rank
		}
	}
	o, ok := arr[bestIdx].(map[string]any)
	if !ok {
		return ""
	}
	name, _ := o["name"].(string)
	title, _ := o["title"].(string)

	var ageStr string
	switch v := o["age"].(type) {
	case float64:
		ageStr = FormatFloat(v, 0)
	case json.Number:
		if f, err := v.Float64(); err == nil {
			ageStr = FormatFloat(f, 0)
		}
	case string:
		s := strings.TrimSpace(v)
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			ageStr = FormatFloat(f, 0)
		} else {
			ageStr = s
		}
	}
	if ageStr != "" {
		ageStr = " (" + ageStr + ")"
	}

	base := strings.TrimSpace(strings.Join(filterNonEmpty([]string{name}), " "))
	if title != "" {
		base = strings.TrimSpace(base + " — " + title)
	}
	return base + ageStr
}

var (
	ceoRx           = regexp.MustCompile(`(?i)\bCEO\b|\bchief executive officer\b`)
	qualifiedCEORx  = regexp.MustCompile(`(?i)\b(deputy|vice|group|co|division|divisional|regional|segment|business|company)[\s-]+(CEO|chief executive officer)\b|\b(CEO|chief executive officer)\s+(of|for)\b`)
	vicePresidentRx = regexp.MustCompile(`(?i)\bvice[\s-]*president\b`)
	presidentRx     = regexp.MustCompile(`(?i)\bpresident\b`)
	repDirectorRx   = regexp.MustCompile(`(?i)\brepresentative director\b`)
)

// ceoTitleRank ranks chief-executive titles, strongest first (0 = CEO,
// 1 = president, 2 = representative director, 3 = a qualified CEO such as
// "Deputy CEO" or "Group CEO, Energy" or "CEO of Commercial Business",
// 4 = none). Whole words only: a "Senior Vice President" is not a president
// and an "Officer" is not a CEO.
func ceoTitleRank(title string) int {
	unqualified := qualifiedCEORx.ReplaceAllString(title, "")
	switch {
	case ceoRx.MatchString(unqualified):
		return 0
	case presidentRx.MatchString(vicePresidentRx.ReplaceAllString(title, "")):
		return 1
	case repDirectorRx.MatchString(title):
		return 2
	case ceoRx.MatchString(title):
		return 3
	}
	return 4
}

func filterNonEmpty(parts []string) []string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func hostOnly(u string) string {
	if strings.TrimSpace(u) == "" {
		return ""
	}
	parsed, err := url.Parse(u)
	if err != nil || parsed.Host == "" {
		if strings.Contains(u, "/") {
			return strings.TrimSpace(u)
		}
		return strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	}
	h := parsed.Host
	return strings.TrimPrefix(h, "www.")
}
