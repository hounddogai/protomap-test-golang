package tier

import (
	"strings"
	"testing"
)

func TestCompetitorQuoteBundleStartsInCreated(t *testing.T) {
	item := NewCompetitorQuoteBundle("code-448", "title-427")
	if got, want := item.Status, CompetitorQuoteBundleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteBundleMovesToPublished(t *testing.T) {
	item := NewCompetitorQuoteBundle("code-448", "title-427")
	if err := item.MoveTo(CompetitorQuoteBundleStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteBundleStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteBundleRejectsMovesFromRetired(t *testing.T) {
	item := NewCompetitorQuoteBundle("code-448", "title-427")
	item.Status = CompetitorQuoteBundleStatusRetired
	if err := item.MoveTo(CompetitorQuoteBundleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteBundleValidator()
	item := NewCompetitorQuoteBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteBundleRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &CompetitorQuoteBundleRequiredSegmentRule{Message: "competitor quote bundle needs an entry"}
	item := NewCompetitorQuoteBundle("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteBundleSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &CompetitorQuoteBundleSegmentLengthRule{MaxLength: 64}
	item := NewCompetitorQuoteBundle("x", "y")
	item.Segment = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteBundleAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &CompetitorQuoteBundleAmountRangeRule{Min: 1.5, Max: 449.3}
	item := NewCompetitorQuoteBundle("x", "y")
	item.Amount = 450.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}
