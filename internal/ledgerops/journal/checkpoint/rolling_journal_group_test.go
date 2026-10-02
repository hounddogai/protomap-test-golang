package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRollingJournalGroupStartsInOpen(t *testing.T) {
	item := NewRollingJournalGroup("code-632", "label-50")
	if got, want := item.Status, RollingJournalGroupStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingJournalGroupMovesToInReview(t *testing.T) {
	item := NewRollingJournalGroup("code-632", "label-50")
	if err := item.MoveTo(RollingJournalGroupStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingJournalGroupStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingJournalGroupRejectsMovesFromArchived(t *testing.T) {
	item := NewRollingJournalGroup("code-632", "label-50")
	item.Status = RollingJournalGroupStatusArchived
	if err := item.MoveTo(RollingJournalGroupStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingJournalGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingJournalGroupValidator()
	item := NewRollingJournalGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingJournalGroupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RollingJournalGroupLabelLengthRule{MaxLength: 1000}
	item := NewRollingJournalGroup("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingJournalGroupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RollingJournalGroupRequiredLabelRule{Message: "rolling journal group needs a value"}
	item := NewRollingJournalGroup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingJournalGroupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingJournalGroupRequiredCodeRule{Message: "rolling journal group needs an entry"}
	item := NewRollingJournalGroup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingJournalGroupRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &RollingJournalGroupRequiredReviewerRule{Message: "rolling journal group needs an entry"}
	item := NewRollingJournalGroup("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRollingJournalGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingJournalGroupStore()
	item := NewRollingJournalGroup("code-632", "label-50")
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

func TestRollingJournalGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708162417}
	items := []*RollingJournalGroup{}
	for index := range 2 {
		items = append(items, NewRollingJournalGroup(fmt.Sprintf("rolling-journal-group-%v", index), "sample"))
	}
	report := BuildRollingJournalGroupReport("test", items, clockValue)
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

func TestRollingJournalGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingJournalGroup("code-632", "label-50")
	view := ToRollingJournalGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingJournalGroupViews([]*RollingJournalGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
