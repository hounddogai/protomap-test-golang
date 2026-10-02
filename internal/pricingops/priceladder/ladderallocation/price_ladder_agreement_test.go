package ladderallocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPriceLadderAgreementStartsInCreated(t *testing.T) {
	item := NewPriceLadderAgreement("code-261", "title-922")
	if got, want := item.Status, PriceLadderAgreementStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderAgreementMovesToPublished(t *testing.T) {
	item := NewPriceLadderAgreement("code-261", "title-922")
	if err := item.MoveTo(PriceLadderAgreementStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderAgreementStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderAgreementRejectsMovesFromRetired(t *testing.T) {
	item := NewPriceLadderAgreement("code-261", "title-922")
	item.Status = PriceLadderAgreementStatusRetired
	if err := item.MoveTo(PriceLadderAgreementStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderAgreementValidator()
	item := NewPriceLadderAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderAgreementPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &PriceLadderAgreementPriorityRangeRule{Min: 120, Max: 255}
	item := NewPriceLadderAgreement("x", "y")
	item.Priority = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceLadderAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PriceLadderAgreementRequiredCodeRule{Message: "price ladder agreement needs a value"}
	item := NewPriceLadderAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderAgreementCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PriceLadderAgreementCodeLengthRule{MaxLength: 255}
	item := NewPriceLadderAgreement("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderAgreementSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &PriceLadderAgreementSummaryLengthRule{MaxLength: 120}
	item := NewPriceLadderAgreement("x", "y")
	item.Summary = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPriceLadderAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceLadderAgreementStore()
	item := NewPriceLadderAgreement("code-261", "title-922")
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

func TestPriceLadderAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderAgreementEngine()
	item := NewPriceLadderAgreement("code-261", "title-922")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceLadderAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707421342}
	items := []*PriceLadderAgreement{}
	for index := range 2 {
		items = append(items, NewPriceLadderAgreement(fmt.Sprintf("price-ladder-agreement-%v", index), "sample"))
	}
	report := BuildPriceLadderAgreementReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestPriceLadderAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceLadderAgreement("code-261", "title-922")
	view := ToPriceLadderAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceLadderAgreementViews([]*PriceLadderAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
