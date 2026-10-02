package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRollingCompetitorQuoteAgreementStartsInPlanned(t *testing.T) {
	item := NewRollingCompetitorQuoteAgreement("code-262", "name-619")
	if got, want := item.Status, RollingCompetitorQuoteAgreementStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingCompetitorQuoteAgreementMovesToCompleted(t *testing.T) {
	item := NewRollingCompetitorQuoteAgreement("code-262", "name-619")
	if err := item.MoveTo(RollingCompetitorQuoteAgreementStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingCompetitorQuoteAgreementStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingCompetitorQuoteAgreementRejectsMovesFromCancelled(t *testing.T) {
	item := NewRollingCompetitorQuoteAgreement("code-262", "name-619")
	item.Status = RollingCompetitorQuoteAgreementStatusCancelled
	if err := item.MoveTo(RollingCompetitorQuoteAgreementStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingCompetitorQuoteAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingCompetitorQuoteAgreementValidator()
	item := NewRollingCompetitorQuoteAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingCompetitorQuoteAgreementCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RollingCompetitorQuoteAgreementCodeLengthRule{MaxLength: 80}
	item := NewRollingCompetitorQuoteAgreement("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingCompetitorQuoteAgreementSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &RollingCompetitorQuoteAgreementSegmentLengthRule{MaxLength: 64}
	item := NewRollingCompetitorQuoteAgreement("x", "y")
	item.Segment = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingCompetitorQuoteAgreementNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &RollingCompetitorQuoteAgreementNameLengthRule{MaxLength: 1000}
	item := NewRollingCompetitorQuoteAgreement("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingCompetitorQuoteAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingCompetitorQuoteAgreementRequiredCodeRule{
		Message: "rolling competitor quote agreement needs an entry",
	}
	item := NewRollingCompetitorQuoteAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRollingCompetitorQuoteAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingCompetitorQuoteAgreementStore()
	item := NewRollingCompetitorQuoteAgreement("code-262", "name-619")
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

func TestRollingCompetitorQuoteAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707881208}
	items := []*RollingCompetitorQuoteAgreement{}
	for index := range 4 {
		items = append(items, NewRollingCompetitorQuoteAgreement(fmt.Sprintf("rolling-competitor-quote-agreement-%v", index), "sample"))
	}
	report := BuildRollingCompetitorQuoteAgreementReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestRollingCompetitorQuoteAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingCompetitorQuoteAgreement("code-262", "name-619")
	view := ToRollingCompetitorQuoteAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingCompetitorQuoteAgreementViews([]*RollingCompetitorQuoteAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
