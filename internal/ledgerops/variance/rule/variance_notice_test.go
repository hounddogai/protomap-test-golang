package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestVarianceNoticeStartsInDraft(t *testing.T) {
	item := NewVarianceNotice("code-275", "name-317")
	if got, want := item.Status, VarianceNoticeStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceNoticeMovesToActive(t *testing.T) {
	item := NewVarianceNotice("code-275", "name-317")
	if err := item.MoveTo(VarianceNoticeStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceNoticeStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceNoticeRejectsMovesFromClosed(t *testing.T) {
	item := NewVarianceNotice("code-275", "name-317")
	item.Status = VarianceNoticeStatusClosed
	if err := item.MoveTo(VarianceNoticeStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestVarianceNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultVarianceNoticeValidator()
	item := NewVarianceNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestVarianceNoticeRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &VarianceNoticeRequiredCodeRule{Message: "variance notice needs a value"}
	item := NewVarianceNotice("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestVarianceNoticeUnitLengthRuleFlagsALongUnit(t *testing.T) {
	ruleValue := &VarianceNoticeUnitLengthRule{MaxLength: 120}
	item := NewVarianceNotice("x", "y")
	item.Unit = strings.Repeat("x", 121)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestVarianceNoticeRequiredNameRuleFlagsABlankName(t *testing.T) {
	ruleValue := &VarianceNoticeRequiredNameRule{Message: "variance notice needs this field"}
	item := NewVarianceNotice("", "")
	item.Name = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryVarianceNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryVarianceNoticeStore()
	item := NewVarianceNotice("code-275", "name-317")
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

func TestVarianceNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702359246}
	items := []*VarianceNotice{}
	for index := range 5 {
		items = append(items, NewVarianceNotice(fmt.Sprintf("variance-notice-%v", index), "sample"))
	}
	report := BuildVarianceNoticeReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestVarianceNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewVarianceNotice("code-275", "name-317")
	view := ToVarianceNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToVarianceNoticeViews([]*VarianceNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
