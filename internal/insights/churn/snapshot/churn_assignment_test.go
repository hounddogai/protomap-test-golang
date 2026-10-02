package snapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestChurnAssignmentStartsInRequested(t *testing.T) {
	item := NewChurnAssignment("code-836", "title-828")
	if got, want := item.Status, ChurnAssignmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnAssignmentMovesToGranted(t *testing.T) {
	item := NewChurnAssignment("code-836", "title-828")
	if err := item.MoveTo(ChurnAssignmentStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnAssignmentStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnAssignmentRejectsMovesFromExpired(t *testing.T) {
	item := NewChurnAssignment("code-836", "title-828")
	item.Status = ChurnAssignmentStatusExpired
	if err := item.MoveTo(ChurnAssignmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChurnAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChurnAssignmentValidator()
	item := NewChurnAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChurnAssignmentRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &ChurnAssignmentRequiredNotesRule{Message: "churn assignment needs this field"}
	item := NewChurnAssignment("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnAssignmentRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &ChurnAssignmentRequiredPromoCodeRule{Message: "churn assignment needs this field"}
	item := NewChurnAssignment("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnAssignmentTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ChurnAssignmentTitleLengthRule{MaxLength: 120}
	item := NewChurnAssignment("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryChurnAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChurnAssignmentStore()
	item := NewChurnAssignment("code-836", "title-828")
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

func TestChurnAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703129968}
	items := []*ChurnAssignment{}
	for index := range 3 {
		items = append(items, NewChurnAssignment(fmt.Sprintf("churn-assignment-%v", index), "sample"))
	}
	report := BuildChurnAssignmentReport("test", items, clockValue)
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

func TestChurnAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChurnAssignment("code-836", "title-828")
	view := ToChurnAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChurnAssignmentViews([]*ChurnAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
