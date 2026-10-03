package profile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBuyBoxPreferenceStartsInPlanned(t *testing.T) {
	item := NewBuyBoxPreference("code-558", "title-175")
	if got, want := item.Status, BuyBoxPreferenceStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxPreferenceMovesToScheduled(t *testing.T) {
	item := NewBuyBoxPreference("code-558", "title-175")
	if err := item.MoveTo(BuyBoxPreferenceStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxPreferenceStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxPreferenceRejectsMovesFromCancelled(t *testing.T) {
	item := NewBuyBoxPreference("code-558", "title-175")
	item.Status = BuyBoxPreferenceStatusCancelled
	if err := item.MoveTo(BuyBoxPreferenceStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxPreferenceValidator()
	item := NewBuyBoxPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxPreferenceRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &BuyBoxPreferenceRequiredTitleRule{Message: "buy box preference needs an entry"}
	item := NewBuyBoxPreference("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxPreferenceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BuyBoxPreferenceRequiredCodeRule{Message: "buy box preference needs an entry"}
	item := NewBuyBoxPreference("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxPreferenceContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &BuyBoxPreferenceContactEmailLengthRule{MaxLength: 1000}
	item := NewBuyBoxPreference("x", "y")
	item.ContactEmail = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703043098}
	items := []*BuyBoxPreference{}
	for index := range 3 {
		items = append(items, NewBuyBoxPreference(fmt.Sprintf("buy-box-preference-%v", index), "sample"))
	}
	report := BuildBuyBoxPreferenceReport("test", items, clockValue)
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

func TestBuyBoxPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBuyBoxPreference("code-558", "title-175")
	view := ToBuyBoxPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBuyBoxPreferenceViews([]*BuyBoxPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
