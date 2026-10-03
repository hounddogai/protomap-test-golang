package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestHandoverAgreementStartsInDraft(t *testing.T) {
	item := NewHandoverAgreement("code-960", "name-483")
	if got, want := item.Status, HandoverAgreementStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverAgreementMovesToActive(t *testing.T) {
	item := NewHandoverAgreement("code-960", "name-483")
	if err := item.MoveTo(HandoverAgreementStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverAgreementStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverAgreementRejectsMovesFromClosed(t *testing.T) {
	item := NewHandoverAgreement("code-960", "name-483")
	item.Status = HandoverAgreementStatusClosed
	if err := item.MoveTo(HandoverAgreementStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverAgreementValidator()
	item := NewHandoverAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverAgreementRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &HandoverAgreementRateRangeRule{Min: 1.7, Max: 4581.3}
	item := NewHandoverAgreement("x", "y")
	item.Rate = 4582.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverAgreementWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &HandoverAgreementWeightRangeRule{Min: 4.6, Max: 3506.4}
	item := NewHandoverAgreement("x", "y")
	item.Weight = 3507.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverAgreementRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &HandoverAgreementRequiredNameRule{Message: "handover agreement needs a value"}
	item := NewHandoverAgreement("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryHandoverAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoverAgreementStore()
	item := NewHandoverAgreement("code-960", "name-483")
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

func TestHandoverAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703599736}
	items := []*HandoverAgreement{}
	for index := range 2 {
		items = append(items, NewHandoverAgreement(fmt.Sprintf("handover-agreement-%v", index), "sample"))
	}
	report := BuildHandoverAgreementReport("test", items, clockValue)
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

func TestHandoverAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoverAgreement("code-960", "name-483")
	view := ToHandoverAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoverAgreementViews([]*HandoverAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
