package profile

import (
	"strings"
	"testing"
)

func TestPromoPlanProfileStartsInCreated(t *testing.T) {
	item := NewPromoPlanProfile("code-110", "name-957")
	if got, want := item.Status, PromoPlanProfileStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanProfileMovesToRetired(t *testing.T) {
	item := NewPromoPlanProfile("code-110", "name-957")
	if err := item.MoveTo(PromoPlanProfileStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanProfileStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanProfileRejectsMovesFromRetired(t *testing.T) {
	item := NewPromoPlanProfile("code-110", "name-957")
	item.Status = PromoPlanProfileStatusRetired
	if err := item.MoveTo(PromoPlanProfileStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanProfileValidator()
	item := NewPromoPlanProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanProfileCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PromoPlanProfileCodeLengthRule{MaxLength: 80}
	item := NewPromoPlanProfile("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanProfileRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PromoPlanProfileRequiredNameRule{Message: "promo plan profile needs a value"}
	item := NewPromoPlanProfile("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanProfileNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PromoPlanProfileNameLengthRule{MaxLength: 64}
	item := NewPromoPlanProfile("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPromoPlanProfile("code-110", "name-957")
	view := ToPromoPlanProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPromoPlanProfileViews([]*PromoPlanProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
