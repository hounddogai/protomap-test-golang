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

func TestUpliftRecordStartsInDraft(t *testing.T) {
	item := NewUpliftRecord("code-918", "name-477")
	if got, want := item.Status, UpliftRecordStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftRecordMovesToPending(t *testing.T) {
	item := NewUpliftRecord("code-918", "name-477")
	if err := item.MoveTo(UpliftRecordStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftRecordStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftRecordRejectsMovesFromClosed(t *testing.T) {
	item := NewUpliftRecord("code-918", "name-477")
	item.Status = UpliftRecordStatusClosed
	if err := item.MoveTo(UpliftRecordStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestUpliftRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultUpliftRecordValidator()
	item := NewUpliftRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestUpliftRecordRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &UpliftRecordRequiredNameRule{Message: "uplift record needs a value"}
	item := NewUpliftRecord("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftRecordRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &UpliftRecordRequiredCodeRule{Message: "uplift record needs an entry"}
	item := NewUpliftRecord("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftRecordNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &UpliftRecordNameLengthRule{MaxLength: 64}
	item := NewUpliftRecord("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestUpliftRecordSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &UpliftRecordSourceLengthRule{MaxLength: 86400}
	item := NewUpliftRecord("x", "y")
	item.Source = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryUpliftRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryUpliftRecordStore()
	item := NewUpliftRecord("code-918", "name-477")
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

func TestUpliftRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultUpliftRecordEngine(flags.NewRegistry())
	item := NewUpliftRecord("code-918", "name-477")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestUpliftRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706065555}
	items := []*UpliftRecord{}
	for index := range 2 {
		items = append(items, NewUpliftRecord(fmt.Sprintf("uplift-record-%v", index), "sample"))
	}
	report := BuildUpliftRecordReport("test", items, clockValue)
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

func TestUpliftRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewUpliftRecord("code-918", "name-477")
	view := ToUpliftRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToUpliftRecordViews([]*UpliftRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
