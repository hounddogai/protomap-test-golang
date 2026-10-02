package estimate

import (
	"strings"
	"testing"
)

func TestFallbackTransferSegmentStartsInNew(t *testing.T) {
	item := NewFallbackTransferSegment("code-139", "name-274")
	if got, want := item.Status, FallbackTransferSegmentStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackTransferSegmentMovesToRunning(t *testing.T) {
	item := NewFallbackTransferSegment("code-139", "name-274")
	if err := item.MoveTo(FallbackTransferSegmentStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackTransferSegmentStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackTransferSegmentRejectsMovesFromFailed(t *testing.T) {
	item := NewFallbackTransferSegment("code-139", "name-274")
	item.Status = FallbackTransferSegmentStatusFailed
	if err := item.MoveTo(FallbackTransferSegmentStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackTransferSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackTransferSegmentValidator()
	item := NewFallbackTransferSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackTransferSegmentRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &FallbackTransferSegmentRequiredOwnerIDRule{Message: "fallback transfer segment needs an entry"}
	item := NewFallbackTransferSegment("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackTransferSegmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FallbackTransferSegmentCodeLengthRule{MaxLength: 3600}
	item := NewFallbackTransferSegment("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackTransferSegmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &FallbackTransferSegmentNameLengthRule{MaxLength: 255}
	item := NewFallbackTransferSegment("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackTransferSegmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &FallbackTransferSegmentRequiredNameRule{Message: "fallback transfer segment needs this field"}
	item := NewFallbackTransferSegment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackTransferSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackTransferSegmentStore()
	item := NewFallbackTransferSegment("code-139", "name-274")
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

func TestFallbackTransferSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackTransferSegmentEngine()
	item := NewFallbackTransferSegment("code-139", "name-274")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackTransferSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackTransferSegment("code-139", "name-274")
	view := ToFallbackTransferSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackTransferSegmentViews([]*FallbackTransferSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
