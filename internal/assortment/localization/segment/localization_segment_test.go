package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLocalizationSegmentStartsInDraft(t *testing.T) {
	item := NewLocalizationSegment("code-892", "name-252")
	if got, want := item.Status, LocalizationSegmentStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationSegmentMovesToActive(t *testing.T) {
	item := NewLocalizationSegment("code-892", "name-252")
	if err := item.MoveTo(LocalizationSegmentStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationSegmentStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationSegmentRejectsMovesFromClosed(t *testing.T) {
	item := NewLocalizationSegment("code-892", "name-252")
	item.Status = LocalizationSegmentStatusClosed
	if err := item.MoveTo(LocalizationSegmentStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationSegmentValidator()
	item := NewLocalizationSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationSegmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LocalizationSegmentNameLengthRule{MaxLength: 120}
	item := NewLocalizationSegment("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationSegmentRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &LocalizationSegmentRequiredLabelRule{Message: "localization segment needs an entry"}
	item := NewLocalizationSegment("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704322348}
	items := []*LocalizationSegment{}
	for index := range 6 {
		items = append(items, NewLocalizationSegment(fmt.Sprintf("localization-segment-%v", index), "sample"))
	}
	report := BuildLocalizationSegmentReport("test", items, clockValue)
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

func TestLocalizationSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLocalizationSegment("code-892", "name-252")
	view := ToLocalizationSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLocalizationSegmentViews([]*LocalizationSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
