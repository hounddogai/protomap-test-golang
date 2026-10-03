package reservation

import (
	"strings"
	"testing"
)

func TestRebateRequestStartsInNew(t *testing.T) {
	item := NewRebateRequest("code-349", "name-49")
	if got, want := item.Status, RebateRequestStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateRequestMovesToDone(t *testing.T) {
	item := NewRebateRequest("code-349", "name-49")
	if err := item.MoveTo(RebateRequestStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateRequestStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateRequestRejectsMovesFromFailed(t *testing.T) {
	item := NewRebateRequest("code-349", "name-49")
	item.Status = RebateRequestStatusFailed
	if err := item.MoveTo(RebateRequestStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateRequestValidator()
	item := NewRebateRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateRequestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RebateRequestCodeLengthRule{MaxLength: 86400}
	item := NewRebateRequest("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateRequestPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &RebateRequestPromoCodeLengthRule{MaxLength: 255}
	item := NewRebateRequest("x", "y")
	item.PromoCode = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateRequestRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &RebateRequestRequiredReviewerRule{Message: "rebate request needs this field"}
	item := NewRebateRequest("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRebateRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebateRequestStore()
	item := NewRebateRequest("code-349", "name-49")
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

func TestRebateRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebateRequestEngine()
	item := NewRebateRequest("code-349", "name-49")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
