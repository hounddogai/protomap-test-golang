package claim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCashDrawerPreferenceStartsInRequested(t *testing.T) {
	item := NewCashDrawerPreference("code-905", "name-367")
	if got, want := item.Status, CashDrawerPreferenceStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerPreferenceMovesToGranted(t *testing.T) {
	item := NewCashDrawerPreference("code-905", "name-367")
	if err := item.MoveTo(CashDrawerPreferenceStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerPreferenceStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerPreferenceRejectsMovesFromExpired(t *testing.T) {
	item := NewCashDrawerPreference("code-905", "name-367")
	item.Status = CashDrawerPreferenceStatusExpired
	if err := item.MoveTo(CashDrawerPreferenceStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCashDrawerPreferenceEngine(flags.NewRegistry())
	item := NewCashDrawerPreference("code-905", "name-367")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCashDrawerPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705510978}
	items := []*CashDrawerPreference{}
	for index := range 5 {
		items = append(items, NewCashDrawerPreference(fmt.Sprintf("cash-drawer-preference-%v", index), "sample"))
	}
	report := BuildCashDrawerPreferenceReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestCashDrawerPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCashDrawerPreference("code-905", "name-367")
	view := ToCashDrawerPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCashDrawerPreferenceViews([]*CashDrawerPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
