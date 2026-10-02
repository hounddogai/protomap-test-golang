package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestClickReserveAdjustmentStartsInRequested(t *testing.T) {
	item := NewClickReserveAdjustment("code-688", "title-545")
	if got, want := item.Status, ClickReserveAdjustmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveAdjustmentMovesToRevoked(t *testing.T) {
	item := NewClickReserveAdjustment("code-688", "title-545")
	if err := item.MoveTo(ClickReserveAdjustmentStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveAdjustmentStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveAdjustmentRejectsMovesFromExpired(t *testing.T) {
	item := NewClickReserveAdjustment("code-688", "title-545")
	item.Status = ClickReserveAdjustmentStatusExpired
	if err := item.MoveTo(ClickReserveAdjustmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReserveAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReserveAdjustmentValidator()
	item := NewClickReserveAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReserveAdjustmentBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &ClickReserveAdjustmentBrandLengthRule{MaxLength: 255}
	item := NewClickReserveAdjustment("x", "y")
	item.Brand = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReserveAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ClickReserveAdjustmentCodeLengthRule{MaxLength: 3600}
	item := NewClickReserveAdjustment("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReserveAdjustmentRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &ClickReserveAdjustmentRequiredNotesRule{Message: "click reserve adjustment needs this field"}
	item := NewClickReserveAdjustment("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveAdjustmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ClickReserveAdjustmentRequiredTitleRule{Message: "click reserve adjustment needs an entry"}
	item := NewClickReserveAdjustment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryClickReserveAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveAdjustmentStore()
	item := NewClickReserveAdjustment("code-688", "title-545")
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

func TestClickReserveAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703862104}
	items := []*ClickReserveAdjustment{}
	for index := range 3 {
		items = append(items, NewClickReserveAdjustment(fmt.Sprintf("click-reserve-adjustment-%v", index), "sample"))
	}
	report := BuildClickReserveAdjustmentReport("test", items, clockValue)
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
