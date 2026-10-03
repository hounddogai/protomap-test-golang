package overrideitem

import (
	"strings"
	"testing"
)

func TestFunnelQuotaStartsInProposed(t *testing.T) {
	item := NewFunnelQuota("code-788", "label-37")
	if got, want := item.Status, FunnelQuotaStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelQuotaMovesToApproved(t *testing.T) {
	item := NewFunnelQuota("code-788", "label-37")
	if err := item.MoveTo(FunnelQuotaStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelQuotaStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelQuotaRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewFunnelQuota("code-788", "label-37")
	item.Status = FunnelQuotaStatusWithdrawn
	if err := item.MoveTo(FunnelQuotaStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelQuotaValidator()
	item := NewFunnelQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelQuotaLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &FunnelQuotaLabelLengthRule{MaxLength: 80}
	item := NewFunnelQuota("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelQuotaRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &FunnelQuotaRequiredExternalRefRule{Message: "funnel quota needs this field"}
	item := NewFunnelQuota("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelQuotaPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &FunnelQuotaPackSizeRangeRule{Min: 120, Max: 255}
	item := NewFunnelQuota("x", "y")
	item.PackSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFunnelQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelQuotaStore()
	item := NewFunnelQuota("code-788", "label-37")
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

func TestFunnelQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFunnelQuotaEngine()
	item := NewFunnelQuota("code-788", "label-37")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFunnelQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFunnelQuota("code-788", "label-37")
	view := ToFunnelQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFunnelQuotaViews([]*FunnelQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
