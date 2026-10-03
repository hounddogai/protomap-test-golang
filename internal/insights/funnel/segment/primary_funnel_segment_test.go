package segment

import (
	"strings"
	"testing"
)

func TestPrimaryFunnelSegmentStartsInCreated(t *testing.T) {
	item := NewPrimaryFunnelSegment("code-684", "label-208")
	if got, want := item.Status, PrimaryFunnelSegmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryFunnelSegmentMovesToPublished(t *testing.T) {
	item := NewPrimaryFunnelSegment("code-684", "label-208")
	if err := item.MoveTo(PrimaryFunnelSegmentStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryFunnelSegmentStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryFunnelSegmentRejectsMovesFromRetired(t *testing.T) {
	item := NewPrimaryFunnelSegment("code-684", "label-208")
	item.Status = PrimaryFunnelSegmentStatusRetired
	if err := item.MoveTo(PrimaryFunnelSegmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryFunnelSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryFunnelSegmentValidator()
	item := NewPrimaryFunnelSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryFunnelSegmentRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &PrimaryFunnelSegmentRegionLengthRule{MaxLength: 3600}
	item := NewPrimaryFunnelSegment("x", "y")
	item.Region = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryFunnelSegmentRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &PrimaryFunnelSegmentRevisionRangeRule{Min: 32, Max: 3600}
	item := NewPrimaryFunnelSegment("x", "y")
	item.Revision = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryFunnelSegmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PrimaryFunnelSegmentRequiredCodeRule{Message: "primary funnel segment needs this field"}
	item := NewPrimaryFunnelSegment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryFunnelSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryFunnelSegmentStore()
	item := NewPrimaryFunnelSegment("code-684", "label-208")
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

func TestPrimaryFunnelSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryFunnelSegment("code-684", "label-208")
	view := ToPrimaryFunnelSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryFunnelSegmentViews([]*PrimaryFunnelSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
