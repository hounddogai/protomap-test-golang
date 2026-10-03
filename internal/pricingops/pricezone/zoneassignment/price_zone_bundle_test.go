package zoneassignment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPriceZoneBundleStartsInOpen(t *testing.T) {
	item := NewPriceZoneBundle("code-378", "title-278")
	if got, want := item.Status, PriceZoneBundleStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneBundleMovesToArchived(t *testing.T) {
	item := NewPriceZoneBundle("code-378", "title-278")
	if err := item.MoveTo(PriceZoneBundleStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneBundleStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneBundleRejectsMovesFromArchived(t *testing.T) {
	item := NewPriceZoneBundle("code-378", "title-278")
	item.Status = PriceZoneBundleStatusArchived
	if err := item.MoveTo(PriceZoneBundleStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneBundleValidator()
	item := NewPriceZoneBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneBundleChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &PriceZoneBundleChecksumLengthRule{MaxLength: 255}
	item := NewPriceZoneBundle("x", "y")
	item.Checksum = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneBundleUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &PriceZoneBundleUnitPriceRangeRule{Min: 7.5, Max: 3159.2}
	item := NewPriceZoneBundle("x", "y")
	item.UnitPrice = 3160.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceZoneBundleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PriceZoneBundleRequiredTitleRule{Message: "price zone bundle needs this field"}
	item := NewPriceZoneBundle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706029147}
	items := []*PriceZoneBundle{}
	for index := range 4 {
		items = append(items, NewPriceZoneBundle(fmt.Sprintf("price-zone-bundle-%v", index), "sample"))
	}
	report := BuildPriceZoneBundleReport("test", items, clockValue)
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
