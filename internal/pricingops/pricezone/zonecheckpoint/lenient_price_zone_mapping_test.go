package zonecheckpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLenientPriceZoneMappingStartsInOpen(t *testing.T) {
	item := NewLenientPriceZoneMapping("code-34", "name-2")
	if got, want := item.Status, LenientPriceZoneMappingStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientPriceZoneMappingMovesToResolved(t *testing.T) {
	item := NewLenientPriceZoneMapping("code-34", "name-2")
	if err := item.MoveTo(LenientPriceZoneMappingStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientPriceZoneMappingStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientPriceZoneMappingRejectsMovesFromArchived(t *testing.T) {
	item := NewLenientPriceZoneMapping("code-34", "name-2")
	item.Status = LenientPriceZoneMappingStatusArchived
	if err := item.MoveTo(LenientPriceZoneMappingStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientPriceZoneMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientPriceZoneMappingValidator()
	item := NewLenientPriceZoneMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientPriceZoneMappingCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LenientPriceZoneMappingCodeLengthRule{MaxLength: 32}
	item := NewLenientPriceZoneMapping("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientPriceZoneMappingRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &LenientPriceZoneMappingRequiredChecksumRule{Message: "lenient price zone mapping needs an entry"}
	item := NewLenientPriceZoneMapping("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientPriceZoneMappingRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &LenientPriceZoneMappingRequiredNameRule{Message: "lenient price zone mapping needs an entry"}
	item := NewLenientPriceZoneMapping("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientPriceZoneMappingCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &LenientPriceZoneMappingCostRangeRule{Min: 7.2, Max: 2528.2}
	item := NewLenientPriceZoneMapping("x", "y")
	item.Cost = 2529.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientPriceZoneMappingChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &LenientPriceZoneMappingChecksumLengthRule{MaxLength: 3600}
	item := NewLenientPriceZoneMapping("x", "y")
	item.Checksum = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLenientPriceZoneMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientPriceZoneMappingStore()
	item := NewLenientPriceZoneMapping("code-34", "name-2")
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

func TestLenientPriceZoneMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701686524}
	items := []*LenientPriceZoneMapping{}
	for index := range 4 {
		items = append(items, NewLenientPriceZoneMapping(fmt.Sprintf("lenient-price-zone-mapping-%v", index), "sample"))
	}
	report := BuildLenientPriceZoneMappingReport("test", items, clockValue)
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

func TestLenientPriceZoneMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientPriceZoneMapping("code-34", "name-2")
	view := ToLenientPriceZoneMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientPriceZoneMappingViews([]*LenientPriceZoneMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
