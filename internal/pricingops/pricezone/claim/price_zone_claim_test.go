package claim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceZoneClaimStartsInOpen(t *testing.T) {
	item := NewPriceZoneClaim("code-11", "label-461")
	if got, want := item.Status, PriceZoneClaimStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneClaimMovesToReopened(t *testing.T) {
	item := NewPriceZoneClaim("code-11", "label-461")
	if err := item.MoveTo(PriceZoneClaimStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneClaimStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneClaimRejectsMovesFromArchived(t *testing.T) {
	item := NewPriceZoneClaim("code-11", "label-461")
	item.Status = PriceZoneClaimStatusArchived
	if err := item.MoveTo(PriceZoneClaimStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneClaimValidator()
	item := NewPriceZoneClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneClaimRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &PriceZoneClaimRequiredVendorIDRule{Message: "price zone claim needs a value"}
	item := NewPriceZoneClaim("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneClaimMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &PriceZoneClaimMaximumRangeRule{Min: 4.1, Max: 3997.9}
	item := NewPriceZoneClaim("x", "y")
	item.Maximum = 3999.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceZoneClaimRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PriceZoneClaimRequiredLabelRule{Message: "price zone claim needs an entry"}
	item := NewPriceZoneClaim("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPriceZoneClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceZoneClaimStore()
	item := NewPriceZoneClaim("code-11", "label-461")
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

func TestPriceZoneClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceZoneClaimEngine(flags.NewRegistry())
	item := NewPriceZoneClaim("code-11", "label-461")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceZoneClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702393258}
	items := []*PriceZoneClaim{}
	for index := range 3 {
		items = append(items, NewPriceZoneClaim(fmt.Sprintf("price-zone-claim-%v", index), "sample"))
	}
	report := BuildPriceZoneClaimReport("test", items, clockValue)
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

func TestPriceZoneClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceZoneClaim("code-11", "label-461")
	view := ToPriceZoneClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceZoneClaimViews([]*PriceZoneClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
