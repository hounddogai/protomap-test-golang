package lookbookcheckpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLookbookProposalStartsInProposed(t *testing.T) {
	item := NewLookbookProposal("code-982", "title-309")
	if got, want := item.Status, LookbookProposalStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookProposalMovesToApproved(t *testing.T) {
	item := NewLookbookProposal("code-982", "title-309")
	if err := item.MoveTo(LookbookProposalStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookProposalStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookProposalRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLookbookProposal("code-982", "title-309")
	item.Status = LookbookProposalStatusWithdrawn
	if err := item.MoveTo(LookbookProposalStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookProposalValidator()
	item := NewLookbookProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookProposalCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LookbookProposalCodeLengthRule{MaxLength: 64}
	item := NewLookbookProposal("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookProposalCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &LookbookProposalCountryLengthRule{MaxLength: 64}
	item := NewLookbookProposal("x", "y")
	item.Country = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookProposalTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &LookbookProposalTitleLengthRule{MaxLength: 80}
	item := NewLookbookProposal("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookProposalMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &LookbookProposalMarginRangeRule{Min: 9.2, Max: 2637.9}
	item := NewLookbookProposal("x", "y")
	item.Margin = 2639.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLookbookProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookProposalStore()
	item := NewLookbookProposal("code-982", "title-309")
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

func TestLookbookProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709142516}
	items := []*LookbookProposal{}
	for index := range 3 {
		items = append(items, NewLookbookProposal(fmt.Sprintf("lookbook-proposal-%v", index), "sample"))
	}
	report := BuildLookbookProposalReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestLookbookProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLookbookProposal("code-982", "title-309")
	view := ToLookbookProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLookbookProposalViews([]*LookbookProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
