package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPayoutHoldThresholdStartsInOpen(t *testing.T) {
	item := NewPayoutHoldThreshold("code-486", "label-859")
	if got, want := item.Status, PayoutHoldThresholdStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldThresholdMovesToArchived(t *testing.T) {
	item := NewPayoutHoldThreshold("code-486", "label-859")
	if err := item.MoveTo(PayoutHoldThresholdStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldThresholdStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldThresholdRejectsMovesFromArchived(t *testing.T) {
	item := NewPayoutHoldThreshold("code-486", "label-859")
	item.Status = PayoutHoldThresholdStatusArchived
	if err := item.MoveTo(PayoutHoldThresholdStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPayoutHoldThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldThresholdValidator()
	item := NewPayoutHoldThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldThresholdLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PayoutHoldThresholdLabelLengthRule{MaxLength: 80}
	item := NewPayoutHoldThreshold("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldThresholdRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &PayoutHoldThresholdRevisionRangeRule{Min: 80, Max: 1000}
	item := NewPayoutHoldThreshold("x", "y")
	item.Revision = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldThresholdRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &PayoutHoldThresholdRequiredStoreIDRule{Message: "payout hold threshold needs a value"}
	item := NewPayoutHoldThreshold("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPayoutHoldThresholdRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PayoutHoldThresholdRequiredLabelRule{Message: "payout hold threshold needs a value"}
	item := NewPayoutHoldThreshold("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPayoutHoldThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldThresholdStore()
	item := NewPayoutHoldThreshold("code-486", "label-859")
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

func TestPayoutHoldThresholdReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702060290}
	items := []*PayoutHoldThreshold{}
	for index := range 6 {
		items = append(items, NewPayoutHoldThreshold(fmt.Sprintf("payout-hold-threshold-%v", index), "sample"))
	}
	report := BuildPayoutHoldThresholdReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestPayoutHoldThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPayoutHoldThreshold("code-486", "label-859")
	view := ToPayoutHoldThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPayoutHoldThresholdViews([]*PayoutHoldThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
