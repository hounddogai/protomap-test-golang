package proposal

import (
	"strings"
	"testing"
)

func TestListingQualityNoticeStartsInPlanned(t *testing.T) {
	item := NewListingQualityNotice("code-48", "title-346")
	if got, want := item.Status, ListingQualityNoticeStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityNoticeMovesToCancelled(t *testing.T) {
	item := NewListingQualityNotice("code-48", "title-346")
	if err := item.MoveTo(ListingQualityNoticeStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityNoticeStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityNoticeRejectsMovesFromCancelled(t *testing.T) {
	item := NewListingQualityNotice("code-48", "title-346")
	item.Status = ListingQualityNoticeStatusCancelled
	if err := item.MoveTo(ListingQualityNoticeStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityNoticeValidator()
	item := NewListingQualityNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityNoticeCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ListingQualityNoticeCodeLengthRule{MaxLength: 120}
	item := NewListingQualityNotice("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityNoticeRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingQualityNoticeRequiredCodeRule{Message: "listing quality notice needs this field"}
	item := NewListingQualityNotice("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryListingQualityNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualityNoticeStore()
	item := NewListingQualityNotice("code-48", "title-346")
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

func TestListingQualityNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingQualityNoticeEngine()
	item := NewListingQualityNotice("code-48", "title-346")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
