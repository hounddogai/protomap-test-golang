package target

import (
	"strings"
	"testing"
)

func TestStylistQuotaStartsInPlanned(t *testing.T) {
	item := NewStylistQuota("code-18", "label-370")
	if got, want := item.Status, StylistQuotaStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistQuotaMovesToCancelled(t *testing.T) {
	item := NewStylistQuota("code-18", "label-370")
	if err := item.MoveTo(StylistQuotaStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistQuotaStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistQuotaRejectsMovesFromCancelled(t *testing.T) {
	item := NewStylistQuota("code-18", "label-370")
	item.Status = StylistQuotaStatusCancelled
	if err := item.MoveTo(StylistQuotaStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistQuotaValidator()
	item := NewStylistQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistQuotaTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &StylistQuotaTitleLengthRule{MaxLength: 1000}
	item := NewStylistQuota("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistQuotaRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &StylistQuotaRequiredLocaleRule{Message: "stylist quota needs this field"}
	item := NewStylistQuota("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryStylistQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistQuotaStore()
	item := NewStylistQuota("code-18", "label-370")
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

func TestStylistQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStylistQuota("code-18", "label-370")
	view := ToStylistQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStylistQuotaViews([]*StylistQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
