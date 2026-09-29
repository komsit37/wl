package main

import (
	"encoding/json"
	"os/exec"
	"reflect"
	"testing"
)

func TestParseSymbols(t *testing.T) {
	got := parseSymbols([]string{"7203.T,AAPL", " MSFT ", ",,NVDA,"})
	want := []string{"7203.T", "AAPL", "MSFT", "NVDA"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestQuoteCLI(t *testing.T) {
	cmd := exec.Command("go", "run", ".", "quote", "AAPL,7203.T", "-c", "sym", "-o", "json")
	cmd.Env = append(cmd.Environ(), "WL_HOME="+t.TempDir())
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var lists []struct {
		Name    string   `json:"name"`
		File    string   `json:"file"`
		Group   []string `json:"group"`
		Columns []string `json:"columns"`
		Items   []struct {
			Sym    string         `json:"sym"`
			Fields map[string]any `json:"fields"`
			Quote  map[string]any `json:"quote"`
		} `json:"items"`
	}
	if err := json.Unmarshal(out, &lists); err != nil {
		t.Fatal(err)
	}
	if len(lists) != 1 || lists[0].Name != "quote" || lists[0].File != "" || len(lists[0].Group) != 0 || !reflect.DeepEqual(lists[0].Columns, []string{"sym"}) || len(lists[0].Items) != 2 || lists[0].Items[0].Sym != "AAPL" || lists[0].Items[1].Sym != "7203.T" || len(lists[0].Items[0].Fields) != 0 || len(lists[0].Items[0].Quote) != 0 {
		t.Fatalf("unexpected quote output: %s", out)
	}
}
