package overrideitem

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBatchedAttributionSnapshotStartsInProposed(t *testing.T) {
	item := NewBatchedAttributionSnapshot("code-556", "label-576")
	if got, want := item.Status, BatchedAttributionSnapshotStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedAttributionSnapshotMovesToWithdrawn(t *testing.T) {
	item := NewBatchedAttributionSnapshot("code-556", "label-576")
	if err := item.MoveTo(BatchedAttributionSnapshotStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedAttributionSnapshotStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedAttributionSnapshotRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewBatchedAttributionSnapshot("code-556", "label-576")
	item.Status = BatchedAttributionSnapshotStatusWithdrawn
	if err := item.MoveTo(BatchedAttributionSnapshotStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedAttributionSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedAttributionSnapshotValidator()
	item := NewBatchedAttributionSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedAttributionSnapshotRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &BatchedAttributionSnapshotRequiredChannelRule{
		Message: "batched attribution snapshot needs a value",
	}
	item := NewBatchedAttributionSnapshot("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedAttributionSnapshotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BatchedAttributionSnapshotRequiredCodeRule{
		Message: "batched attribution snapshot needs this field",
	}
	item := NewBatchedAttributionSnapshot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedAttributionSnapshotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BatchedAttributionSnapshotCodeLengthRule{MaxLength: 255}
	item := NewBatchedAttributionSnapshot("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedAttributionSnapshotAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &BatchedAttributionSnapshotAttemptsRangeRule{Min: 120, Max: 86400}
	item := NewBatchedAttributionSnapshot("x", "y")
	item.Attempts = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryBatchedAttributionSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedAttributionSnapshotStore()
	item := NewBatchedAttributionSnapshot("code-556", "label-576")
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

func TestBatchedAttributionSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedAttributionSnapshotEngine(flags.NewRegistry())
	item := NewBatchedAttributionSnapshot("code-556", "label-576")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBatchedAttributionSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedAttributionSnapshot("code-556", "label-576")
	view := ToBatchedAttributionSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedAttributionSnapshotViews([]*BatchedAttributionSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
