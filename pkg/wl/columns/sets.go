package columns

import (
	"sort"
	"strings"
)

// sets holds named column groups that expand into lists of columns, keyed by
// lower-cased name: set names are case-insensitive, because the config loader
// (viper) lower-cases every map key it reads. It is initialized from ColumnDef
// so that each Yahoo module has a set; user config adds or overrides sets via
// SetColumnSet.
var sets = map[string][]string{}

// BuildDefaultSetsFromDefs populates the sets with one set per module from ColumnDef.
// Excludes the "base" group (non-Yahoo backed fields like sym/name unless mapped).
func BuildDefaultSetsFromDefs() {
	groups := AvailableByModule()
	out := make(map[string][]string, len(groups))
	for name, cols := range groups {
		if name == "base" { // skip base group
			continue
		}
		out[strings.ToLower(name)] = append([]string(nil), cols...)
	}
	sets = out
}

// SetColumnSet adds or replaces the named set (case-insensitive).
func SetColumnSet(name string, cols []string) {
	sets[strings.ToLower(strings.TrimSpace(name))] = append([]string(nil), cols...)
}

// LookupSet returns the columns of the named set (case-insensitive).
func LookupSet(name string) ([]string, bool) {
	cols, ok := sets[strings.ToLower(strings.TrimSpace(name))]
	return cols, ok
}

// ExpandSets returns the union of columns for the given set names.
// It preserves the order of the sets and the order of columns within each set,
// and de-duplicates columns while keeping the first occurrence.
func ExpandSets(setNames []string) ([]string, error) {
	out := make([]string, 0, 16)
	seen := map[string]struct{}{}
	for _, name := range setNames {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		// Special dynamic set: "yaml" expands later based on items.
		// We pass the token through so downstream can expand per-list.
		if strings.EqualFold(name, "yaml") {
			if _, ok := seen["yaml"]; !ok {
				seen["yaml"] = struct{}{}
				out = append(out, "yaml")
			}
			continue
		}
		cols, ok := LookupSet(name)
		if !ok {
			// Unknown set is an error; surface clear message to caller.
			return nil, &UnknownSetError{Name: name, Available: availableSets()}
		}
		for _, c := range cols {
			if _, ok := seen[c]; ok {
				continue
			}
			seen[c] = struct{}{}
			out = append(out, c)
		}
	}
	return out, nil
}

// UnknownSetError reports an unknown column set name.
type UnknownSetError struct {
	Name      string
	Available []string
}

func (e *UnknownSetError) Error() string {
	return "unknown column set: " + e.Name + "; available: " + strings.Join(e.Available, ", ")
}

func availableSets() []string {
	keys := make([]string, 0, len(sets))
	for k := range sets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
