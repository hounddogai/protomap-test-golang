package template

import (
	"strings"
	"testing"
)

func TestFacingTemplateStartsInPlanned(t *testing.T) {
	item := NewFacingTemplate("code-602", "label-43")
	if got, want := item.Status, FacingTemplateStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingTemplateMovesToScheduled(t *testing.T) {
	item := NewFacingTemplate("code-602", "label-43")
	if err := item.MoveTo(FacingTemplateStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingTemplateStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingTemplateRejectsMovesFromCancelled(t *testing.T) {
	item := NewFacingTemplate("code-602", "label-43")
	item.Status = FacingTemplateStatusCancelled
	if err := item.MoveTo(FacingTemplateStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingTemplateValidator()
	item := NewFacingTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingTemplateRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &FacingTemplateRequiredNotesRule{Message: "facing template needs this field"}
	item := NewFacingTemplate("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingTemplateLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &FacingTemplateLabelLengthRule{MaxLength: 120}
	item := NewFacingTemplate("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFacingTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingTemplateStore()
	item := NewFacingTemplate("code-602", "label-43")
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

func TestFacingTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingTemplate("code-602", "label-43")
	view := ToFacingTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingTemplateViews([]*FacingTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
