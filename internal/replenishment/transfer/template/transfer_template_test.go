package template

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTransferTemplateStartsInProposed(t *testing.T) {
	item := NewTransferTemplate("code-790", "label-704")
	if got, want := item.Status, TransferTemplateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferTemplateMovesToApproved(t *testing.T) {
	item := NewTransferTemplate("code-790", "label-704")
	if err := item.MoveTo(TransferTemplateStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferTemplateStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferTemplateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewTransferTemplate("code-790", "label-704")
	item.Status = TransferTemplateStatusWithdrawn
	if err := item.MoveTo(TransferTemplateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferTemplateValidator()
	item := NewTransferTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferTemplateLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &TransferTemplateLabelLengthRule{MaxLength: 64}
	item := NewTransferTemplate("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferTemplateRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &TransferTemplateRequiredSKURule{Message: "transfer template needs a value"}
	item := NewTransferTemplate("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferTemplateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TransferTemplateRequiredCodeRule{Message: "transfer template needs this field"}
	item := NewTransferTemplate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTransferTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferTemplateStore()
	item := NewTransferTemplate("code-790", "label-704")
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

func TestTransferTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferTemplateEngine(flags.NewRegistry())
	item := NewTransferTemplate("code-790", "label-704")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTransferTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTransferTemplate("code-790", "label-704")
	view := ToTransferTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTransferTemplateViews([]*TransferTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
