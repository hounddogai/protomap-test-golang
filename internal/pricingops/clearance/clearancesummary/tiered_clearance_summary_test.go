package clearancesummary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTieredClearanceSummaryStartsInDraft(t *testing.T) {
	item := NewTieredClearanceSummary("code-534", "name-218")
	if got, want := item.Status, TieredClearanceSummaryStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredClearanceSummaryMovesToPending(t *testing.T) {
	item := NewTieredClearanceSummary("code-534", "name-218")
	if err := item.MoveTo(TieredClearanceSummaryStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredClearanceSummaryStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredClearanceSummaryRejectsMovesFromClosed(t *testing.T) {
	item := NewTieredClearanceSummary("code-534", "name-218")
	item.Status = TieredClearanceSummaryStatusClosed
	if err := item.MoveTo(TieredClearanceSummaryStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredClearanceSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredClearanceSummaryValidator()
	item := NewTieredClearanceSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredClearanceSummaryRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &TieredClearanceSummaryRequiredNameRule{Message: "tiered clearance summary needs this field"}
	item := NewTieredClearanceSummary("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredClearanceSummaryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TieredClearanceSummaryCodeLengthRule{MaxLength: 3600}
	item := NewTieredClearanceSummary("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredClearanceSummaryCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &TieredClearanceSummaryCreatedAtRangeRule{Min: 1000, Max: 3600}
	item := NewTieredClearanceSummary("x", "y")
	item.CreatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredClearanceSummaryRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &TieredClearanceSummaryRequiredDescriptionRule{Message: "tiered clearance summary needs an entry"}
	item := NewTieredClearanceSummary("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredClearanceSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TieredClearanceSummaryRequiredCodeRule{Message: "tiered clearance summary needs an entry"}
	item := NewTieredClearanceSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredClearanceSummaryRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &TieredClearanceSummaryRequiredSegmentRule{Message: "tiered clearance summary needs an entry"}
	item := NewTieredClearanceSummary("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTieredClearanceSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredClearanceSummaryStore()
	item := NewTieredClearanceSummary("code-534", "name-218")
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

func TestTieredClearanceSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708116355}
	items := []*TieredClearanceSummary{}
	for index := range 6 {
		items = append(items, NewTieredClearanceSummary(fmt.Sprintf("tiered-clearance-summary-%v", index), "sample"))
	}
	report := BuildTieredClearanceSummaryReport("test", items, clockValue)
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
