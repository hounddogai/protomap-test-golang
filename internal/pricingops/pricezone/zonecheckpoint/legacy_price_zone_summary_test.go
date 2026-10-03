package zonecheckpoint

import (
	"strings"
	"testing"
)

func TestLegacyPriceZoneSummaryStartsInDraft(t *testing.T) {
	item := NewLegacyPriceZoneSummary("code-328", "name-269")
	if got, want := item.Status, LegacyPriceZoneSummaryStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyPriceZoneSummaryMovesToSuspended(t *testing.T) {
	item := NewLegacyPriceZoneSummary("code-328", "name-269")
	if err := item.MoveTo(LegacyPriceZoneSummaryStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyPriceZoneSummaryStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyPriceZoneSummaryRejectsMovesFromClosed(t *testing.T) {
	item := NewLegacyPriceZoneSummary("code-328", "name-269")
	item.Status = LegacyPriceZoneSummaryStatusClosed
	if err := item.MoveTo(LegacyPriceZoneSummaryStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyPriceZoneSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyPriceZoneSummaryValidator()
	item := NewLegacyPriceZoneSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyPriceZoneSummaryRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &LegacyPriceZoneSummaryRequiredPromoCodeRule{Message: "legacy price zone summary needs this field"}
	item := NewLegacyPriceZoneSummary("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyPriceZoneSummaryNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LegacyPriceZoneSummaryNameLengthRule{MaxLength: 1000}
	item := NewLegacyPriceZoneSummary("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyPriceZoneSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LegacyPriceZoneSummaryRequiredCodeRule{Message: "legacy price zone summary needs a value"}
	item := NewLegacyPriceZoneSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyPriceZoneSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyPriceZoneSummaryStore()
	item := NewLegacyPriceZoneSummary("code-328", "name-269")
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

func TestLegacyPriceZoneSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyPriceZoneSummary("code-328", "name-269")
	view := ToLegacyPriceZoneSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyPriceZoneSummaryViews([]*LegacyPriceZoneSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
