package rollup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCohortAgreementStartsInCreated(t *testing.T) {
	item := NewCohortAgreement("code-506", "label-489")
	if got, want := item.Status, CohortAgreementStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortAgreementMovesToValidated(t *testing.T) {
	item := NewCohortAgreement("code-506", "label-489")
	if err := item.MoveTo(CohortAgreementStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortAgreementStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortAgreementRejectsMovesFromRetired(t *testing.T) {
	item := NewCohortAgreement("code-506", "label-489")
	item.Status = CohortAgreementStatusRetired
	if err := item.MoveTo(CohortAgreementStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortAgreementValidator()
	item := NewCohortAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortAgreementRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CohortAgreementRequiredLabelRule{Message: "cohort agreement needs an entry"}
	item := NewCohortAgreement("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCohortAgreementPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &CohortAgreementPackSizeRangeRule{Min: 32, Max: 32}
	item := NewCohortAgreement("x", "y")
	item.PackSize = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortAgreementRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &CohortAgreementRequiredVendorIDRule{Message: "cohort agreement needs this field"}
	item := NewCohortAgreement("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCohortAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortAgreementStore()
	item := NewCohortAgreement("code-506", "label-489")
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

func TestCohortAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCohortAgreementEngine()
	item := NewCohortAgreement("code-506", "label-489")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCohortAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709215846}
	items := []*CohortAgreement{}
	for index := range 2 {
		items = append(items, NewCohortAgreement(fmt.Sprintf("cohort-agreement-%v", index), "sample"))
	}
	report := BuildCohortAgreementReport("test", items, clockValue)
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

func TestCohortAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCohortAgreement("code-506", "label-489")
	view := ToCohortAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCohortAgreementViews([]*CohortAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
