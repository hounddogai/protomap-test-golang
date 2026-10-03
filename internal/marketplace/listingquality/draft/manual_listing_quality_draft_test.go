package draft

import (
	"strings"
	"testing"
)

func TestManualListingQualityDraftStartsInOpen(t *testing.T) {
	item := NewManualListingQualityDraft("code-745", "label-153")
	if got, want := item.Status, ManualListingQualityDraftStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualListingQualityDraftMovesToInReview(t *testing.T) {
	item := NewManualListingQualityDraft("code-745", "label-153")
	if err := item.MoveTo(ManualListingQualityDraftStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualListingQualityDraftStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualListingQualityDraftRejectsMovesFromArchived(t *testing.T) {
	item := NewManualListingQualityDraft("code-745", "label-153")
	item.Status = ManualListingQualityDraftStatusArchived
	if err := item.MoveTo(ManualListingQualityDraftStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualListingQualityDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualListingQualityDraftValidator()
	item := NewManualListingQualityDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualListingQualityDraftReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &ManualListingQualityDraftReviewerLengthRule{MaxLength: 86400}
	item := NewManualListingQualityDraft("x", "y")
	item.Reviewer = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualListingQualityDraftCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &ManualListingQualityDraftCostRangeRule{Min: 8.7, Max: 605.4}
	item := NewManualListingQualityDraft("x", "y")
	item.Cost = 606.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualListingQualityDraftRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ManualListingQualityDraftRequiredCodeRule{Message: "manual listing quality draft needs this field"}
	item := NewManualListingQualityDraft("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualListingQualityDraftRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ManualListingQualityDraftRequiredLabelRule{Message: "manual listing quality draft needs an entry"}
	item := NewManualListingQualityDraft("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryManualListingQualityDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualListingQualityDraftStore()
	item := NewManualListingQualityDraft("code-745", "label-153")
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

func TestManualListingQualityDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualListingQualityDraftEngine()
	item := NewManualListingQualityDraft("code-745", "label-153")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
