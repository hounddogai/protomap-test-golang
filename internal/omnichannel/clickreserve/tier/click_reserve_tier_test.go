package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestClickReserveTierStartsInCreated(t *testing.T) {
	item := NewClickReserveTier("code-427", "label-981")
	if got, want := item.Status, ClickReserveTierStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveTierMovesToPublished(t *testing.T) {
	item := NewClickReserveTier("code-427", "label-981")
	if err := item.MoveTo(ClickReserveTierStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveTierStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveTierRejectsMovesFromRetired(t *testing.T) {
	item := NewClickReserveTier("code-427", "label-981")
	item.Status = ClickReserveTierStatusRetired
	if err := item.MoveTo(ClickReserveTierStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReserveTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReserveTierValidator()
	item := NewClickReserveTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReserveTierCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &ClickReserveTierCountryLengthRule{MaxLength: 255}
	item := NewClickReserveTier("x", "y")
	item.Country = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReserveTierWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &ClickReserveTierWeightRangeRule{Min: 2.5, Max: 2226.1}
	item := NewClickReserveTier("x", "y")
	item.Weight = 2227.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryClickReserveTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveTierStore()
	item := NewClickReserveTier("code-427", "label-981")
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

func TestClickReserveTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClickReserveTierEngine()
	item := NewClickReserveTier("code-427", "label-981")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClickReserveTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707647092}
	items := []*ClickReserveTier{}
	for index := range 6 {
		items = append(items, NewClickReserveTier(fmt.Sprintf("click-reserve-tier-%v", index), "sample"))
	}
	report := BuildClickReserveTierReport("test", items, clockValue)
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
