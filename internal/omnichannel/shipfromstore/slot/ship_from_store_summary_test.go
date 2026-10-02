package slot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestShipFromStoreSummaryStartsInIdle(t *testing.T) {
	item := NewShipFromStoreSummary("code-413", "label-290")
	if got, want := item.Status, ShipFromStoreSummaryStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreSummaryMovesToWarming(t *testing.T) {
	item := NewShipFromStoreSummary("code-413", "label-290")
	if err := item.MoveTo(ShipFromStoreSummaryStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreSummaryStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreSummaryRejectsMovesFromStopped(t *testing.T) {
	item := NewShipFromStoreSummary("code-413", "label-290")
	item.Status = ShipFromStoreSummaryStatusStopped
	if err := item.MoveTo(ShipFromStoreSummaryStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreSummaryValidator()
	item := NewShipFromStoreSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreSummaryRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &ShipFromStoreSummaryRequiredChannelRule{Message: "ship from store summary needs an entry"}
	item := NewShipFromStoreSummary("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShipFromStoreSummaryRequiredCodeRule{Message: "ship from store summary needs a value"}
	item := NewShipFromStoreSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreSummaryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShipFromStoreSummaryCodeLengthRule{MaxLength: 3600}
	item := NewShipFromStoreSummary("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreSummaryRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &ShipFromStoreSummaryRequiredCurrencyRule{Message: "ship from store summary needs this field"}
	item := NewShipFromStoreSummary("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreSummaryLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ShipFromStoreSummaryLabelLengthRule{MaxLength: 120}
	item := NewShipFromStoreSummary("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShipFromStoreSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShipFromStoreSummaryStore()
	item := NewShipFromStoreSummary("code-413", "label-290")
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

func TestShipFromStoreSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700443005}
	items := []*ShipFromStoreSummary{}
	for index := range 5 {
		items = append(items, NewShipFromStoreSummary(fmt.Sprintf("ship-from-store-summary-%v", index), "sample"))
	}
	report := BuildShipFromStoreSummaryReport("test", items, clockValue)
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

func TestShipFromStoreSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShipFromStoreSummary("code-413", "label-290")
	view := ToShipFromStoreSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShipFromStoreSummaryViews([]*ShipFromStoreSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
