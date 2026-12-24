package columns

import (
	"reflect"
	"testing"
)

func TestColumnSetNamesAreCaseInsensitive(t *testing.T) {
	t.Cleanup(BuildDefaultSetsFromDefs)
	// Config keys reach us lower-cased (viper); users type them as written.
	SetColumnSet("myval", []string{"sym", "pe"})
	got, err := ExpandSets([]string{"myVal", "YAML"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"sym", "pe", "yaml"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	// A config override of a built-in module set replaces it.
	SetColumnSet("assetprofile", []string{"sector"})
	if got, _ := ExpandSets([]string{"assetProfile"}); !reflect.DeepEqual(got, []string{"sector"}) {
		t.Fatalf("override: got %v", got)
	}
	if _, err := ExpandSets([]string{"nope"}); err == nil || err.Error() != "unknown column set: nope; available: assetprofile, financialdata, myval, price, summarydetail" {
		t.Fatalf("unknown set error: %v", err)
	}
}
