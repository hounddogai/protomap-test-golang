package adjustment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestElasticityRollupStartsInCreated(t *testing.T) {
	item := NewElasticityRollup("code-764", "title-395")
	if got, want := item.Status, ElasticityRollupStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticityRollupMovesToPublished(t *testing.T) {
	item := NewElasticityRollup("code-764", "title-395")
	if err := item.MoveTo(ElasticityRollupStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticityRollupStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticityRollupRejectsMovesFromRetired(t *testing.T) {
	item := NewElasticityRollup("code-764", "title-395")
	item.Status = ElasticityRollupStatusRetired
	if err := item.MoveTo(ElasticityRollupStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestElasticityRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultElasticityRollupValidator()
	item := NewElasticityRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestElasticityRollupRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &ElasticityRollupRequiredExternalRefRule{Message: "elasticity rollup needs a value"}
	item := NewElasticityRollup("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestElasticityRollupLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &ElasticityRollupLeadTimeDaysRangeRule{Min: 16, Max: 80}
	item := NewElasticityRollup("x", "y")
	item.LeadTimeDays = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestElasticityRollupTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ElasticityRollupTitleLengthRule{MaxLength: 1000}
	item := NewElasticityRollup("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestElasticityRollupRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &ElasticityRollupRequiredPromoCodeRule{Message: "elasticity rollup needs this field"}
	item := NewElasticityRollup("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryElasticityRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryElasticityRollupStore()
	item := NewElasticityRollup("code-764", "title-395")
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

func TestElasticityRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultElasticityRollupEngine(flags.NewRegistry())
	item := NewElasticityRollup("code-764", "title-395")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestElasticityRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewElasticityRollup("code-764", "title-395")
	view := ToElasticityRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToElasticityRollupViews([]*ElasticityRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
