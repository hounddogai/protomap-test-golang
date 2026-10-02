package budget

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCappedOnboardingQuotaStartsInNew(t *testing.T) {
	item := NewCappedOnboardingQuota("code-975", "name-597")
	if got, want := item.Status, CappedOnboardingQuotaStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedOnboardingQuotaMovesToQueued(t *testing.T) {
	item := NewCappedOnboardingQuota("code-975", "name-597")
	if err := item.MoveTo(CappedOnboardingQuotaStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedOnboardingQuotaStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedOnboardingQuotaRejectsMovesFromFailed(t *testing.T) {
	item := NewCappedOnboardingQuota("code-975", "name-597")
	item.Status = CappedOnboardingQuotaStatusFailed
	if err := item.MoveTo(CappedOnboardingQuotaStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedOnboardingQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedOnboardingQuotaEngine(flags.NewRegistry())
	item := NewCappedOnboardingQuota("code-975", "name-597")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedOnboardingQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedOnboardingQuota("code-975", "name-597")
	view := ToCappedOnboardingQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedOnboardingQuotaViews([]*CappedOnboardingQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
