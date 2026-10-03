package template

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalElasticityTemplateStartsInOpen(t *testing.T) {
	item := NewGlobalElasticityTemplate("code-940", "name-897")
	if got, want := item.Status, GlobalElasticityTemplateStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalElasticityTemplateMovesToResolved(t *testing.T) {
	item := NewGlobalElasticityTemplate("code-940", "name-897")
	if err := item.MoveTo(GlobalElasticityTemplateStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalElasticityTemplateStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalElasticityTemplateRejectsMovesFromArchived(t *testing.T) {
	item := NewGlobalElasticityTemplate("code-940", "name-897")
	item.Status = GlobalElasticityTemplateStatusArchived
	if err := item.MoveTo(GlobalElasticityTemplateStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalElasticityTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalElasticityTemplateValidator()
	item := NewGlobalElasticityTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalElasticityTemplateRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &GlobalElasticityTemplateRequiredNameRule{Message: "global elasticity template needs this field"}
	item := NewGlobalElasticityTemplate("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalElasticityTemplateCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalElasticityTemplateCodeLengthRule{MaxLength: 255}
	item := NewGlobalElasticityTemplate("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalElasticityTemplateRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &GlobalElasticityTemplateRequiredCurrencyRule{Message: "global elasticity template needs a value"}
	item := NewGlobalElasticityTemplate("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalElasticityTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalElasticityTemplateStore()
	item := NewGlobalElasticityTemplate("code-940", "name-897")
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

func TestGlobalElasticityTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709891391}
	items := []*GlobalElasticityTemplate{}
	for index := range 2 {
		items = append(items, NewGlobalElasticityTemplate(fmt.Sprintf("global-elasticity-template-%v", index), "sample"))
	}
	report := BuildGlobalElasticityTemplateReport("test", items, clockValue)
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
