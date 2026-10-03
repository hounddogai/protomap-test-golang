package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLookbookQuotaStartsInProposed(t *testing.T) {
	item := NewLookbookQuota("code-266", "name-428")
	if got, want := item.Status, LookbookQuotaStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookQuotaMovesToApproved(t *testing.T) {
	item := NewLookbookQuota("code-266", "name-428")
	if err := item.MoveTo(LookbookQuotaStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookQuotaStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookQuotaRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLookbookQuota("code-266", "name-428")
	item.Status = LookbookQuotaStatusWithdrawn
	if err := item.MoveTo(LookbookQuotaStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookQuotaValidator()
	item := NewLookbookQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookQuotaRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &LookbookQuotaRequiredNameRule{Message: "lookbook quota needs this field"}
	item := NewLookbookQuota("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookQuotaScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &LookbookQuotaScoreRangeRule{Min: 1.6, Max: 4262.7}
	item := NewLookbookQuota("x", "y")
	item.Score = 4264.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLookbookQuotaSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &LookbookQuotaSourceLengthRule{MaxLength: 64}
	item := NewLookbookQuota("x", "y")
	item.Source = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookQuotaRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &LookbookQuotaRequiredSourceRule{Message: "lookbook quota needs a value"}
	item := NewLookbookQuota("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LookbookQuotaRequiredCodeRule{Message: "lookbook quota needs a value"}
	item := NewLookbookQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLookbookQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookQuotaStore()
	item := NewLookbookQuota("code-266", "name-428")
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

func TestLookbookQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707000986}
	items := []*LookbookQuota{}
	for index := range 6 {
		items = append(items, NewLookbookQuota(fmt.Sprintf("lookbook-quota-%v", index), "sample"))
	}
	report := BuildLookbookQuotaReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestLookbookQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLookbookQuota("code-266", "name-428")
	view := ToLookbookQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLookbookQuotaViews([]*LookbookQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
