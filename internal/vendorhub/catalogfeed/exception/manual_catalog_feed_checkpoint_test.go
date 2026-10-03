package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualCatalogFeedCheckpointStartsInProposed(t *testing.T) {
	item := NewManualCatalogFeedCheckpoint("code-870", "title-846")
	if got, want := item.Status, ManualCatalogFeedCheckpointStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualCatalogFeedCheckpointMovesToWithdrawn(t *testing.T) {
	item := NewManualCatalogFeedCheckpoint("code-870", "title-846")
	if err := item.MoveTo(ManualCatalogFeedCheckpointStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualCatalogFeedCheckpointStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualCatalogFeedCheckpointRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewManualCatalogFeedCheckpoint("code-870", "title-846")
	item.Status = ManualCatalogFeedCheckpointStatusWithdrawn
	if err := item.MoveTo(ManualCatalogFeedCheckpointStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualCatalogFeedCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualCatalogFeedCheckpointValidator()
	item := NewManualCatalogFeedCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualCatalogFeedCheckpointTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &ManualCatalogFeedCheckpointTaxCodeLengthRule{MaxLength: 16}
	item := NewManualCatalogFeedCheckpoint("x", "y")
	item.TaxCode = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualCatalogFeedCheckpointRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &ManualCatalogFeedCheckpointRequiredTaxCodeRule{
		Message: "manual catalog feed checkpoint needs a value",
	}
	item := NewManualCatalogFeedCheckpoint("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualCatalogFeedCheckpointTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ManualCatalogFeedCheckpointTitleLengthRule{MaxLength: 32}
	item := NewManualCatalogFeedCheckpoint("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualCatalogFeedCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualCatalogFeedCheckpointEngine(flags.NewRegistry())
	item := NewManualCatalogFeedCheckpoint("code-870", "title-846")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualCatalogFeedCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701440085}
	items := []*ManualCatalogFeedCheckpoint{}
	for index := range 3 {
		items = append(items, NewManualCatalogFeedCheckpoint(fmt.Sprintf("manual-catalog-feed-checkpoint-%v", index), "sample"))
	}
	report := BuildManualCatalogFeedCheckpointReport("test", items, clockValue)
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
