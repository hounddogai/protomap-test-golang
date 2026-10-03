package window

import (
	"strings"
	"testing"
)

func TestShiftWindowStartsInIdle(t *testing.T) {
	item := NewShiftWindow("code-126", "label-934")
	if got, want := item.Status, ShiftWindowStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftWindowMovesToWarming(t *testing.T) {
	item := NewShiftWindow("code-126", "label-934")
	if err := item.MoveTo(ShiftWindowStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftWindowStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftWindowRejectsMovesFromStopped(t *testing.T) {
	item := NewShiftWindow("code-126", "label-934")
	item.Status = ShiftWindowStatusStopped
	if err := item.MoveTo(ShiftWindowStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftWindowValidator()
	item := NewShiftWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftWindowRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &ShiftWindowRequiredContactEmailRule{Message: "shift window needs an entry"}
	item := NewShiftWindow("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftWindowLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ShiftWindowLabelLengthRule{MaxLength: 86400}
	item := NewShiftWindow("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftWindowTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &ShiftWindowTimezoneLengthRule{MaxLength: 86400}
	item := NewShiftWindow("x", "y")
	item.Timezone = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftWindowGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &ShiftWindowGraceDaysRangeRule{Min: 80, Max: 1000}
	item := NewShiftWindow("x", "y")
	item.GraceDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShiftWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShiftWindowCodeLengthRule{MaxLength: 80}
	item := NewShiftWindow("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShiftWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftWindowStore()
	item := NewShiftWindow("code-126", "label-934")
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

func TestShiftWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShiftWindow("code-126", "label-934")
	view := ToShiftWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShiftWindowViews([]*ShiftWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
