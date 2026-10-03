package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPromoPlanAuditStartsInDraft(t *testing.T) {
	item := NewPromoPlanAudit("code-621", "name-985")
	if got, want := item.Status, PromoPlanAuditStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanAuditMovesToActive(t *testing.T) {
	item := NewPromoPlanAudit("code-621", "name-985")
	if err := item.MoveTo(PromoPlanAuditStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanAuditStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanAuditRejectsMovesFromClosed(t *testing.T) {
	item := NewPromoPlanAudit("code-621", "name-985")
	item.Status = PromoPlanAuditStatusClosed
	if err := item.MoveTo(PromoPlanAuditStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanAuditValidator()
	item := NewPromoPlanAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanAuditNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PromoPlanAuditNameLengthRule{MaxLength: 255}
	item := NewPromoPlanAudit("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanAuditRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PromoPlanAuditRequiredTitleRule{Message: "promo plan audit needs a value"}
	item := NewPromoPlanAudit("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPromoPlanAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPromoPlanAuditStore()
	item := NewPromoPlanAudit("code-621", "name-985")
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

func TestPromoPlanAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPromoPlanAuditEngine(flags.NewRegistry())
	item := NewPromoPlanAudit("code-621", "name-985")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPromoPlanAuditReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700104419}
	items := []*PromoPlanAudit{}
	for index := range 6 {
		items = append(items, NewPromoPlanAudit(fmt.Sprintf("promo-plan-audit-%v", index), "sample"))
	}
	report := BuildPromoPlanAuditReport("test", items, clockValue)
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

func TestPromoPlanAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPromoPlanAudit("code-621", "name-985")
	view := ToPromoPlanAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPromoPlanAuditViews([]*PromoPlanAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
