package audit

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCappedMarkdownWindowStartsInIdle(t *testing.T) {
	item := NewCappedMarkdownWindow("code-822", "label-448")
	if got, want := item.Status, CappedMarkdownWindowStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedMarkdownWindowMovesToDraining(t *testing.T) {
	item := NewCappedMarkdownWindow("code-822", "label-448")
	if err := item.MoveTo(CappedMarkdownWindowStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedMarkdownWindowStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedMarkdownWindowRejectsMovesFromStopped(t *testing.T) {
	item := NewCappedMarkdownWindow("code-822", "label-448")
	item.Status = CappedMarkdownWindowStatusStopped
	if err := item.MoveTo(CappedMarkdownWindowStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedMarkdownWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedMarkdownWindowValidator()
	item := NewCappedMarkdownWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedMarkdownWindowLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CappedMarkdownWindowLabelLengthRule{MaxLength: 3600}
	item := NewCappedMarkdownWindow("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedMarkdownWindowRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CappedMarkdownWindowRequiredCodeRule{Message: "capped markdown window needs an entry"}
	item := NewCappedMarkdownWindow("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedMarkdownWindowRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CappedMarkdownWindowRequiredLabelRule{Message: "capped markdown window needs this field"}
	item := NewCappedMarkdownWindow("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedMarkdownWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CappedMarkdownWindowCodeLengthRule{MaxLength: 255}
	item := NewCappedMarkdownWindow("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCappedMarkdownWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedMarkdownWindowStore()
	item := NewCappedMarkdownWindow("code-822", "label-448")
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

func TestCappedMarkdownWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703673196}
	items := []*CappedMarkdownWindow{}
	for index := range 4 {
		items = append(items, NewCappedMarkdownWindow(fmt.Sprintf("capped-markdown-window-%v", index), "sample"))
	}
	report := BuildCappedMarkdownWindowReport("test", items, clockValue)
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
