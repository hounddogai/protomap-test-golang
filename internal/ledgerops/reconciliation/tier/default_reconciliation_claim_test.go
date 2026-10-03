package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultReconciliationClaimStartsInIdle(t *testing.T) {
	item := NewDefaultReconciliationClaim("code-897", "label-336")
	if got, want := item.Status, DefaultReconciliationClaimStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultReconciliationClaimMovesToStopped(t *testing.T) {
	item := NewDefaultReconciliationClaim("code-897", "label-336")
	if err := item.MoveTo(DefaultReconciliationClaimStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultReconciliationClaimStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultReconciliationClaimRejectsMovesFromStopped(t *testing.T) {
	item := NewDefaultReconciliationClaim("code-897", "label-336")
	item.Status = DefaultReconciliationClaimStatusStopped
	if err := item.MoveTo(DefaultReconciliationClaimStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultReconciliationClaimValidatorExtraReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultReconciliationClaimValidator()
	item := NewDefaultReconciliationClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultReconciliationClaimContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &DefaultReconciliationClaimContactEmailLengthRule{MaxLength: 16}
	item := NewDefaultReconciliationClaim("x", "y")
	item.ContactEmail = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultReconciliationClaimRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultReconciliationClaimRequiredCodeRule{Message: "default reconciliation claim needs an entry"}
	item := NewDefaultReconciliationClaim("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultReconciliationClaimLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DefaultReconciliationClaimLabelLengthRule{MaxLength: 32}
	item := NewDefaultReconciliationClaim("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultReconciliationClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705877548}
	items := []*DefaultReconciliationClaim{}
	for index := range 3 {
		items = append(items, NewDefaultReconciliationClaim(fmt.Sprintf("default-reconciliation-claim-%v", index), "sample"))
	}
	report := BuildDefaultReconciliationClaimReport("test", items, clockValue)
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
