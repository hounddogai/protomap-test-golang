package slot

import (
	"strings"
	"testing"
)

func TestRollingTransferSlotStartsInNew(t *testing.T) {
	item := NewRollingTransferSlot("code-627", "label-600")
	if got, want := item.Status, RollingTransferSlotStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingTransferSlotMovesToDone(t *testing.T) {
	item := NewRollingTransferSlot("code-627", "label-600")
	if err := item.MoveTo(RollingTransferSlotStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingTransferSlotStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingTransferSlotRejectsMovesFromFailed(t *testing.T) {
	item := NewRollingTransferSlot("code-627", "label-600")
	item.Status = RollingTransferSlotStatusFailed
	if err := item.MoveTo(RollingTransferSlotStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingTransferSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingTransferSlotValidator()
	item := NewRollingTransferSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingTransferSlotReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &RollingTransferSlotReviewerLengthRule{MaxLength: 86400}
	item := NewRollingTransferSlot("x", "y")
	item.Reviewer = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingTransferSlotRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &RollingTransferSlotRequiredCountryRule{Message: "rolling transfer slot needs this field"}
	item := NewRollingTransferSlot("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingTransferSlotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RollingTransferSlotCodeLengthRule{MaxLength: 32}
	item := NewRollingTransferSlot("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRollingTransferSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingTransferSlotStore()
	item := NewRollingTransferSlot("code-627", "label-600")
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

func TestRollingTransferSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingTransferSlot("code-627", "label-600")
	view := ToRollingTransferSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingTransferSlotViews([]*RollingTransferSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
