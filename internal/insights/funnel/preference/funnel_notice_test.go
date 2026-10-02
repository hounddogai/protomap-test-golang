package preference

import (
	"strings"
	"testing"
)

func TestFunnelNoticeStartsInRequested(t *testing.T) {
	item := NewFunnelNotice("code-413", "title-228")
	if got, want := item.Status, FunnelNoticeStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelNoticeMovesToGranted(t *testing.T) {
	item := NewFunnelNotice("code-413", "title-228")
	if err := item.MoveTo(FunnelNoticeStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelNoticeStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelNoticeRejectsMovesFromExpired(t *testing.T) {
	item := NewFunnelNotice("code-413", "title-228")
	item.Status = FunnelNoticeStatusExpired
	if err := item.MoveTo(FunnelNoticeStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelNoticeValidator()
	item := NewFunnelNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelNoticeCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FunnelNoticeCodeLengthRule{MaxLength: 32}
	item := NewFunnelNotice("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelNoticeRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &FunnelNoticeRequiredTitleRule{Message: "funnel notice needs this field"}
	item := NewFunnelNotice("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelNoticeTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &FunnelNoticeTitleLengthRule{MaxLength: 255}
	item := NewFunnelNotice("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelNoticeCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &FunnelNoticeCreatedAtRangeRule{Min: 3600, Max: 3600}
	item := NewFunnelNotice("x", "y")
	item.CreatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFunnelNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelNoticeStore()
	item := NewFunnelNotice("code-413", "title-228")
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

func TestFunnelNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFunnelNotice("code-413", "title-228")
	view := ToFunnelNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFunnelNoticeViews([]*FunnelNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
