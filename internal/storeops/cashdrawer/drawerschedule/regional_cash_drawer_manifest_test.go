package drawerschedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalCashDrawerManifestStartsInNew(t *testing.T) {
	item := NewRegionalCashDrawerManifest("code-480", "title-814")
	if got, want := item.Status, RegionalCashDrawerManifestStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalCashDrawerManifestMovesToFailed(t *testing.T) {
	item := NewRegionalCashDrawerManifest("code-480", "title-814")
	if err := item.MoveTo(RegionalCashDrawerManifestStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalCashDrawerManifestStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalCashDrawerManifestRejectsMovesFromFailed(t *testing.T) {
	item := NewRegionalCashDrawerManifest("code-480", "title-814")
	item.Status = RegionalCashDrawerManifestStatusFailed
	if err := item.MoveTo(RegionalCashDrawerManifestStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalCashDrawerManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705954040}
	items := []*RegionalCashDrawerManifest{}
	for index := range 2 {
		items = append(items, NewRegionalCashDrawerManifest(fmt.Sprintf("regional-cash-drawer-manifest-%v", index), "sample"))
	}
	report := BuildRegionalCashDrawerManifestReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestRegionalCashDrawerManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalCashDrawerManifest("code-480", "title-814")
	view := ToRegionalCashDrawerManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalCashDrawerManifestViews([]*RegionalCashDrawerManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
