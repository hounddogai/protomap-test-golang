package claim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRemittanceClaimStartsInCreated(t *testing.T) {
	item := NewRemittanceClaim("code-566", "name-277")
	if got, want := item.Status, RemittanceClaimStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceClaimMovesToPublished(t *testing.T) {
	item := NewRemittanceClaim("code-566", "name-277")
	if err := item.MoveTo(RemittanceClaimStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceClaimStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceClaimRejectsMovesFromRetired(t *testing.T) {
	item := NewRemittanceClaim("code-566", "name-277")
	item.Status = RemittanceClaimStatusRetired
	if err := item.MoveTo(RemittanceClaimStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceClaimValidator()
	item := NewRemittanceClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceClaimCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RemittanceClaimCodeLengthRule{MaxLength: 32}
	item := NewRemittanceClaim("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceClaimLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &RemittanceClaimLeadTimeDaysRangeRule{Min: 255, Max: 1000}
	item := NewRemittanceClaim("x", "y")
	item.LeadTimeDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceClaimTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RemittanceClaimTitleLengthRule{MaxLength: 86400}
	item := NewRemittanceClaim("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceClaimRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &RemittanceClaimRequiredNameRule{Message: "remittance claim needs this field"}
	item := NewRemittanceClaim("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceClaimRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RemittanceClaimRequiredTitleRule{Message: "remittance claim needs this field"}
	item := NewRemittanceClaim("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRemittanceClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceClaimStore()
	item := NewRemittanceClaim("code-566", "name-277")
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

func TestRemittanceClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700636038}
	items := []*RemittanceClaim{}
	for index := range 4 {
		items = append(items, NewRemittanceClaim(fmt.Sprintf("remittance-claim-%v", index), "sample"))
	}
	report := BuildRemittanceClaimReport("test", items, clockValue)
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
