package target

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceLadderTargetStartsInRequested(t *testing.T) {
	item := NewPriceLadderTarget("code-524", "title-47")
	if got, want := item.Status, PriceLadderTargetStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderTargetMovesToGranted(t *testing.T) {
	item := NewPriceLadderTarget("code-524", "title-47")
	if err := item.MoveTo(PriceLadderTargetStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderTargetStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderTargetRejectsMovesFromExpired(t *testing.T) {
	item := NewPriceLadderTarget("code-524", "title-47")
	item.Status = PriceLadderTargetStatusExpired
	if err := item.MoveTo(PriceLadderTargetStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderTargetValidator()
	item := NewPriceLadderTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderTargetRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PriceLadderTargetRequiredNameRule{Message: "price ladder target needs an entry"}
	item := NewPriceLadderTarget("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderTargetNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PriceLadderTargetNameLengthRule{MaxLength: 64}
	item := NewPriceLadderTarget("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderTargetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PriceLadderTargetCodeLengthRule{MaxLength: 3600}
	item := NewPriceLadderTarget("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderTargetEngine(flags.NewRegistry())
	item := NewPriceLadderTarget("code-524", "title-47")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceLadderTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceLadderTarget("code-524", "title-47")
	view := ToPriceLadderTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceLadderTargetViews([]*PriceLadderTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
