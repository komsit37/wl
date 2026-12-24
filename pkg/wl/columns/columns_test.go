package columns

import "testing"

func TestCurrencyColumnReadsPlainString(t *testing.T) {
	def, ok := GetDef("ccy")
	if !ok {
		t.Fatal("ccy not registered")
	}
	// Yahoo returns currency as a plain string, not a {raw, fmt} object.
	raw := map[string]any{"summaryDetail": map[string]any{"currency": "JPY"}}
	if got, ok := Extract(raw, def.Path); !ok || got != "JPY" {
		t.Fatalf("ccy = %q, %v; want JPY", got, ok)
	}
	raw = map[string]any{"price": map[string]any{"currency": "USD"}}
	if got, _ := Extract(raw, def.Path); got != "USD" {
		t.Fatalf("ccy fallback = %q; want USD", got)
	}
}

func officers(titles ...string) map[string]any {
	arr := make([]any, 0, len(titles))
	for i, title := range titles {
		arr = append(arr, map[string]any{"name": string(rune('A' + i)), "title": title})
	}
	return map[string]any{"assetProfile": map[string]any{"companyOfficers": arr}}
}

func TestRenderCEOPicksChiefExecutive(t *testing.T) {
	cases := []struct {
		name string
		raw  map[string]any
		want string
	}{
		// A senior vice president is not a president; no CEO listed -> first officer.
		{"vice president", officers("Executive Chairman of the Board", "Senior VP & CFO", "Senior Vice President of Retail & People"), "A — Executive Chairman of the Board"},
		{"later CEO wins", officers("Vice Chairman & Chief Industry Officer", "CFO, Operating Officer, Executive VP & Director", "President, CEO & Representative Director"), "C — President, CEO & Representative Director"},
		{"CEO beats president", officers("President", "Chairman & CEO"), "B — Chairman & CEO"},
		{"president", officers("Executive Vice-President", "President & Representative Director"), "B — President & Representative Director"},
		{"rep director", officers("Chief Risk Officer", "Representative Director"), "B — Representative Director"},
		{"group CEO is not the head", officers("President & Representative Director", "Senior Managing Executive Officer & Group CEO, Energy Group"), "A — President & Representative Director"},
		{"deputy CEO", officers("Representative Director & Chairman", "Deputy CEO"), "A — Representative Director & Chairman"},
		{"CEO of a unit", officers("Executive VP & CEO of Commercial Business", "Chairman & CEO"), "B — Chairman & CEO"},
		{"qualified CEO beats nothing", officers("Chief Financial Officer", "Group CEO"), "B — Group CEO"},
		{"officer is not CEO", officers("Chief Financial Officer", "Chief Executive Officer"), "B — Chief Executive Officer"},
	}
	for _, tc := range cases {
		if got := renderCEO(CellContext{Raw: tc.raw}); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
