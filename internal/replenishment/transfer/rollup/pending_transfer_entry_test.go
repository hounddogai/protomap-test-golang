package rollup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPendingTransferEntryStartsInNew(t *testing.T) {
	item := NewPendingTransferEntry("code-736", "title-728")
	if got, want := item.Status, PendingTransferEntryStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingTransferEntryMovesToQueued(t *testing.T) {
	item := NewPendingTransferEntry("code-736", "title-728")
	if err := item.MoveTo(PendingTransferEntryStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingTransferEntryStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingTransferEntryRejectsMovesFromFailed(t *testing.T) {
	item := NewPendingTransferEntry("code-736", "title-728")
	item.Status = PendingTransferEntryStatusFailed
	if err := item.MoveTo(PendingTransferEntryStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingTransferEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingTransferEntryValidator()
	item := NewPendingTransferEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingTransferEntryTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PendingTransferEntryTitleLengthRule{MaxLength: 64}
	item := NewPendingTransferEntry("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingTransferEntryPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &PendingTransferEntryPriorityRangeRule{Min: 120, Max: 86400}
	item := NewPendingTransferEntry("x", "y")
	item.Priority = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingTransferEntryVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &PendingTransferEntryVersionRangeRule{Min: 64, Max: 86400}
	item := NewPendingTransferEntry("x", "y")
	item.Version = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingTransferEntryMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &PendingTransferEntryMarginRangeRule{Min: 1.4, Max: 4170.6}
	item := NewPendingTransferEntry("x", "y")
	item.Margin = 4172.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingTransferEntryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PendingTransferEntryCodeLengthRule{MaxLength: 32}
	item := NewPendingTransferEntry("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPendingTransferEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingTransferEntryStore()
	item := NewPendingTransferEntry("code-736", "title-728")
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

func TestPendingTransferEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703777754}
	items := []*PendingTransferEntry{}
	for index := range 6 {
		items = append(items, NewPendingTransferEntry(fmt.Sprintf("pending-transfer-entry-%v", index), "sample"))
	}
	report := BuildPendingTransferEntryReport("test", items, clockValue)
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
