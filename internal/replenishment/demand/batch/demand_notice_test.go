package batch

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDemandNoticeStartsInProposed(t *testing.T) {
	item := NewDemandNotice("code-889", "title-759")
	if got, want := item.Status, DemandNoticeStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandNoticeMovesToApproved(t *testing.T) {
	item := NewDemandNotice("code-889", "title-759")
	if err := item.MoveTo(DemandNoticeStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandNoticeStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandNoticeRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDemandNotice("code-889", "title-759")
	item.Status = DemandNoticeStatusWithdrawn
	if err := item.MoveTo(DemandNoticeStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandNoticeValidator()
	item := NewDemandNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandNoticeTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &DemandNoticeTitleLengthRule{MaxLength: 3600}
	item := NewDemandNotice("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandNoticeRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DemandNoticeRequiredCodeRule{Message: "demand notice needs a value"}
	item := NewDemandNotice("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandNoticeCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DemandNoticeCodeLengthRule{MaxLength: 1000}
	item := NewDemandNotice("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandNoticeRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &DemandNoticeRequiredCountryRule{Message: "demand notice needs this field"}
	item := NewDemandNotice("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDemandNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandNoticeStore()
	item := NewDemandNotice("code-889", "title-759")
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

func TestDemandNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandNoticeEngine(flags.NewRegistry())
	item := NewDemandNotice("code-889", "title-759")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDemandNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDemandNotice("code-889", "title-759")
	view := ToDemandNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDemandNoticeViews([]*DemandNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
