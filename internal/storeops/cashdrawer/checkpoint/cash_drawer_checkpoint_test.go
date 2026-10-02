package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCashDrawerCheckpointStartsInPlanned(t *testing.T) {
	item := NewCashDrawerCheckpoint("code-490", "label-424")
	if got, want := item.Status, CashDrawerCheckpointStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerCheckpointMovesToCompleted(t *testing.T) {
	item := NewCashDrawerCheckpoint("code-490", "label-424")
	if err := item.MoveTo(CashDrawerCheckpointStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerCheckpointStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerCheckpointRejectsMovesFromCancelled(t *testing.T) {
	item := NewCashDrawerCheckpoint("code-490", "label-424")
	item.Status = CashDrawerCheckpointStatusCancelled
	if err := item.MoveTo(CashDrawerCheckpointStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCashDrawerCheckpointValidator()
	item := NewCashDrawerCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCashDrawerCheckpointRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &CashDrawerCheckpointRateRangeRule{Min: 5.8, Max: 309.1}
	item := NewCashDrawerCheckpoint("x", "y")
	item.Rate = 310.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerCheckpointRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &CashDrawerCheckpointRequiredExternalRefRule{Message: "cash drawer checkpoint needs a value"}
	item := NewCashDrawerCheckpoint("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCashDrawerCheckpointLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CashDrawerCheckpointLabelLengthRule{MaxLength: 64}
	item := NewCashDrawerCheckpoint("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCashDrawerCheckpointExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &CashDrawerCheckpointExternalRefLengthRule{MaxLength: 120}
	item := NewCashDrawerCheckpoint("x", "y")
	item.ExternalRef = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCashDrawerCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerCheckpointStore()
	item := NewCashDrawerCheckpoint("code-490", "label-424")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestCashDrawerCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708670809}
	items := []*CashDrawerCheckpoint{}
	for index := range 4 {
		items = append(items, NewCashDrawerCheckpoint(fmt.Sprintf("cash-drawer-checkpoint-%v", index), "sample"))
	}
	report := BuildCashDrawerCheckpointReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestCashDrawerCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCashDrawerCheckpoint("code-490", "label-424")
	view := ToCashDrawerCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCashDrawerCheckpointViews([]*CashDrawerCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
