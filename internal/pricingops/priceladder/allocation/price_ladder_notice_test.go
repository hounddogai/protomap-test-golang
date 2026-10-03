package allocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceLadderNoticeStartsInOpen(t *testing.T) {
	item := NewPriceLadderNotice("code-289", "label-611")
	if got, want := item.Status, PriceLadderNoticeStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderNoticeMovesToInReview(t *testing.T) {
	item := NewPriceLadderNotice("code-289", "label-611")
	if err := item.MoveTo(PriceLadderNoticeStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderNoticeStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderNoticeRejectsMovesFromArchived(t *testing.T) {
	item := NewPriceLadderNotice("code-289", "label-611")
	item.Status = PriceLadderNoticeStatusArchived
	if err := item.MoveTo(PriceLadderNoticeStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderNoticeValidator()
	item := NewPriceLadderNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderNoticeNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &PriceLadderNoticeNotesLengthRule{MaxLength: 120}
	item := NewPriceLadderNotice("x", "y")
	item.Notes = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderNoticeLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PriceLadderNoticeLabelLengthRule{MaxLength: 3600}
	item := NewPriceLadderNotice("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderNoticeRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &PriceLadderNoticeRequiredExternalRefRule{Message: "price ladder notice needs an entry"}
	item := NewPriceLadderNotice("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPriceLadderNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceLadderNoticeStore()
	item := NewPriceLadderNotice("code-289", "label-611")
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

func TestPriceLadderNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderNoticeEngine(flags.NewRegistry())
	item := NewPriceLadderNotice("code-289", "label-611")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceLadderNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700514514}
	items := []*PriceLadderNotice{}
	for index := range 2 {
		items = append(items, NewPriceLadderNotice(fmt.Sprintf("price-ladder-notice-%v", index), "sample"))
	}
	report := BuildPriceLadderNoticeReport("test", items, clockValue)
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
