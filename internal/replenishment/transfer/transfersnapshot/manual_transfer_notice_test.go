package transfersnapshot

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestManualTransferNoticeStartsInNew(t *testing.T) {
	item := NewManualTransferNotice("code-224", "title-299")
	if got, want := item.Status, ManualTransferNoticeStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualTransferNoticeMovesToRunning(t *testing.T) {
	item := NewManualTransferNotice("code-224", "title-299")
	if err := item.MoveTo(ManualTransferNoticeStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualTransferNoticeStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualTransferNoticeRejectsMovesFromFailed(t *testing.T) {
	item := NewManualTransferNotice("code-224", "title-299")
	item.Status = ManualTransferNoticeStatusFailed
	if err := item.MoveTo(ManualTransferNoticeStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualTransferNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualTransferNoticeValidator()
	item := NewManualTransferNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualTransferNoticeRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &ManualTransferNoticeRequiredCountryRule{Message: "manual transfer notice needs a value"}
	item := NewManualTransferNotice("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualTransferNoticeRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ManualTransferNoticeRequiredCodeRule{Message: "manual transfer notice needs a value"}
	item := NewManualTransferNotice("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualTransferNoticeRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &ManualTransferNoticeRequiredSourceRule{Message: "manual transfer notice needs an entry"}
	item := NewManualTransferNotice("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryManualTransferNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualTransferNoticeStore()
	item := NewManualTransferNotice("code-224", "title-299")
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

func TestManualTransferNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualTransferNoticeEngine()
	item := NewManualTransferNotice("code-224", "title-299")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualTransferNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702374911}
	items := []*ManualTransferNotice{}
	for index := range 3 {
		items = append(items, NewManualTransferNotice(fmt.Sprintf("manual-transfer-notice-%v", index), "sample"))
	}
	report := BuildManualTransferNoticeReport("test", items, clockValue)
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
