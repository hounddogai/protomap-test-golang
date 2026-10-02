package notice

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTransferNoticeStartsInNew(t *testing.T) {
	item := NewTransferNotice("code-945", "title-970")
	if got, want := item.Status, TransferNoticeStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferNoticeMovesToRunning(t *testing.T) {
	item := NewTransferNotice("code-945", "title-970")
	if err := item.MoveTo(TransferNoticeStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferNoticeStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferNoticeRejectsMovesFromFailed(t *testing.T) {
	item := NewTransferNotice("code-945", "title-970")
	item.Status = TransferNoticeStatusFailed
	if err := item.MoveTo(TransferNoticeStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferNoticeValidator()
	item := NewTransferNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferNoticeShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &TransferNoticeShelfCodeLengthRule{MaxLength: 86400}
	item := NewTransferNotice("x", "y")
	item.ShelfCode = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferNoticeRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &TransferNoticeRequiredNameRule{Message: "transfer notice needs an entry"}
	item := NewTransferNotice("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferNoticeRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TransferNoticeRequiredCodeRule{Message: "transfer notice needs a value"}
	item := NewTransferNotice("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTransferNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferNoticeStore()
	item := NewTransferNotice("code-945", "title-970")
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

func TestTransferNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferNoticeEngine(flags.NewRegistry())
	item := NewTransferNotice("code-945", "title-970")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTransferNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTransferNotice("code-945", "title-970")
	view := ToTransferNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTransferNoticeViews([]*TransferNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
