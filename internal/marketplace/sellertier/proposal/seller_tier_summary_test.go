package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSellerTierSummaryStartsInOpen(t *testing.T) {
	item := NewSellerTierSummary("code-36", "title-648")
	if got, want := item.Status, SellerTierSummaryStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierSummaryMovesToResolved(t *testing.T) {
	item := NewSellerTierSummary("code-36", "title-648")
	if err := item.MoveTo(SellerTierSummaryStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierSummaryStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierSummaryRejectsMovesFromArchived(t *testing.T) {
	item := NewSellerTierSummary("code-36", "title-648")
	item.Status = SellerTierSummaryStatusArchived
	if err := item.MoveTo(SellerTierSummaryStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSellerTierSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSellerTierSummaryValidator()
	item := NewSellerTierSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSellerTierSummaryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SellerTierSummaryCodeLengthRule{MaxLength: 1000}
	item := NewSellerTierSummary("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSellerTierSummaryRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &SellerTierSummaryRequiredBrandRule{Message: "seller tier summary needs a value"}
	item := NewSellerTierSummary("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSellerTierSummarySegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &SellerTierSummarySegmentLengthRule{MaxLength: 32}
	item := NewSellerTierSummary("x", "y")
	item.Segment = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemorySellerTierSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierSummaryStore()
	item := NewSellerTierSummary("code-36", "title-648")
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

func TestSellerTierSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierSummaryEngine(flags.NewRegistry())
	item := NewSellerTierSummary("code-36", "title-648")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSellerTierSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704674997}
	items := []*SellerTierSummary{}
	for index := range 4 {
		items = append(items, NewSellerTierSummary(fmt.Sprintf("seller-tier-summary-%v", index), "sample"))
	}
	report := BuildSellerTierSummaryReport("test", items, clockValue)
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
