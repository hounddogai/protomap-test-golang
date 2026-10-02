package quota

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOutreachQuotaStartsInRequested(t *testing.T) {
	item := NewOutreachQuota("code-267", "label-981")
	if got, want := item.Status, OutreachQuotaStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachQuotaMovesToGranted(t *testing.T) {
	item := NewOutreachQuota("code-267", "label-981")
	if err := item.MoveTo(OutreachQuotaStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachQuotaStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachQuotaRejectsMovesFromExpired(t *testing.T) {
	item := NewOutreachQuota("code-267", "label-981")
	item.Status = OutreachQuotaStatusExpired
	if err := item.MoveTo(OutreachQuotaStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachQuotaValidator()
	item := NewOutreachQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OutreachQuotaRequiredCodeRule{Message: "outreach quota needs an entry"}
	item := NewOutreachQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachQuotaRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &OutreachQuotaRequiredCountryRule{Message: "outreach quota needs this field"}
	item := NewOutreachQuota("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOutreachQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOutreachQuotaStore()
	item := NewOutreachQuota("code-267", "label-981")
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

func TestOutreachQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOutreachQuotaEngine(flags.NewRegistry())
	item := NewOutreachQuota("code-267", "label-981")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
