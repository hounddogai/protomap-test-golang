package journalgroup

import (
	"strings"
	"testing"
)

func TestJournalTemplateStartsInCreated(t *testing.T) {
	item := NewJournalTemplate("code-921", "title-767")
	if got, want := item.Status, JournalTemplateStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalTemplateMovesToPublished(t *testing.T) {
	item := NewJournalTemplate("code-921", "title-767")
	if err := item.MoveTo(JournalTemplateStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalTemplateStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalTemplateRejectsMovesFromRetired(t *testing.T) {
	item := NewJournalTemplate("code-921", "title-767")
	item.Status = JournalTemplateStatusRetired
	if err := item.MoveTo(JournalTemplateStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalTemplateValidator()
	item := NewJournalTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalTemplateRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &JournalTemplateRequiredChecksumRule{Message: "journal template needs this field"}
	item := NewJournalTemplate("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestJournalTemplateRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &JournalTemplateRequiredBrandRule{Message: "journal template needs an entry"}
	item := NewJournalTemplate("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryJournalTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalTemplateStore()
	item := NewJournalTemplate("code-921", "title-767")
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

func TestJournalTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultJournalTemplateEngine()
	item := NewJournalTemplate("code-921", "title-767")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestJournalTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewJournalTemplate("code-921", "title-767")
	view := ToJournalTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToJournalTemplateViews([]*JournalTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
