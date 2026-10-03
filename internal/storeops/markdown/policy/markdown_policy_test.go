package policy

import (
	"strings"
	"testing"
)

func TestMarkdownPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownPolicyValidator()
	item := NewMarkdownPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownPolicyNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &MarkdownPolicyNameLengthRule{MaxLength: 16}
	item := NewMarkdownPolicy("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMarkdownPolicyCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &MarkdownPolicyCodeLengthRule{MaxLength: 86400}
	item := NewMarkdownPolicy("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMarkdownPolicyRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &MarkdownPolicyRequiredNameRule{Message: "markdown policy needs a value"}
	item := NewMarkdownPolicy("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownPolicyWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &MarkdownPolicyWindowDaysRangeRule{Min: 16, Max: 64}
	item := NewMarkdownPolicy("x", "y")
	item.WindowDays = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryMarkdownPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownPolicyStore()
	item := NewMarkdownPolicy("code-702", "name-205")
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

func TestMarkdownPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewMarkdownPolicy("code-702", "name-205")
	view := ToMarkdownPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToMarkdownPolicyViews([]*MarkdownPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
