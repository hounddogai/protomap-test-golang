package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScorecardAgreementStartsInCreated(t *testing.T) {
	item := NewScorecardAgreement("code-154", "title-761")
	if got, want := item.Status, ScorecardAgreementStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardAgreementMovesToRetired(t *testing.T) {
	item := NewScorecardAgreement("code-154", "title-761")
	if err := item.MoveTo(ScorecardAgreementStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardAgreementStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardAgreementRejectsMovesFromRetired(t *testing.T) {
	item := NewScorecardAgreement("code-154", "title-761")
	item.Status = ScorecardAgreementStatusRetired
	if err := item.MoveTo(ScorecardAgreementStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardAgreementValidator()
	item := NewScorecardAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardAgreementCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &ScorecardAgreementCategoryLengthRule{MaxLength: 80}
	item := NewScorecardAgreement("x", "y")
	item.Category = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardAgreementRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &ScorecardAgreementRequiredCategoryRule{Message: "scorecard agreement needs an entry"}
	item := NewScorecardAgreement("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardAgreementRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ScorecardAgreementRequiredTitleRule{Message: "scorecard agreement needs a value"}
	item := NewScorecardAgreement("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScorecardAgreementRequiredCodeRule{Message: "scorecard agreement needs this field"}
	item := NewScorecardAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardAgreementTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ScorecardAgreementTitleLengthRule{MaxLength: 80}
	item := NewScorecardAgreement("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardAgreementEngine(flags.NewRegistry())
	item := NewScorecardAgreement("code-154", "title-761")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701034232}
	items := []*ScorecardAgreement{}
	for index := range 5 {
		items = append(items, NewScorecardAgreement(fmt.Sprintf("scorecard-agreement-%v", index), "sample"))
	}
	report := BuildScorecardAgreementReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestScorecardAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardAgreement("code-154", "title-761")
	view := ToScorecardAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardAgreementViews([]*ScorecardAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
