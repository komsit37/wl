package render

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/komsit37/wl/pkg/wl/columns"
	"github.com/komsit37/wl/pkg/wl/types"
)

// jsonModel is the output shape for JSONRenderer.
type jsonModel struct {
	Name    string     `json:"name"`
	File    string     `json:"file"`
	Group   []string   `json:"group"`
	Columns []string   `json:"columns"`
	Items   []jsonItem `json:"items"`
}

type jsonItem struct {
	Sym    string               `json:"sym"`
	Name   string               `json:"name"`
	Fields map[string]any       `json:"fields"`
	Quote  map[string]jsonValue `json:"quote"`
	Error  *string              `json:"error"`
}

type jsonValue struct {
	Raw any    `json:"raw"`
	Fmt string `json:"fmt"`
}

type JSONRenderer struct{}

func NewJSONRenderer() *JSONRenderer { return &JSONRenderer{} }

func (r *JSONRenderer) Render(w io.Writer, lists []types.Watchlist, opts RenderOptions) error {
	out := make([]jsonModel, 0, len(lists))
	for _, l := range lists {
		cols := l.Columns
		items := make([]jsonItem, 0, len(l.Items))
		for _, it := range l.Items {
			fields := make(map[string]any)
			for k, v := range it.Fields {
				if strings.EqualFold(k, "sym") || strings.EqualFold(k, "name") {
					continue
				}
				if key, _ := columns.Canonical(k); key != "" {
					if def, ok := columns.GetDef(key); ok && def.Module != "" {
						continue
					}
				}
				fields[k] = v
			}
			name := it.Name
			if yahooName, ok := columns.Extract(it.Raw, "price.longName|price.shortName"); ok {
				name = yahooName
			}
			quote := make(map[string]jsonValue)
			for _, c := range cols {
				key, _ := columns.Canonical(c)
				if key == "name" || key == "sym" {
					continue
				}
				def, ok := columns.GetDef(key)
				if !ok || def.Module == "" {
					continue
				}
				path := strings.ReplaceAll(def.Path, ".fmt", ".raw")
				raw, _ := columns.ExtractValue(it.Raw, path)
				quote[c] = jsonValue{Raw: raw, Fmt: strings.TrimSpace(renderFromRaw(key, it, it.Raw))}
			}
			var fetchError *string
			if it.Error != "" {
				fetchError = &it.Error
			}
			items = append(items, jsonItem{Sym: it.Sym, Name: name, Fields: fields, Quote: quote, Error: fetchError})
		}
		group := l.Group
		if group == nil {
			group = []string{}
		}
		out = append(out, jsonModel{Name: l.Name, File: l.File, Group: group, Columns: cols, Items: items})
	}
	enc := json.NewEncoder(w)
	if opts.PrettyJSON {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(out)
}
