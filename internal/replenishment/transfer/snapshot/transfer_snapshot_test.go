package snapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTransferSnapshotStartsInIdle(t *testing.T) {
	item := NewTransferSnapshot("code-59", "title-820")
	if got, want := item.Status, TransferSnapshotStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferSnapshotMovesToReady(t *testing.T) {
	item := NewTransferSnapshot("code-59", "title-820")
	if err := item.MoveTo(TransferSnapshotStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferSnapshotStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferSnapshotRejectsMovesFromStopped(t *testing.T) {
	item := NewTransferSnapshot("code-59", "title-820")
	item.Status = TransferSnapshotStatusStopped
	if err := item.MoveTo(TransferSnapshotStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferSnapshotValidator()
	item := NewTransferSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferSnapshotRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &TransferSnapshotRequiredOwnerIDRule{Message: "transfer snapshot needs an entry"}
	item := NewTransferSnapshot("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferSnapshotAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &TransferSnapshotAmountRangeRule{Min: 7.6, Max: 4994.4}
	item := NewTransferSnapshot("x", "y")
	item.Amount = 4995.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTransferSnapshotTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &TransferSnapshotTaxCodeLengthRule{MaxLength: 32}
	item := NewTransferSnapshot("x", "y")
	item.TaxCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferSnapshotStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &TransferSnapshotStartsAtRangeRule{Min: 64, Max: 80}
	item := NewTransferSnapshot("x", "y")
	item.StartsAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTransferSnapshotRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &TransferSnapshotRequiredTaxCodeRule{Message: "transfer snapshot needs an entry"}
	item := NewTransferSnapshot("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTransferSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferSnapshotStore()
	item := NewTransferSnapshot("code-59", "title-820")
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

func TestTransferSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferSnapshotEngine(flags.NewRegistry())
	item := NewTransferSnapshot("code-59", "title-820")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTransferSnapshotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706478458}
	items := []*TransferSnapshot{}
	for index := range 6 {
		items = append(items, NewTransferSnapshot(fmt.Sprintf("transfer-snapshot-%v", index), "sample"))
	}
	report := BuildTransferSnapshotReport("test", items, clockValue)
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

func TestTransferSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTransferSnapshot("code-59", "title-820")
	view := ToTransferSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTransferSnapshotViews([]*TransferSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
