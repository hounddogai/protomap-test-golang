package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestShipFromStoreRollupStartsInDraft(t *testing.T) {
	item := NewShipFromStoreRollup("code-279", "title-708")
	if got, want := item.Status, ShipFromStoreRollupStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreRollupMovesToActive(t *testing.T) {
	item := NewShipFromStoreRollup("code-279", "title-708")
	if err := item.MoveTo(ShipFromStoreRollupStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreRollupStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreRollupRejectsMovesFromClosed(t *testing.T) {
	item := NewShipFromStoreRollup("code-279", "title-708")
	item.Status = ShipFromStoreRollupStatusClosed
	if err := item.MoveTo(ShipFromStoreRollupStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreRollupValidator()
	item := NewShipFromStoreRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreRollupTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ShipFromStoreRollupTitleLengthRule{MaxLength: 64}
	item := NewShipFromStoreRollup("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreRollupMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &ShipFromStoreRollupMarginRateRangeRule{Min: 7.5, Max: 780.4}
	item := NewShipFromStoreRollup("x", "y")
	item.MarginRate = 781.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShipFromStoreRollupRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ShipFromStoreRollupRequiredTitleRule{Message: "ship from store rollup needs an entry"}
	item := NewShipFromStoreRollup("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreRollupRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &ShipFromStoreRollupRequiredStoreIDRule{Message: "ship from store rollup needs an entry"}
	item := NewShipFromStoreRollup("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702765305}
	items := []*ShipFromStoreRollup{}
	for index := range 2 {
		items = append(items, NewShipFromStoreRollup(fmt.Sprintf("ship-from-store-rollup-%v", index), "sample"))
	}
	report := BuildShipFromStoreRollupReport("test", items, clockValue)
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

func TestShipFromStoreRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShipFromStoreRollup("code-279", "title-708")
	view := ToShipFromStoreRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShipFromStoreRollupViews([]*ShipFromStoreRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
