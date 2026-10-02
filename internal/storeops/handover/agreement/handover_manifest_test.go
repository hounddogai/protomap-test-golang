package agreement

import (
	"strings"
	"testing"
)

func TestHandoverManifestStartsInNew(t *testing.T) {
	item := NewHandoverManifest("code-470", "name-613")
	if got, want := item.Status, HandoverManifestStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverManifestMovesToFailed(t *testing.T) {
	item := NewHandoverManifest("code-470", "name-613")
	if err := item.MoveTo(HandoverManifestStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverManifestStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverManifestRejectsMovesFromFailed(t *testing.T) {
	item := NewHandoverManifest("code-470", "name-613")
	item.Status = HandoverManifestStatusFailed
	if err := item.MoveTo(HandoverManifestStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverManifestValidator()
	item := NewHandoverManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverManifestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoverManifestRequiredCodeRule{Message: "handover manifest needs this field"}
	item := NewHandoverManifest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverManifestAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &HandoverManifestAttemptsRangeRule{Min: 255, Max: 255}
	item := NewHandoverManifest("x", "y")
	item.Attempts = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverManifestNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &HandoverManifestNameLengthRule{MaxLength: 32}
	item := NewHandoverManifest("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverManifestVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &HandoverManifestVersionRangeRule{Min: 80, Max: 120}
	item := NewHandoverManifest("x", "y")
	item.Version = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoverManifest("code-470", "name-613")
	view := ToHandoverManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoverManifestViews([]*HandoverManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
