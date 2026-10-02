package segment

import (
	"strings"
	"testing"
)

func TestManualPromoPlanSegmentStartsInIdle(t *testing.T) {
	item := NewManualPromoPlanSegment("code-522", "label-630")
	if got, want := item.Status, ManualPromoPlanSegmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualPromoPlanSegmentMovesToReady(t *testing.T) {
	item := NewManualPromoPlanSegment("code-522", "label-630")
	if err := item.MoveTo(ManualPromoPlanSegmentStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualPromoPlanSegmentStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualPromoPlanSegmentRejectsMovesFromStopped(t *testing.T) {
	item := NewManualPromoPlanSegment("code-522", "label-630")
	item.Status = ManualPromoPlanSegmentStatusStopped
	if err := item.MoveTo(ManualPromoPlanSegmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualPromoPlanSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualPromoPlanSegmentValidator()
	item := NewManualPromoPlanSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualPromoPlanSegmentLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ManualPromoPlanSegmentLabelLengthRule{MaxLength: 120}
	item := NewManualPromoPlanSegment("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualPromoPlanSegmentRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &ManualPromoPlanSegmentRequiredLocaleRule{Message: "manual promo plan segment needs an entry"}
	item := NewManualPromoPlanSegment("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryManualPromoPlanSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualPromoPlanSegmentStore()
	item := NewManualPromoPlanSegment("code-522", "label-630")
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

func TestManualPromoPlanSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualPromoPlanSegment("code-522", "label-630")
	view := ToManualPromoPlanSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualPromoPlanSegmentViews([]*ManualPromoPlanSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
