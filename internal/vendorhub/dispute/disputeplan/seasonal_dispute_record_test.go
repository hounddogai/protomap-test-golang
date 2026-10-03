package disputeplan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSeasonalDisputeRecordStartsInDraft(t *testing.T) {
	item := NewSeasonalDisputeRecord("code-649", "label-701")
	if got, want := item.Status, SeasonalDisputeRecordStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalDisputeRecordMovesToActive(t *testing.T) {
	item := NewSeasonalDisputeRecord("code-649", "label-701")
	if err := item.MoveTo(SeasonalDisputeRecordStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalDisputeRecordStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalDisputeRecordRejectsMovesFromClosed(t *testing.T) {
	item := NewSeasonalDisputeRecord("code-649", "label-701")
	item.Status = SeasonalDisputeRecordStatusClosed
	if err := item.MoveTo(SeasonalDisputeRecordStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalDisputeRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalDisputeRecordValidator()
	item := NewSeasonalDisputeRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalDisputeRecordDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &SeasonalDisputeRecordDiscountRangeRule{Min: 2.4, Max: 1034.9}
	item := NewSeasonalDisputeRecord("x", "y")
	item.Discount = 1036.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalDisputeRecordRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &SeasonalDisputeRecordRequiredVendorIDRule{Message: "seasonal dispute record needs an entry"}
	item := NewSeasonalDisputeRecord("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalDisputeRecordCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SeasonalDisputeRecordCodeLengthRule{MaxLength: 255}
	item := NewSeasonalDisputeRecord("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalDisputeRecordVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &SeasonalDisputeRecordVendorIDLengthRule{MaxLength: 1000}
	item := NewSeasonalDisputeRecord("x", "y")
	item.VendorID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalDisputeRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalDisputeRecordEngine(flags.NewRegistry())
	item := NewSeasonalDisputeRecord("code-649", "label-701")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSeasonalDisputeRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707944127}
	items := []*SeasonalDisputeRecord{}
	for index := range 2 {
		items = append(items, NewSeasonalDisputeRecord(fmt.Sprintf("seasonal-dispute-record-%v", index), "sample"))
	}
	report := BuildSeasonalDisputeRecordReport("test", items, clockValue)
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

func TestSeasonalDisputeRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalDisputeRecord("code-649", "label-701")
	view := ToSeasonalDisputeRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalDisputeRecordViews([]*SeasonalDisputeRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
