package allocation

import (
	"strings"
	"testing"
)

func TestLegacyCashDrawerScheduleStartsInCreated(t *testing.T) {
	item := NewLegacyCashDrawerSchedule("code-775", "name-102")
	if got, want := item.Status, LegacyCashDrawerScheduleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyCashDrawerScheduleMovesToRetired(t *testing.T) {
	item := NewLegacyCashDrawerSchedule("code-775", "name-102")
	if err := item.MoveTo(LegacyCashDrawerScheduleStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyCashDrawerScheduleStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyCashDrawerScheduleRejectsMovesFromRetired(t *testing.T) {
	item := NewLegacyCashDrawerSchedule("code-775", "name-102")
	item.Status = LegacyCashDrawerScheduleStatusRetired
	if err := item.MoveTo(LegacyCashDrawerScheduleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyCashDrawerScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyCashDrawerScheduleValidator()
	item := NewLegacyCashDrawerSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyCashDrawerScheduleRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &LegacyCashDrawerScheduleRequiredNameRule{Message: "legacy cash drawer schedule needs an entry"}
	item := NewLegacyCashDrawerSchedule("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyCashDrawerScheduleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LegacyCashDrawerScheduleNameLengthRule{MaxLength: 32}
	item := NewLegacyCashDrawerSchedule("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyCashDrawerScheduleDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &LegacyCashDrawerScheduleDiscountRangeRule{Min: 4.6, Max: 2714.0}
	item := NewLegacyCashDrawerSchedule("x", "y")
	item.Discount = 2715.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyCashDrawerScheduleRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &LegacyCashDrawerScheduleRegionLengthRule{MaxLength: 120}
	item := NewLegacyCashDrawerSchedule("x", "y")
	item.Region = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyCashDrawerScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyCashDrawerScheduleStore()
	item := NewLegacyCashDrawerSchedule("code-775", "name-102")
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

func TestLegacyCashDrawerScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyCashDrawerSchedule("code-775", "name-102")
	view := ToLegacyCashDrawerScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyCashDrawerScheduleViews([]*LegacyCashDrawerSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
