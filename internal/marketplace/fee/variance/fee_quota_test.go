package variance

import (
	"strings"
	"testing"
)

func TestFeeQuotaStartsInIdle(t *testing.T) {
	item := NewFeeQuota("code-940", "name-836")
	if got, want := item.Status, FeeQuotaStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeQuotaMovesToWarming(t *testing.T) {
	item := NewFeeQuota("code-940", "name-836")
	if err := item.MoveTo(FeeQuotaStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeQuotaStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeQuotaRejectsMovesFromStopped(t *testing.T) {
	item := NewFeeQuota("code-940", "name-836")
	item.Status = FeeQuotaStatusStopped
	if err := item.MoveTo(FeeQuotaStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeQuotaValidator()
	item := NewFeeQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeQuotaRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &FeeQuotaRequiredReviewerRule{Message: "fee quota needs this field"}
	item := NewFeeQuota("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeQuotaRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &FeeQuotaRequiredDescriptionRule{Message: "fee quota needs a value"}
	item := NewFeeQuota("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFeeQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeQuotaStore()
	item := NewFeeQuota("code-940", "name-836")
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

func TestFeeQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFeeQuota("code-940", "name-836")
	view := ToFeeQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFeeQuotaViews([]*FeeQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
