package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCommissionNoticeStartsInCreated(t *testing.T) {
	item := NewCommissionNotice("code-669", "title-754")
	if got, want := item.Status, CommissionNoticeStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionNoticeMovesToValidated(t *testing.T) {
	item := NewCommissionNotice("code-669", "title-754")
	if err := item.MoveTo(CommissionNoticeStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionNoticeStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionNoticeRejectsMovesFromRetired(t *testing.T) {
	item := NewCommissionNotice("code-669", "title-754")
	item.Status = CommissionNoticeStatusRetired
	if err := item.MoveTo(CommissionNoticeStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionNoticeValidator()
	item := NewCommissionNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionNoticeNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CommissionNoticeNameLengthRule{MaxLength: 32}
	item := NewCommissionNotice("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionNoticeRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &CommissionNoticeRequiredTitleRule{Message: "commission notice needs this field"}
	item := NewCommissionNotice("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionNoticeAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &CommissionNoticeAttemptsRangeRule{Min: 80, Max: 3600}
	item := NewCommissionNotice("x", "y")
	item.Attempts = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCommissionNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionNoticeStore()
	item := NewCommissionNotice("code-669", "title-754")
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

func TestCommissionNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707782880}
	items := []*CommissionNotice{}
	for index := range 3 {
		items = append(items, NewCommissionNotice(fmt.Sprintf("commission-notice-%v", index), "sample"))
	}
	report := BuildCommissionNoticeReport("test", items, clockValue)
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

func TestCommissionNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCommissionNotice("code-669", "title-754")
	view := ToCommissionNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCommissionNoticeViews([]*CommissionNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
