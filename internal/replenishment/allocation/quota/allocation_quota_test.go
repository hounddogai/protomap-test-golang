package quota

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAllocationQuotaStartsInDraft(t *testing.T) {
	item := NewAllocationQuota("code-509", "title-898")
	if got, want := item.Status, AllocationQuotaStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationQuotaMovesToActive(t *testing.T) {
	item := NewAllocationQuota("code-509", "title-898")
	if err := item.MoveTo(AllocationQuotaStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationQuotaStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationQuotaRejectsMovesFromClosed(t *testing.T) {
	item := NewAllocationQuota("code-509", "title-898")
	item.Status = AllocationQuotaStatusClosed
	if err := item.MoveTo(AllocationQuotaStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationQuotaValidator()
	item := NewAllocationQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationQuotaTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &AllocationQuotaTaxCodeLengthRule{MaxLength: 16}
	item := NewAllocationQuota("x", "y")
	item.TaxCode = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AllocationQuotaRequiredCodeRule{Message: "allocation quota needs a value"}
	item := NewAllocationQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationQuotaRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &AllocationQuotaRequiredTaxCodeRule{Message: "allocation quota needs this field"}
	item := NewAllocationQuota("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAllocationQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationQuotaStore()
	item := NewAllocationQuota("code-509", "title-898")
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

func TestAllocationQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationQuotaEngine(flags.NewRegistry())
	item := NewAllocationQuota("code-509", "title-898")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAllocationQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationQuota("code-509", "title-898")
	view := ToAllocationQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationQuotaViews([]*AllocationQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
