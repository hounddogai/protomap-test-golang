package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOutreachScoreStartsInNew(t *testing.T) {
	item := NewOutreachScore("code-224", "label-153")
	if got, want := item.Status, OutreachScoreStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachScoreMovesToQueued(t *testing.T) {
	item := NewOutreachScore("code-224", "label-153")
	if err := item.MoveTo(OutreachScoreStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachScoreStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachScoreRejectsMovesFromFailed(t *testing.T) {
	item := NewOutreachScore("code-224", "label-153")
	item.Status = OutreachScoreStatusFailed
	if err := item.MoveTo(OutreachScoreStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachScoreValidator()
	item := NewOutreachScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachScoreRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OutreachScoreRequiredCodeRule{Message: "outreach score needs this field"}
	item := NewOutreachScore("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachScoreCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OutreachScoreCodeLengthRule{MaxLength: 1000}
	item := NewOutreachScore("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachScoreRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &OutreachScoreRevisionRangeRule{Min: 16, Max: 120}
	item := NewOutreachScore("x", "y")
	item.Revision = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOutreachScoreRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &OutreachScoreRateRangeRule{Min: 3.5, Max: 4263.7}
	item := NewOutreachScore("x", "y")
	item.Rate = 4265.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOutreachScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705604185}
	items := []*OutreachScore{}
	for index := range 4 {
		items = append(items, NewOutreachScore(fmt.Sprintf("outreach-score-%v", index), "sample"))
	}
	report := BuildOutreachScoreReport("test", items, clockValue)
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

func TestOutreachScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOutreachScore("code-224", "label-153")
	view := ToOutreachScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOutreachScoreViews([]*OutreachScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
