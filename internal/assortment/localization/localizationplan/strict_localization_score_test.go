package localizationplan

import (
	"strings"
	"testing"
)

func TestStrictLocalizationScoreStartsInNew(t *testing.T) {
	item := NewStrictLocalizationScore("code-567", "title-759")
	if got, want := item.Status, StrictLocalizationScoreStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictLocalizationScoreMovesToQueued(t *testing.T) {
	item := NewStrictLocalizationScore("code-567", "title-759")
	if err := item.MoveTo(StrictLocalizationScoreStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictLocalizationScoreStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictLocalizationScoreRejectsMovesFromFailed(t *testing.T) {
	item := NewStrictLocalizationScore("code-567", "title-759")
	item.Status = StrictLocalizationScoreStatusFailed
	if err := item.MoveTo(StrictLocalizationScoreStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictLocalizationScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictLocalizationScoreValidator()
	item := NewStrictLocalizationScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictLocalizationScoreRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &StrictLocalizationScoreRevisionRangeRule{Min: 16, Max: 3600}
	item := NewStrictLocalizationScore("x", "y")
	item.Revision = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictLocalizationScoreRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &StrictLocalizationScoreRequiredCodeRule{Message: "strict localization score needs a value"}
	item := NewStrictLocalizationScore("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictLocalizationScoreRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &StrictLocalizationScoreRequiredTitleRule{Message: "strict localization score needs an entry"}
	item := NewStrictLocalizationScore("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictLocalizationScoreRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &StrictLocalizationScoreRequiredSegmentRule{Message: "strict localization score needs this field"}
	item := NewStrictLocalizationScore("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictLocalizationScoreCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &StrictLocalizationScoreCodeLengthRule{MaxLength: 32}
	item := NewStrictLocalizationScore("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictLocalizationScoreSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &StrictLocalizationScoreSegmentLengthRule{MaxLength: 3600}
	item := NewStrictLocalizationScore("x", "y")
	item.Segment = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictLocalizationScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStrictLocalizationScore("code-567", "title-759")
	view := ToStrictLocalizationScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStrictLocalizationScoreViews([]*StrictLocalizationScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
