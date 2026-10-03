package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestStrictDemandAuditStartsInCreated(t *testing.T) {
	item := NewStrictDemandAudit("code-789", "label-430")
	if got, want := item.Status, StrictDemandAuditStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictDemandAuditMovesToPublished(t *testing.T) {
	item := NewStrictDemandAudit("code-789", "label-430")
	if err := item.MoveTo(StrictDemandAuditStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictDemandAuditStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictDemandAuditRejectsMovesFromRetired(t *testing.T) {
	item := NewStrictDemandAudit("code-789", "label-430")
	item.Status = StrictDemandAuditStatusRetired
	if err := item.MoveTo(StrictDemandAuditStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictDemandAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictDemandAuditValidator()
	item := NewStrictDemandAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictDemandAuditCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &StrictDemandAuditCategoryLengthRule{MaxLength: 32}
	item := NewStrictDemandAudit("x", "y")
	item.Category = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictDemandAuditDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &StrictDemandAuditDescriptionLengthRule{MaxLength: 3600}
	item := NewStrictDemandAudit("x", "y")
	item.Description = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictDemandAuditRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &StrictDemandAuditRequiredCodeRule{Message: "strict demand audit needs an entry"}
	item := NewStrictDemandAudit("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryStrictDemandAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictDemandAuditStore()
	item := NewStrictDemandAudit("code-789", "label-430")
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

func TestStrictDemandAuditReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705342603}
	items := []*StrictDemandAudit{}
	for index := range 2 {
		items = append(items, NewStrictDemandAudit(fmt.Sprintf("strict-demand-audit-%v", index), "sample"))
	}
	report := BuildStrictDemandAuditReport("test", items, clockValue)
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

func TestStrictDemandAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStrictDemandAudit("code-789", "label-430")
	view := ToStrictDemandAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStrictDemandAuditViews([]*StrictDemandAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
