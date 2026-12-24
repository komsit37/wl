package source

import (
	"strings"
	"testing"
)

func TestEntryWithoutSymIsAnError(t *testing.T) {
	// "watchlst" typo: the group would render as a blank row and lose C.
	_, err := parseYAML([]byte("watchlist:\n  - name: core\n    watchlist:\n      - sym: A\n  - name: tech\n    watchlst:\n      - sym: C\n"))
	if err == nil || !strings.Contains(err.Error(), "entry without sym in top level (keys: name, watchlst)") {
		t.Fatalf("err = %v", err)
	}
	_, err = parseYAML([]byte("watchlist:\n  - name: core\n    watchlist:\n      - note: orphan\n"))
	if err == nil || !strings.Contains(err.Error(), "group core") {
		t.Fatalf("nested err = %v", err)
	}
	lists, err := parseYAML([]byte("watchlist:\n  - sym: 7203.T\n    name: Toyota\n"))
	if err != nil || len(lists) != 1 || lists[0].Items[0].Sym != "7203.T" {
		t.Fatalf("valid list: %v %v", lists, err)
	}
}
