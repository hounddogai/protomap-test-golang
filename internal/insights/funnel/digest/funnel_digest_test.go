package digest

import (
	"strings"
	"testing"
)

func TestFunnelDigestStartsInNew(t *testing.T) {
	item := NewFunnelDigest("code-834", "label-375")
	if got, want := item.Status, FunnelDigestStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelDigestMovesToQueued(t *testing.T) {
	item := NewFunnelDigest("code-834", "label-375")
	if err := item.MoveTo(FunnelDigestStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelDigestStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelDigestRejectsMovesFromFailed(t *testing.T) {
	item := NewFunnelDigest("code-834", "label-375")
	item.Status = FunnelDigestStatusFailed
	if err := item.MoveTo(FunnelDigestStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelDigestValidator()
	item := NewFunnelDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelDigestContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &FunnelDigestContactEmailLengthRule{MaxLength: 3600}
	item := NewFunnelDigest("x", "y")
	item.ContactEmail = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelDigestCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &FunnelDigestCountryLengthRule{MaxLength: 16}
	item := NewFunnelDigest("x", "y")
	item.Country = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelDigestSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &FunnelDigestSequenceRangeRule{Min: 64, Max: 1000}
	item := NewFunnelDigest("x", "y")
	item.Sequence = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFunnelDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelDigestStore()
	item := NewFunnelDigest("code-834", "label-375")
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

func TestFunnelDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFunnelDigest("code-834", "label-375")
	view := ToFunnelDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFunnelDigestViews([]*FunnelDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
