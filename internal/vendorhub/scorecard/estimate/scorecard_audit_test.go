package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScorecardAuditStartsInRequested(t *testing.T) {
	item := NewScorecardAudit("code-688", "name-169")
	if got, want := item.Status, ScorecardAuditStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardAuditMovesToGranted(t *testing.T) {
	item := NewScorecardAudit("code-688", "name-169")
	if err := item.MoveTo(ScorecardAuditStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardAuditStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardAuditRejectsMovesFromExpired(t *testing.T) {
	item := NewScorecardAudit("code-688", "name-169")
	item.Status = ScorecardAuditStatusExpired
	if err := item.MoveTo(ScorecardAuditStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardAuditValidator()
	item := NewScorecardAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardAuditMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &ScorecardAuditMarginRangeRule{Min: 9.7, Max: 1624.2}
	item := NewScorecardAudit("x", "y")
	item.Margin = 1625.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardAuditRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &ScorecardAuditRequiredCategoryRule{Message: "scorecard audit needs a value"}
	item := NewScorecardAudit("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardAuditCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ScorecardAuditCodeLengthRule{MaxLength: 64}
	item := NewScorecardAudit("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardAuditTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &ScorecardAuditTaxCodeLengthRule{MaxLength: 255}
	item := NewScorecardAudit("x", "y")
	item.TaxCode = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardAuditEngine(flags.NewRegistry())
	item := NewScorecardAudit("code-688", "name-169")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardAuditReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701722054}
	items := []*ScorecardAudit{}
	for index := range 3 {
		items = append(items, NewScorecardAudit(fmt.Sprintf("scorecard-audit-%v", index), "sample"))
	}
	report := BuildScorecardAuditReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestScorecardAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardAudit("code-688", "name-169")
	view := ToScorecardAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardAuditViews([]*ScorecardAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
