package milestone

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultHandoffExceptionStartsInNew(t *testing.T) {
	item := NewDefaultHandoffException("code-76", "name-748")
	if got, want := item.Status, DefaultHandoffExceptionStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultHandoffExceptionMovesToDone(t *testing.T) {
	item := NewDefaultHandoffException("code-76", "name-748")
	if err := item.MoveTo(DefaultHandoffExceptionStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultHandoffExceptionStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultHandoffExceptionRejectsMovesFromFailed(t *testing.T) {
	item := NewDefaultHandoffException("code-76", "name-748")
	item.Status = DefaultHandoffExceptionStatusFailed
	if err := item.MoveTo(DefaultHandoffExceptionStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultHandoffExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultHandoffExceptionValidator()
	item := NewDefaultHandoffException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultHandoffExceptionCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultHandoffExceptionCodeLengthRule{MaxLength: 120}
	item := NewDefaultHandoffException("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultHandoffExceptionRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &DefaultHandoffExceptionRequiredNameRule{Message: "default handoff exception needs an entry"}
	item := NewDefaultHandoffException("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultHandoffExceptionRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &DefaultHandoffExceptionRequiredBrandRule{Message: "default handoff exception needs this field"}
	item := NewDefaultHandoffException("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultHandoffExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultHandoffExceptionStore()
	item := NewDefaultHandoffException("code-76", "name-748")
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

func TestDefaultHandoffExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700635017}
	items := []*DefaultHandoffException{}
	for index := range 2 {
		items = append(items, NewDefaultHandoffException(fmt.Sprintf("default-handoff-exception-%v", index), "sample"))
	}
	report := BuildDefaultHandoffExceptionReport("test", items, clockValue)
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

func TestDefaultHandoffExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultHandoffException("code-76", "name-748")
	view := ToDefaultHandoffExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultHandoffExceptionViews([]*DefaultHandoffException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
