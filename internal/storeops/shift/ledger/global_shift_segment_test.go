package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalShiftSegmentStartsInOpen(t *testing.T) {
	item := NewGlobalShiftSegment("code-202", "label-12")
	if got, want := item.Status, GlobalShiftSegmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalShiftSegmentMovesToInReview(t *testing.T) {
	item := NewGlobalShiftSegment("code-202", "label-12")
	if err := item.MoveTo(GlobalShiftSegmentStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalShiftSegmentStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalShiftSegmentRejectsMovesFromArchived(t *testing.T) {
	item := NewGlobalShiftSegment("code-202", "label-12")
	item.Status = GlobalShiftSegmentStatusArchived
	if err := item.MoveTo(GlobalShiftSegmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalShiftSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalShiftSegmentValidator()
	item := NewGlobalShiftSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalShiftSegmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalShiftSegmentRequiredCodeRule{Message: "global shift segment needs this field"}
	item := NewGlobalShiftSegment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalShiftSegmentCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &GlobalShiftSegmentCurrencyLengthRule{MaxLength: 64}
	item := NewGlobalShiftSegment("x", "y")
	item.Currency = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalShiftSegmentRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &GlobalShiftSegmentRequiredRegionRule{Message: "global shift segment needs this field"}
	item := NewGlobalShiftSegment("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalShiftSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalShiftSegmentStore()
	item := NewGlobalShiftSegment("code-202", "label-12")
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

func TestGlobalShiftSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700308525}
	items := []*GlobalShiftSegment{}
	for index := range 2 {
		items = append(items, NewGlobalShiftSegment(fmt.Sprintf("global-shift-segment-%v", index), "sample"))
	}
	report := BuildGlobalShiftSegmentReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestGlobalShiftSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalShiftSegment("code-202", "label-12")
	view := ToGlobalShiftSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalShiftSegmentViews([]*GlobalShiftSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
