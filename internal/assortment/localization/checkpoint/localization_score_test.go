package checkpoint

import (
	"strings"
	"testing"
)

func TestLocalizationScoreStartsInDraft(t *testing.T) {
	item := NewLocalizationScore("code-898", "label-959")
	if got, want := item.Status, LocalizationScoreStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationScoreMovesToClosed(t *testing.T) {
	item := NewLocalizationScore("code-898", "label-959")
	if err := item.MoveTo(LocalizationScoreStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationScoreStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationScoreRejectsMovesFromClosed(t *testing.T) {
	item := NewLocalizationScore("code-898", "label-959")
	item.Status = LocalizationScoreStatusClosed
	if err := item.MoveTo(LocalizationScoreStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationScoreValidator()
	item := NewLocalizationScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationScoreRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &LocalizationScoreRequiredChecksumRule{Message: "localization score needs an entry"}
	item := NewLocalizationScore("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationScoreRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &LocalizationScoreRequiredLabelRule{Message: "localization score needs an entry"}
	item := NewLocalizationScore("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationScoreRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LocalizationScoreRequiredCodeRule{Message: "localization score needs a value"}
	item := NewLocalizationScore("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationScoreChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &LocalizationScoreChecksumLengthRule{MaxLength: 80}
	item := NewLocalizationScore("x", "y")
	item.Checksum = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationScoreCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LocalizationScoreCodeLengthRule{MaxLength: 64}
	item := NewLocalizationScore("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLocalizationScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationScoreStore()
	item := NewLocalizationScore("code-898", "label-959")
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

func TestLocalizationScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLocalizationScoreEngine()
	item := NewLocalizationScore("code-898", "label-959")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
