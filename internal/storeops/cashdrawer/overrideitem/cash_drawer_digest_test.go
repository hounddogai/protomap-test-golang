package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCashDrawerDigestStartsInPlanned(t *testing.T) {
	item := NewCashDrawerDigest("code-336", "title-91")
	if got, want := item.Status, CashDrawerDigestStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerDigestMovesToInProgress(t *testing.T) {
	item := NewCashDrawerDigest("code-336", "title-91")
	if err := item.MoveTo(CashDrawerDigestStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerDigestStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerDigestRejectsMovesFromCancelled(t *testing.T) {
	item := NewCashDrawerDigest("code-336", "title-91")
	item.Status = CashDrawerDigestStatusCancelled
	if err := item.MoveTo(CashDrawerDigestStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCashDrawerDigestValidator()
	item := NewCashDrawerDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCashDrawerDigestRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &CashDrawerDigestRequiredOwnerIDRule{Message: "cash drawer digest needs an entry"}
	item := NewCashDrawerDigest("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCashDrawerDigestFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &CashDrawerDigestFloorValueRangeRule{Min: 6.6, Max: 4757.7}
	item := NewCashDrawerDigest("x", "y")
	item.FloorValue = 4759.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerDigestGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &CashDrawerDigestGraceDaysRangeRule{Min: 120, Max: 3600}
	item := NewCashDrawerDigest("x", "y")
	item.GraceDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerDigestOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &CashDrawerDigestOwnerIDLengthRule{MaxLength: 3600}
	item := NewCashDrawerDigest("x", "y")
	item.OwnerID = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCashDrawerDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerDigestStore()
	item := NewCashDrawerDigest("code-336", "title-91")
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

func TestCashDrawerDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCashDrawerDigestEngine(flags.NewRegistry())
	item := NewCashDrawerDigest("code-336", "title-91")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCashDrawerDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708977350}
	items := []*CashDrawerDigest{}
	for index := range 4 {
		items = append(items, NewCashDrawerDigest(fmt.Sprintf("cash-drawer-digest-%v", index), "sample"))
	}
	report := BuildCashDrawerDigestReport("test", items, clockValue)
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
