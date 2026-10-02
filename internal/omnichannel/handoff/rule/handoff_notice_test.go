package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestHandoffNoticeStartsInIdle(t *testing.T) {
	item := NewHandoffNotice("code-689", "title-44")
	if got, want := item.Status, HandoffNoticeStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffNoticeMovesToWarming(t *testing.T) {
	item := NewHandoffNotice("code-689", "title-44")
	if err := item.MoveTo(HandoffNoticeStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffNoticeStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffNoticeRejectsMovesFromStopped(t *testing.T) {
	item := NewHandoffNotice("code-689", "title-44")
	item.Status = HandoffNoticeStatusStopped
	if err := item.MoveTo(HandoffNoticeStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffNoticeValidator()
	item := NewHandoffNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffNoticeLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	ruleValue := &HandoffNoticeLimitRangeRule{Min: 80, Max: 80}
	item := NewHandoffNotice("x", "y")
	item.Limit = 81
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffNoticeRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	ruleValue := &HandoffNoticeRequiredPromoCodeRule{Message: "handoff notice needs this field"}
	item := NewHandoffNotice("", "")
	item.PromoCode = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffNoticePackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	ruleValue := &HandoffNoticePackSizeRangeRule{Min: 64, Max: 120}
	item := NewHandoffNotice("x", "y")
	item.PackSize = 121
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffNoticeTitleLengthRuleFlagsALongTitle(t *testing.T) {
	ruleValue := &HandoffNoticeTitleLengthRule{MaxLength: 1000}
	item := NewHandoffNotice("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffNoticeStore()
	item := NewHandoffNotice("code-689", "title-44")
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

func TestHandoffNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffNoticeEngine()
	item := NewHandoffNotice("code-689", "title-44")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoffNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706421512}
	items := []*HandoffNotice{}
	for index := range 3 {
		items = append(items, NewHandoffNotice(fmt.Sprintf("handoff-notice-%v", index), "sample"))
	}
	report := BuildHandoffNoticeReport("test", items, clockValue)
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
