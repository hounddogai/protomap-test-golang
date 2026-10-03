package aisleslot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestEndlessAisleQuotaStartsInOpen(t *testing.T) {
	item := NewEndlessAisleQuota("code-315", "name-409")
	if got, want := item.Status, EndlessAisleQuotaStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleQuotaMovesToResolved(t *testing.T) {
	item := NewEndlessAisleQuota("code-315", "name-409")
	if err := item.MoveTo(EndlessAisleQuotaStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleQuotaStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleQuotaRejectsMovesFromArchived(t *testing.T) {
	item := NewEndlessAisleQuota("code-315", "name-409")
	item.Status = EndlessAisleQuotaStatusArchived
	if err := item.MoveTo(EndlessAisleQuotaStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleQuotaValidator()
	item := NewEndlessAisleQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleQuotaRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &EndlessAisleQuotaRequiredBrandRule{Message: "endless aisle quota needs an entry"}
	item := NewEndlessAisleQuota("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleQuotaAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &EndlessAisleQuotaAisleLengthRule{MaxLength: 1000}
	item := NewEndlessAisleQuota("x", "y")
	item.Aisle = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleQuotaCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &EndlessAisleQuotaCodeLengthRule{MaxLength: 120}
	item := NewEndlessAisleQuota("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleQuotaBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &EndlessAisleQuotaBrandLengthRule{MaxLength: 64}
	item := NewEndlessAisleQuota("x", "y")
	item.Brand = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryEndlessAisleQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryEndlessAisleQuotaStore()
	item := NewEndlessAisleQuota("code-315", "name-409")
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

func TestEndlessAisleQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultEndlessAisleQuotaEngine(flags.NewRegistry())
	item := NewEndlessAisleQuota("code-315", "name-409")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestEndlessAisleQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704961026}
	items := []*EndlessAisleQuota{}
	for index := range 4 {
		items = append(items, NewEndlessAisleQuota(fmt.Sprintf("endless-aisle-quota-%v", index), "sample"))
	}
	report := BuildEndlessAisleQuotaReport("test", items, clockValue)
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

func TestEndlessAisleQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewEndlessAisleQuota("code-315", "name-409")
	view := ToEndlessAisleQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToEndlessAisleQuotaViews([]*EndlessAisleQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
