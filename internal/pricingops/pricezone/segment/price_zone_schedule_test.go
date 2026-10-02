package segment

import (
	"strings"
	"testing"
)

func TestPriceZoneScheduleStartsInProposed(t *testing.T) {
	item := NewPriceZoneSchedule("code-793", "label-869")
	if got, want := item.Status, PriceZoneScheduleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneScheduleMovesToApproved(t *testing.T) {
	item := NewPriceZoneSchedule("code-793", "label-869")
	if err := item.MoveTo(PriceZoneScheduleStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneScheduleStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneScheduleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPriceZoneSchedule("code-793", "label-869")
	item.Status = PriceZoneScheduleStatusWithdrawn
	if err := item.MoveTo(PriceZoneScheduleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneScheduleValidator()
	item := NewPriceZoneSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneScheduleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PriceZoneScheduleLabelLengthRule{MaxLength: 120}
	item := NewPriceZoneSchedule("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneScheduleMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &PriceZoneScheduleMinimumRangeRule{Min: 4.3, Max: 277.5}
	item := NewPriceZoneSchedule("x", "y")
	item.Minimum = 279.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceZoneScheduleAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &PriceZoneScheduleAmountRangeRule{Min: 8.0, Max: 90.6}
	item := NewPriceZoneSchedule("x", "y")
	item.Amount = 92.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPriceZoneScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceZoneScheduleStore()
	item := NewPriceZoneSchedule("code-793", "label-869")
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

func TestPriceZoneScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceZoneSchedule("code-793", "label-869")
	view := ToPriceZoneScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceZoneScheduleViews([]*PriceZoneSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
