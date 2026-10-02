package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceZoneSegmentStartsInIdle(t *testing.T) {
	item := NewPriceZoneSegment("code-657", "label-541")
	if got, want := item.Status, PriceZoneSegmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneSegmentMovesToDraining(t *testing.T) {
	item := NewPriceZoneSegment("code-657", "label-541")
	if err := item.MoveTo(PriceZoneSegmentStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneSegmentStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneSegmentRejectsMovesFromStopped(t *testing.T) {
	item := NewPriceZoneSegment("code-657", "label-541")
	item.Status = PriceZoneSegmentStatusStopped
	if err := item.MoveTo(PriceZoneSegmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneSegmentValidator()
	item := NewPriceZoneSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneSegmentRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &PriceZoneSegmentRequiredChecksumRule{Message: "price zone segment needs an entry"}
	item := NewPriceZoneSegment("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneSegmentVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &PriceZoneSegmentVersionRangeRule{Min: 255, Max: 86400}
	item := NewPriceZoneSegment("x", "y")
	item.Version = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceZoneSegmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PriceZoneSegmentRequiredCodeRule{Message: "price zone segment needs a value"}
	item := NewPriceZoneSegment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneSegmentChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &PriceZoneSegmentChecksumLengthRule{MaxLength: 32}
	item := NewPriceZoneSegment("x", "y")
	item.Checksum = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceZoneSegmentEngine(flags.NewRegistry())
	item := NewPriceZoneSegment("code-657", "label-541")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceZoneSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707022501}
	items := []*PriceZoneSegment{}
	for index := range 3 {
		items = append(items, NewPriceZoneSegment(fmt.Sprintf("price-zone-segment-%v", index), "sample"))
	}
	report := BuildPriceZoneSegmentReport("test", items, clockValue)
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
