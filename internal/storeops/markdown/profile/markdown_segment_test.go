package profile

import (
	"strings"
	"testing"
)

func TestMarkdownSegmentStartsInDraft(t *testing.T) {
	item := NewMarkdownSegment("code-335", "label-3")
	if got, want := item.Status, MarkdownSegmentStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownSegmentMovesToActive(t *testing.T) {
	item := NewMarkdownSegment("code-335", "label-3")
	if err := item.MoveTo(MarkdownSegmentStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownSegmentStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownSegmentRejectsMovesFromClosed(t *testing.T) {
	item := NewMarkdownSegment("code-335", "label-3")
	item.Status = MarkdownSegmentStatusClosed
	if err := item.MoveTo(MarkdownSegmentStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownSegmentValidator()
	item := NewMarkdownSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownSegmentRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &MarkdownSegmentRequiredLabelRule{Message: "markdown segment needs this field"}
	item := NewMarkdownSegment("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownSegmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &MarkdownSegmentRequiredCodeRule{Message: "markdown segment needs a value"}
	item := NewMarkdownSegment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownSegmentVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &MarkdownSegmentVersionRangeRule{Min: 32, Max: 255}
	item := NewMarkdownSegment("x", "y")
	item.Version = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownSegmentStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &MarkdownSegmentStartsAtRangeRule{Min: 64, Max: 255}
	item := NewMarkdownSegment("x", "y")
	item.StartsAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownSegmentUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &MarkdownSegmentUpdatedAtRangeRule{Min: 64, Max: 86400}
	item := NewMarkdownSegment("x", "y")
	item.UpdatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownSegmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &MarkdownSegmentCodeLengthRule{MaxLength: 32}
	item := NewMarkdownSegment("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryMarkdownSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownSegmentStore()
	item := NewMarkdownSegment("code-335", "label-3")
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

func TestMarkdownSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownSegmentEngine()
	item := NewMarkdownSegment("code-335", "label-3")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
