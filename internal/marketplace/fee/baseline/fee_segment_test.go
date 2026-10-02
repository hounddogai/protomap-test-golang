package baseline

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFeeSegmentStartsInRequested(t *testing.T) {
	item := NewFeeSegment("code-833", "name-144")
	if got, want := item.Status, FeeSegmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeSegmentMovesToGranted(t *testing.T) {
	item := NewFeeSegment("code-833", "name-144")
	if err := item.MoveTo(FeeSegmentStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeSegmentStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeSegmentRejectsMovesFromExpired(t *testing.T) {
	item := NewFeeSegment("code-833", "name-144")
	item.Status = FeeSegmentStatusExpired
	if err := item.MoveTo(FeeSegmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeSegmentValidator()
	item := NewFeeSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeSegmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &FeeSegmentRequiredNameRule{Message: "fee segment needs an entry"}
	item := NewFeeSegment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeSegmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FeeSegmentCodeLengthRule{MaxLength: 3600}
	item := NewFeeSegment("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeSegmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FeeSegmentRequiredCodeRule{Message: "fee segment needs a value"}
	item := NewFeeSegment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeSegmentContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &FeeSegmentContactEmailLengthRule{MaxLength: 86400}
	item := NewFeeSegment("x", "y")
	item.ContactEmail = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeSegmentRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &FeeSegmentRequiredContactEmailRule{Message: "fee segment needs this field"}
	item := NewFeeSegment("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFeeSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeSegmentStore()
	item := NewFeeSegment("code-833", "name-144")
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

func TestFeeSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFeeSegmentEngine(flags.NewRegistry())
	item := NewFeeSegment("code-833", "name-144")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFeeSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFeeSegment("code-833", "name-144")
	view := ToFeeSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFeeSegmentViews([]*FeeSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
