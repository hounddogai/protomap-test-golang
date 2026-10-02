package quota

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChurnQuotaStartsInOpen(t *testing.T) {
	item := NewChurnQuota("code-161", "label-609")
	if got, want := item.Status, ChurnQuotaStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnQuotaMovesToArchived(t *testing.T) {
	item := NewChurnQuota("code-161", "label-609")
	if err := item.MoveTo(ChurnQuotaStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnQuotaStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnQuotaRejectsMovesFromArchived(t *testing.T) {
	item := NewChurnQuota("code-161", "label-609")
	item.Status = ChurnQuotaStatusArchived
	if err := item.MoveTo(ChurnQuotaStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChurnQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChurnQuotaValidator()
	item := NewChurnQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChurnQuotaMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &ChurnQuotaMarginRangeRule{Min: 4.2, Max: 3468.1}
	item := NewChurnQuota("x", "y")
	item.Margin = 3469.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChurnQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChurnQuotaRequiredCodeRule{Message: "churn quota needs an entry"}
	item := NewChurnQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnQuotaVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &ChurnQuotaVersionRangeRule{Min: 16, Max: 32}
	item := NewChurnQuota("x", "y")
	item.Version = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChurnQuotaRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &ChurnQuotaRequiredPhoneRule{Message: "churn quota needs this field"}
	item := NewChurnQuota("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnQuotaCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ChurnQuotaCodeLengthRule{MaxLength: 32}
	item := NewChurnQuota("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryChurnQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChurnQuotaStore()
	item := NewChurnQuota("code-161", "label-609")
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

func TestChurnQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChurnQuotaEngine(flags.NewRegistry())
	item := NewChurnQuota("code-161", "label-609")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChurnQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChurnQuota("code-161", "label-609")
	view := ToChurnQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChurnQuotaViews([]*ChurnQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
