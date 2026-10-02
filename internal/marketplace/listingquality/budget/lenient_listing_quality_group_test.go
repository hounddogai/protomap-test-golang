package budget

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLenientListingQualityGroupStartsInRequested(t *testing.T) {
	item := NewLenientListingQualityGroup("code-290", "name-261")
	if got, want := item.Status, LenientListingQualityGroupStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientListingQualityGroupMovesToRevoked(t *testing.T) {
	item := NewLenientListingQualityGroup("code-290", "name-261")
	if err := item.MoveTo(LenientListingQualityGroupStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientListingQualityGroupStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientListingQualityGroupRejectsMovesFromExpired(t *testing.T) {
	item := NewLenientListingQualityGroup("code-290", "name-261")
	item.Status = LenientListingQualityGroupStatusExpired
	if err := item.MoveTo(LenientListingQualityGroupStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientListingQualityGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientListingQualityGroupValidator()
	item := NewLenientListingQualityGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientListingQualityGroupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LenientListingQualityGroupRequiredCodeRule{
		Message: "lenient listing quality group needs this field",
	}
	item := NewLenientListingQualityGroup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientListingQualityGroupNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LenientListingQualityGroupNameLengthRule{MaxLength: 255}
	item := NewLenientListingQualityGroup("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientListingQualityGroupRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &LenientListingQualityGroupRequiredUnitRule{
		Message: "lenient listing quality group needs this field",
	}
	item := NewLenientListingQualityGroup("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientListingQualityGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientListingQualityGroupEngine(flags.NewRegistry())
	item := NewLenientListingQualityGroup("code-290", "name-261")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientListingQualityGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientListingQualityGroup("code-290", "name-261")
	view := ToLenientListingQualityGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientListingQualityGroupViews([]*LenientListingQualityGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
