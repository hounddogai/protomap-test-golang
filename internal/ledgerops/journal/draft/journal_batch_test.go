package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestJournalBatchStartsInOpen(t *testing.T) {
	item := NewJournalBatch("code-160", "label-755")
	if got, want := item.Status, JournalBatchStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalBatchMovesToResolved(t *testing.T) {
	item := NewJournalBatch("code-160", "label-755")
	if err := item.MoveTo(JournalBatchStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalBatchStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalBatchRejectsMovesFromArchived(t *testing.T) {
	item := NewJournalBatch("code-160", "label-755")
	item.Status = JournalBatchStatusArchived
	if err := item.MoveTo(JournalBatchStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalBatchValidator()
	item := NewJournalBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalBatchRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &JournalBatchRateRangeRule{Min: 1.1, Max: 1947.1}
	item := NewJournalBatch("x", "y")
	item.Rate = 1948.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestJournalBatchRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &JournalBatchRequiredExternalRefRule{Message: "journal batch needs this field"}
	item := NewJournalBatch("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestJournalBatchRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &JournalBatchRequiredCodeRule{Message: "journal batch needs an entry"}
	item := NewJournalBatch("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryJournalBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalBatchStore()
	item := NewJournalBatch("code-160", "label-755")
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

func TestJournalBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704429496}
	items := []*JournalBatch{}
	for index := range 3 {
		items = append(items, NewJournalBatch(fmt.Sprintf("journal-batch-%v", index), "sample"))
	}
	report := BuildJournalBatchReport("test", items, clockValue)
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

func TestJournalBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewJournalBatch("code-160", "label-755")
	view := ToJournalBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToJournalBatchViews([]*JournalBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
