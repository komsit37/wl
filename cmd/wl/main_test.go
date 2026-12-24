package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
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

func TestResolveConfig(t *testing.T) {
	env := t.TempDir()
	t.Setenv("WL_HOME", env)
	home, cfg, err := resolveConfig("")
	if err != nil || home != env || cfg != filepath.Join(env, "config.yaml") {
		t.Fatalf("default: %q %q %v", home, cfg, err)
	}
	// An explicit --config wins over WL_HOME, and its directory is WL home.
	dir := t.TempDir()
	explicit := filepath.Join(dir, "my.yaml")
	if err := os.WriteFile(explicit, []byte("col_sets: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	home, cfg, err = resolveConfig(explicit)
	if err != nil || home != dir || cfg != explicit {
		t.Fatalf("explicit: %q %q %v", home, cfg, err)
	}
	// A typo in --config is an error, not a silently empty config.
	if _, _, err := resolveConfig(filepath.Join(dir, "missing.yaml")); err == nil {
		t.Fatal("missing --config accepted")
	}
	if _, _, err := resolveConfig(dir); err == nil {
		t.Fatal("directory --config accepted")
	}
}
