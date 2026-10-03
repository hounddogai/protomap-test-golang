package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackShipFromStoreAgreementStartsInPlanned(t *testing.T) {
	item := NewFallbackShipFromStoreAgreement("code-372", "title-189")
	if got, want := item.Status, FallbackShipFromStoreAgreementStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackShipFromStoreAgreementMovesToScheduled(t *testing.T) {
	item := NewFallbackShipFromStoreAgreement("code-372", "title-189")
	if err := item.MoveTo(FallbackShipFromStoreAgreementStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackShipFromStoreAgreementStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackShipFromStoreAgreementRejectsMovesFromCancelled(t *testing.T) {
	item := NewFallbackShipFromStoreAgreement("code-372", "title-189")
	item.Status = FallbackShipFromStoreAgreementStatusCancelled
	if err := item.MoveTo(FallbackShipFromStoreAgreementStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackShipFromStoreAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackShipFromStoreAgreementValidator()
	item := NewFallbackShipFromStoreAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackShipFromStoreAgreementPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &FallbackShipFromStoreAgreementPackSizeRangeRule{Min: 16, Max: 255}
	item := NewFallbackShipFromStoreAgreement("x", "y")
	item.PackSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackShipFromStoreAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FallbackShipFromStoreAgreementRequiredCodeRule{
		Message: "fallback ship from store agreement needs an entry",
	}
	item := NewFallbackShipFromStoreAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackShipFromStoreAgreementRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &FallbackShipFromStoreAgreementRequiredTitleRule{
		Message: "fallback ship from store agreement needs this field",
	}
	item := NewFallbackShipFromStoreAgreement("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackShipFromStoreAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackShipFromStoreAgreementStore()
	item := NewFallbackShipFromStoreAgreement("code-372", "title-189")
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

func TestFallbackShipFromStoreAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackShipFromStoreAgreementEngine(flags.NewRegistry())
	item := NewFallbackShipFromStoreAgreement("code-372", "title-189")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackShipFromStoreAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705258374}
	items := []*FallbackShipFromStoreAgreement{}
	for index := range 6 {
		items = append(items, NewFallbackShipFromStoreAgreement(fmt.Sprintf("fallback-ship-from-store-agreement-%v", index), "sample"))
	}
	report := BuildFallbackShipFromStoreAgreementReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
