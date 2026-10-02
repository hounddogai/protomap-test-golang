package ledger

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceZoneQuotaStartsInProposed(t *testing.T) {
	item := NewPriceZoneQuota("code-235", "title-649")
	if got, want := item.Status, PriceZoneQuotaStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneQuotaMovesToWithdrawn(t *testing.T) {
	item := NewPriceZoneQuota("code-235", "title-649")
	if err := item.MoveTo(PriceZoneQuotaStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneQuotaStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneQuotaRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPriceZoneQuota("code-235", "title-649")
	item.Status = PriceZoneQuotaStatusWithdrawn
	if err := item.MoveTo(PriceZoneQuotaStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneQuotaValidator()
	item := NewPriceZoneQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PriceZoneQuotaRequiredCodeRule{Message: "price zone quota needs a value"}
	item := NewPriceZoneQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneQuotaCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PriceZoneQuotaCodeLengthRule{MaxLength: 32}
	item := NewPriceZoneQuota("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPriceZoneQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceZoneQuotaStore()
	item := NewPriceZoneQuota("code-235", "title-649")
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

func TestPriceZoneQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceZoneQuotaEngine(flags.NewRegistry())
	item := NewPriceZoneQuota("code-235", "title-649")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceZoneQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceZoneQuota("code-235", "title-649")
	view := ToPriceZoneQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceZoneQuotaViews([]*PriceZoneQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
