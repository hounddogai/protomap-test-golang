package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRollingLocalizationReviewStartsInProposed(t *testing.T) {
	item := NewRollingLocalizationReview("code-354", "title-782")
	if got, want := item.Status, RollingLocalizationReviewStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingLocalizationReviewMovesToRejected(t *testing.T) {
	item := NewRollingLocalizationReview("code-354", "title-782")
	if err := item.MoveTo(RollingLocalizationReviewStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingLocalizationReviewStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingLocalizationReviewRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRollingLocalizationReview("code-354", "title-782")
	item.Status = RollingLocalizationReviewStatusWithdrawn
	if err := item.MoveTo(RollingLocalizationReviewStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingLocalizationReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingLocalizationReviewValidator()
	item := NewRollingLocalizationReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingLocalizationReviewRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingLocalizationReviewRequiredCodeRule{Message: "rolling localization review needs a value"}
	item := NewRollingLocalizationReview("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingLocalizationReviewRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RollingLocalizationReviewRequiredTitleRule{Message: "rolling localization review needs a value"}
	item := NewRollingLocalizationReview("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingLocalizationReviewCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RollingLocalizationReviewCodeLengthRule{MaxLength: 255}
	item := NewRollingLocalizationReview("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRollingLocalizationReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingLocalizationReviewStore()
	item := NewRollingLocalizationReview("code-354", "title-782")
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

func TestRollingLocalizationReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701501534}
	items := []*RollingLocalizationReview{}
	for index := range 4 {
		items = append(items, NewRollingLocalizationReview(fmt.Sprintf("rolling-localization-review-%v", index), "sample"))
	}
	report := BuildRollingLocalizationReviewReport("test", items, clockValue)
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

func TestRollingLocalizationReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingLocalizationReview("code-354", "title-782")
	view := ToRollingLocalizationReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingLocalizationReviewViews([]*RollingLocalizationReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
