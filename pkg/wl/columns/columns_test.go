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
