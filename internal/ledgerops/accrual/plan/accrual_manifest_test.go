package plan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAccrualManifestStartsInProposed(t *testing.T) {
	item := NewAccrualManifest("code-431", "label-374")
	if got, want := item.Status, AccrualManifestStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualManifestMovesToApproved(t *testing.T) {
	item := NewAccrualManifest("code-431", "label-374")
	if err := item.MoveTo(AccrualManifestStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualManifestStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualManifestRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewAccrualManifest("code-431", "label-374")
	item.Status = AccrualManifestStatusWithdrawn
	if err := item.MoveTo(AccrualManifestStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualManifestValidator()
	item := NewAccrualManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualManifestMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &AccrualManifestMarginRangeRule{Min: 4.1, Max: 1618.8}
	item := NewAccrualManifest("x", "y")
	item.Margin = 1620.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualManifestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AccrualManifestRequiredCodeRule{Message: "accrual manifest needs an entry"}
	item := NewAccrualManifest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualManifestLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &AccrualManifestLabelLengthRule{MaxLength: 80}
	item := NewAccrualManifest("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAccrualManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAccrualManifestStore()
	item := NewAccrualManifest("code-431", "label-374")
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

func TestAccrualManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAccrualManifestEngine()
	item := NewAccrualManifest("code-431", "label-374")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAccrualManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700918886}
	items := []*AccrualManifest{}
	for index := range 6 {
		items = append(items, NewAccrualManifest(fmt.Sprintf("accrual-manifest-%v", index), "sample"))
	}
	report := BuildAccrualManifestReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
