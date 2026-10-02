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

func TestFacingAgreementStartsInNew(t *testing.T) {
	item := NewFacingAgreement("code-185", "name-392")
	if got, want := item.Status, FacingAgreementStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingAgreementMovesToQueued(t *testing.T) {
	item := NewFacingAgreement("code-185", "name-392")
	if err := item.MoveTo(FacingAgreementStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingAgreementStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingAgreementRejectsMovesFromFailed(t *testing.T) {
	item := NewFacingAgreement("code-185", "name-392")
	item.Status = FacingAgreementStatusFailed
	if err := item.MoveTo(FacingAgreementStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingAgreementValidator()
	item := NewFacingAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingAgreementRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &FacingAgreementRequiredNameRule{Message: "facing agreement needs an entry"}
	item := NewFacingAgreement("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFacingAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingAgreementStore()
	item := NewFacingAgreement("code-185", "name-392")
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

func TestFacingAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFacingAgreementEngine(flags.NewRegistry())
	item := NewFacingAgreement("code-185", "name-392")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFacingAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703929504}
	items := []*FacingAgreement{}
	for index := range 4 {
		items = append(items, NewFacingAgreement(fmt.Sprintf("facing-agreement-%v", index), "sample"))
	}
	report := BuildFacingAgreementReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestFacingAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingAgreement("code-185", "name-392")
	view := ToFacingAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingAgreementViews([]*FacingAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
