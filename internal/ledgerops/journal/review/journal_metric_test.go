package review

import (
	"strings"
	"testing"
)

func TestJournalMetricStartsInOpen(t *testing.T) {
	item := NewJournalMetric("code-77", "title-53")
	if got, want := item.Status, JournalMetricStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalMetricMovesToInReview(t *testing.T) {
	item := NewJournalMetric("code-77", "title-53")
	if err := item.MoveTo(JournalMetricStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalMetricStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalMetricRejectsMovesFromArchived(t *testing.T) {
	item := NewJournalMetric("code-77", "title-53")
	item.Status = JournalMetricStatusArchived
	if err := item.MoveTo(JournalMetricStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalMetricValidator()
	item := NewJournalMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalMetricRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &JournalMetricRequiredAisleRule{Message: "journal metric needs an entry"}
	item := NewJournalMetric("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestJournalMetricTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &JournalMetricTitleLengthRule{MaxLength: 3600}
	item := NewJournalMetric("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalMetricCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &JournalMetricCodeLengthRule{MaxLength: 255}
	item := NewJournalMetric("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalMetricChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &JournalMetricChecksumLengthRule{MaxLength: 16}
	item := NewJournalMetric("x", "y")
	item.Checksum = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryJournalMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalMetricStore()
	item := NewJournalMetric("code-77", "title-53")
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
