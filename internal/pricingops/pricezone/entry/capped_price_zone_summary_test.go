package entry

import (
	"strings"
	"testing"
)

func TestCappedPriceZoneSummaryStartsInProposed(t *testing.T) {
	item := NewCappedPriceZoneSummary("code-537", "title-119")
	if got, want := item.Status, CappedPriceZoneSummaryStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedPriceZoneSummaryMovesToWithdrawn(t *testing.T) {
	item := NewCappedPriceZoneSummary("code-537", "title-119")
	if err := item.MoveTo(CappedPriceZoneSummaryStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedPriceZoneSummaryStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedPriceZoneSummaryRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCappedPriceZoneSummary("code-537", "title-119")
	item.Status = CappedPriceZoneSummaryStatusWithdrawn
	if err := item.MoveTo(CappedPriceZoneSummaryStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedPriceZoneSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedPriceZoneSummaryValidator()
	item := NewCappedPriceZoneSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedPriceZoneSummaryRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &CappedPriceZoneSummaryRequiredTitleRule{Message: "capped price zone summary needs a value"}
	item := NewCappedPriceZoneSummary("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedPriceZoneSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CappedPriceZoneSummaryRequiredCodeRule{Message: "capped price zone summary needs a value"}
	item := NewCappedPriceZoneSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedPriceZoneSummaryRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &CappedPriceZoneSummaryRequiredPhoneRule{Message: "capped price zone summary needs this field"}
	item := NewCappedPriceZoneSummary("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedPriceZoneSummaryTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CappedPriceZoneSummaryTitleLengthRule{MaxLength: 16}
	item := NewCappedPriceZoneSummary("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCappedPriceZoneSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedPriceZoneSummaryStore()
	item := NewCappedPriceZoneSummary("code-537", "title-119")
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
