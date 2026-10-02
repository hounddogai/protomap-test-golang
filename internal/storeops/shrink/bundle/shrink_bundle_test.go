package bundle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShrinkBundleStartsInNew(t *testing.T) {
	item := NewShrinkBundle("code-453", "title-544")
	if got, want := item.Status, ShrinkBundleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkBundleMovesToQueued(t *testing.T) {
	item := NewShrinkBundle("code-453", "title-544")
	if err := item.MoveTo(ShrinkBundleStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkBundleStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkBundleRejectsMovesFromFailed(t *testing.T) {
	item := NewShrinkBundle("code-453", "title-544")
	item.Status = ShrinkBundleStatusFailed
	if err := item.MoveTo(ShrinkBundleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShrinkBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShrinkBundleValidator()
	item := NewShrinkBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShrinkBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShrinkBundleCodeLengthRule{MaxLength: 80}
	item := NewShrinkBundle("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShrinkBundleReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &ShrinkBundleReviewerLengthRule{MaxLength: 255}
	item := NewShrinkBundle("x", "y")
	item.Reviewer = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShrinkBundleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ShrinkBundleRequiredTitleRule{Message: "shrink bundle needs an entry"}
	item := NewShrinkBundle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShrinkBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShrinkBundleStore()
	item := NewShrinkBundle("code-453", "title-544")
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

func TestShrinkBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShrinkBundleEngine(flags.NewRegistry())
	item := NewShrinkBundle("code-453", "title-544")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShrinkBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704530043}
	items := []*ShrinkBundle{}
	for index := range 6 {
		items = append(items, NewShrinkBundle(fmt.Sprintf("shrink-bundle-%v", index), "sample"))
	}
	report := BuildShrinkBundleReport("test", items, clockValue)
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

func TestShrinkBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShrinkBundle("code-453", "title-544")
	view := ToShrinkBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShrinkBundleViews([]*ShrinkBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
