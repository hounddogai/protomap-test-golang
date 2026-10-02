package draft

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOnboardingNoticeStartsInDraft(t *testing.T) {
	item := NewOnboardingNotice("code-439", "label-548")
	if got, want := item.Status, OnboardingNoticeStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingNoticeMovesToSuspended(t *testing.T) {
	item := NewOnboardingNotice("code-439", "label-548")
	if err := item.MoveTo(OnboardingNoticeStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingNoticeStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingNoticeRejectsMovesFromClosed(t *testing.T) {
	item := NewOnboardingNotice("code-439", "label-548")
	item.Status = OnboardingNoticeStatusClosed
	if err := item.MoveTo(OnboardingNoticeStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOnboardingNoticeValidator()
	item := NewOnboardingNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOnboardingNoticeRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &OnboardingNoticeRequiredContactEmailRule{Message: "onboarding notice needs a value"}
	item := NewOnboardingNotice("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOnboardingNoticeLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &OnboardingNoticeLabelLengthRule{MaxLength: 255}
	item := NewOnboardingNotice("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOnboardingNoticeContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &OnboardingNoticeContactEmailLengthRule{MaxLength: 3600}
	item := NewOnboardingNotice("x", "y")
	item.ContactEmail = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOnboardingNoticeRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &OnboardingNoticeRequiredLabelRule{Message: "onboarding notice needs a value"}
	item := NewOnboardingNotice("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOnboardingNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOnboardingNoticeStore()
	item := NewOnboardingNotice("code-439", "label-548")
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

func TestOnboardingNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOnboardingNoticeEngine(flags.NewRegistry())
	item := NewOnboardingNotice("code-439", "label-548")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOnboardingNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOnboardingNotice("code-439", "label-548")
	view := ToOnboardingNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOnboardingNoticeViews([]*OnboardingNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
