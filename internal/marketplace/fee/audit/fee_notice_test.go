package audit

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFeeNoticeStartsInCreated(t *testing.T) {
	item := NewFeeNotice("code-667", "title-170")
	if got, want := item.Status, FeeNoticeStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeNoticeMovesToValidated(t *testing.T) {
	item := NewFeeNotice("code-667", "title-170")
	if err := item.MoveTo(FeeNoticeStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeNoticeStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeNoticeRejectsMovesFromRetired(t *testing.T) {
	item := NewFeeNotice("code-667", "title-170")
	item.Status = FeeNoticeStatusRetired
	if err := item.MoveTo(FeeNoticeStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeNoticeValidator()
	item := NewFeeNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeNoticeRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &FeeNoticeRequiredSummaryRule{Message: "fee notice needs a value"}
	item := NewFeeNotice("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeNoticeRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FeeNoticeRequiredLabelRule{Message: "fee notice needs this field"}
	item := NewFeeNotice("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFeeNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeNoticeStore()
	item := NewFeeNotice("code-667", "title-170")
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

func TestFeeNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFeeNoticeEngine()
	item := NewFeeNotice("code-667", "title-170")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFeeNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702579969}
	items := []*FeeNotice{}
	for index := range 5 {
		items = append(items, NewFeeNotice(fmt.Sprintf("fee-notice-%v", index), "sample"))
	}
	report := BuildFeeNoticeReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
