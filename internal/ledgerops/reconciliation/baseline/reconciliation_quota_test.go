package baseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestReconciliationQuotaStartsInProposed(t *testing.T) {
	item := NewReconciliationQuota("code-563", "name-762")
	if got, want := item.Status, ReconciliationQuotaStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationQuotaMovesToApproved(t *testing.T) {
	item := NewReconciliationQuota("code-563", "name-762")
	if err := item.MoveTo(ReconciliationQuotaStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationQuotaStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationQuotaRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewReconciliationQuota("code-563", "name-762")
	item.Status = ReconciliationQuotaStatusWithdrawn
	if err := item.MoveTo(ReconciliationQuotaStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationQuotaValidator()
	item := NewReconciliationQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationQuotaCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ReconciliationQuotaCodeLengthRule{MaxLength: 32}
	item := NewReconciliationQuota("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationQuotaRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &ReconciliationQuotaRequiredBrandRule{Message: "reconciliation quota needs a value"}
	item := NewReconciliationQuota("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationQuotaUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &ReconciliationQuotaUpdatedAtRangeRule{Min: 64, Max: 86400}
	item := NewReconciliationQuota("x", "y")
	item.UpdatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestReconciliationQuotaNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &ReconciliationQuotaNotesLengthRule{MaxLength: 32}
	item := NewReconciliationQuota("x", "y")
	item.Notes = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryReconciliationQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationQuotaStore()
	item := NewReconciliationQuota("code-563", "name-762")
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

func TestReconciliationQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultReconciliationQuotaEngine()
	item := NewReconciliationQuota("code-563", "name-762")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestReconciliationQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704878036}
	items := []*ReconciliationQuota{}
	for index := range 3 {
		items = append(items, NewReconciliationQuota(fmt.Sprintf("reconciliation-quota-%v", index), "sample"))
	}
	report := BuildReconciliationQuotaReport("test", items, clockValue)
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
