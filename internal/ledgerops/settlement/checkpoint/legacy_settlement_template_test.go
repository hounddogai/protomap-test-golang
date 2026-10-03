package checkpoint

import (
	"strings"
	"testing"
)

func TestLegacySettlementTemplateStartsInOpen(t *testing.T) {
	item := NewLegacySettlementTemplate("code-521", "title-945")
	if got, want := item.Status, LegacySettlementTemplateStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacySettlementTemplateMovesToInReview(t *testing.T) {
	item := NewLegacySettlementTemplate("code-521", "title-945")
	if err := item.MoveTo(LegacySettlementTemplateStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacySettlementTemplateStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacySettlementTemplateRejectsMovesFromArchived(t *testing.T) {
	item := NewLegacySettlementTemplate("code-521", "title-945")
	item.Status = LegacySettlementTemplateStatusArchived
	if err := item.MoveTo(LegacySettlementTemplateStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacySettlementTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacySettlementTemplateEngine()
	item := NewLegacySettlementTemplate("code-521", "title-945")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacySettlementTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacySettlementTemplate("code-521", "title-945")
	view := ToLegacySettlementTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacySettlementTemplateViews([]*LegacySettlementTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
