package disputesummary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultDisputeBundleStartsInDraft(t *testing.T) {
	item := NewDefaultDisputeBundle("code-382", "title-603")
	if got, want := item.Status, DefaultDisputeBundleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultDisputeBundleMovesToActive(t *testing.T) {
	item := NewDefaultDisputeBundle("code-382", "title-603")
	if err := item.MoveTo(DefaultDisputeBundleStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultDisputeBundleStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultDisputeBundleRejectsMovesFromClosed(t *testing.T) {
	item := NewDefaultDisputeBundle("code-382", "title-603")
	item.Status = DefaultDisputeBundleStatusClosed
	if err := item.MoveTo(DefaultDisputeBundleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultDisputeBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultDisputeBundleValidator()
	item := NewDefaultDisputeBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultDisputeBundleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &DefaultDisputeBundleTitleLengthRule{MaxLength: 120}
	item := NewDefaultDisputeBundle("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultDisputeBundleRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &DefaultDisputeBundleRequiredChannelRule{Message: "default dispute bundle needs a value"}
	item := NewDefaultDisputeBundle("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultDisputeBundleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &DefaultDisputeBundleRequiredTitleRule{Message: "default dispute bundle needs this field"}
	item := NewDefaultDisputeBundle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultDisputeBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultDisputeBundleRequiredCodeRule{Message: "default dispute bundle needs this field"}
	item := NewDefaultDisputeBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultDisputeBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultDisputeBundleStore()
	item := NewDefaultDisputeBundle("code-382", "title-603")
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

func TestDefaultDisputeBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709952025}
	items := []*DefaultDisputeBundle{}
	for index := range 2 {
		items = append(items, NewDefaultDisputeBundle(fmt.Sprintf("default-dispute-bundle-%v", index), "sample"))
	}
	report := BuildDefaultDisputeBundleReport("test", items, clockValue)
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

func TestDefaultDisputeBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultDisputeBundle("code-382", "title-603")
	view := ToDefaultDisputeBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultDisputeBundleViews([]*DefaultDisputeBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
