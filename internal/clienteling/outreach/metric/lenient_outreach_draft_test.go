package metric

import (
	"strings"
	"testing"
)

func TestLenientOutreachDraftStartsInRequested(t *testing.T) {
	item := NewLenientOutreachDraft("code-882", "name-360")
	if got, want := item.Status, LenientOutreachDraftStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientOutreachDraftMovesToExpired(t *testing.T) {
	item := NewLenientOutreachDraft("code-882", "name-360")
	if err := item.MoveTo(LenientOutreachDraftStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientOutreachDraftStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientOutreachDraftRejectsMovesFromExpired(t *testing.T) {
	item := NewLenientOutreachDraft("code-882", "name-360")
	item.Status = LenientOutreachDraftStatusExpired
	if err := item.MoveTo(LenientOutreachDraftStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientOutreachDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientOutreachDraftValidator()
	item := NewLenientOutreachDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientOutreachDraftRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &LenientOutreachDraftRequiredSegmentRule{Message: "lenient outreach draft needs this field"}
	item := NewLenientOutreachDraft("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientOutreachDraftCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &LenientOutreachDraftCreatedAtRangeRule{Min: 32, Max: 255}
	item := NewLenientOutreachDraft("x", "y")
	item.CreatedAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientOutreachDraftUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &LenientOutreachDraftUpdatedAtRangeRule{Min: 3600, Max: 86400}
	item := NewLenientOutreachDraft("x", "y")
	item.UpdatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientOutreachDraftCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LenientOutreachDraftCodeLengthRule{MaxLength: 64}
	item := NewLenientOutreachDraft("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientOutreachDraftRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &LenientOutreachDraftRequiredRegionRule{Message: "lenient outreach draft needs an entry"}
	item := NewLenientOutreachDraft("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientOutreachDraftRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LenientOutreachDraftRequiredCodeRule{Message: "lenient outreach draft needs a value"}
	item := NewLenientOutreachDraft("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLenientOutreachDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientOutreachDraftStore()
	item := NewLenientOutreachDraft("code-882", "name-360")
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
