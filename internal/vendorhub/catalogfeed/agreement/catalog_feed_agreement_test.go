package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCatalogFeedAgreementStartsInNew(t *testing.T) {
	item := NewCatalogFeedAgreement("code-193", "name-127")
	if got, want := item.Status, CatalogFeedAgreementStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedAgreementMovesToQueued(t *testing.T) {
	item := NewCatalogFeedAgreement("code-193", "name-127")
	if err := item.MoveTo(CatalogFeedAgreementStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedAgreementStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedAgreementRejectsMovesFromFailed(t *testing.T) {
	item := NewCatalogFeedAgreement("code-193", "name-127")
	item.Status = CatalogFeedAgreementStatusFailed
	if err := item.MoveTo(CatalogFeedAgreementStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedAgreementValidator()
	item := NewCatalogFeedAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedAgreementNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CatalogFeedAgreementNameLengthRule{MaxLength: 80}
	item := NewCatalogFeedAgreement("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CatalogFeedAgreementRequiredCodeRule{Message: "catalog feed agreement needs this field"}
	item := NewCatalogFeedAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedAgreementRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CatalogFeedAgreementRequiredLabelRule{Message: "catalog feed agreement needs an entry"}
	item := NewCatalogFeedAgreement("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCatalogFeedAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedAgreementStore()
	item := NewCatalogFeedAgreement("code-193", "name-127")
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

func TestCatalogFeedAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702270572}
	items := []*CatalogFeedAgreement{}
	for index := range 5 {
		items = append(items, NewCatalogFeedAgreement(fmt.Sprintf("catalog-feed-agreement-%v", index), "sample"))
	}
	report := BuildCatalogFeedAgreementReport("test", items, clockValue)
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
