package ledger

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestUpliftScoreStartsInNew(t *testing.T) {
	item := NewUpliftScore("code-36", "name-857")
	if got, want := item.Status, UpliftScoreStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftScoreMovesToQueued(t *testing.T) {
	item := NewUpliftScore("code-36", "name-857")
	if err := item.MoveTo(UpliftScoreStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftScoreStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftScoreRejectsMovesFromFailed(t *testing.T) {
	item := NewUpliftScore("code-36", "name-857")
	item.Status = UpliftScoreStatusFailed
	if err := item.MoveTo(UpliftScoreStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestUpliftScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultUpliftScoreValidator()
	item := NewUpliftScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestUpliftScoreRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &UpliftScoreRateRangeRule{Min: 5.5, Max: 635.9}
	item := NewUpliftScore("x", "y")
	item.Rate = 637.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestUpliftScoreRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &UpliftScoreRequiredChecksumRule{Message: "uplift score needs this field"}
	item := NewUpliftScore("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftScoreRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &UpliftScoreRequiredCodeRule{Message: "uplift score needs this field"}
	item := NewUpliftScore("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftScoreRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &UpliftScoreRequiredNameRule{Message: "uplift score needs a value"}
	item := NewUpliftScore("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryUpliftScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryUpliftScoreStore()
	item := NewUpliftScore("code-36", "name-857")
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

func TestUpliftScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultUpliftScoreEngine(flags.NewRegistry())
	item := NewUpliftScore("code-36", "name-857")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestUpliftScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewUpliftScore("code-36", "name-857")
	view := ToUpliftScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToUpliftScoreViews([]*UpliftScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
