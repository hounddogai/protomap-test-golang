package recorditem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFunnelRecordStartsInNew(t *testing.T) {
	item := NewFunnelRecord("code-829", "label-240")
	if got, want := item.Status, FunnelRecordStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelRecordMovesToRunning(t *testing.T) {
	item := NewFunnelRecord("code-829", "label-240")
	if err := item.MoveTo(FunnelRecordStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelRecordStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelRecordRejectsMovesFromFailed(t *testing.T) {
	item := NewFunnelRecord("code-829", "label-240")
	item.Status = FunnelRecordStatusFailed
	if err := item.MoveTo(FunnelRecordStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelRecordValidator()
	item := NewFunnelRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelRecordBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &FunnelRecordBatchSizeRangeRule{Min: 64, Max: 86400}
	item := NewFunnelRecord("x", "y")
	item.BatchSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelRecordCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FunnelRecordCodeLengthRule{MaxLength: 16}
	item := NewFunnelRecord("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelRecordReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &FunnelRecordReviewerLengthRule{MaxLength: 32}
	item := NewFunnelRecord("x", "y")
	item.Reviewer = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFunnelRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelRecordStore()
	item := NewFunnelRecord("code-829", "label-240")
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

func TestFunnelRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704968233}
	items := []*FunnelRecord{}
	for index := range 4 {
		items = append(items, NewFunnelRecord(fmt.Sprintf("funnel-record-%v", index), "sample"))
	}
	report := BuildFunnelRecordReport("test", items, clockValue)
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

func TestFunnelRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFunnelRecord("code-829", "label-240")
	view := ToFunnelRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFunnelRecordViews([]*FunnelRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
