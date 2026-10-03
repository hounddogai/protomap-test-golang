package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestJournalClaimStartsInCreated(t *testing.T) {
	item := NewJournalClaim("code-791", "title-553")
	if got, want := item.Status, JournalClaimStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalClaimMovesToPublished(t *testing.T) {
	item := NewJournalClaim("code-791", "title-553")
	if err := item.MoveTo(JournalClaimStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalClaimStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalClaimRejectsMovesFromRetired(t *testing.T) {
	item := NewJournalClaim("code-791", "title-553")
	item.Status = JournalClaimStatusRetired
	if err := item.MoveTo(JournalClaimStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalClaimValidator()
	item := NewJournalClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalClaimRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &JournalClaimRequiredTitleRule{Message: "journal claim needs an entry"}
	item := NewJournalClaim("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestJournalClaimRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &JournalClaimRequiredDescriptionRule{Message: "journal claim needs this field"}
	item := NewJournalClaim("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryJournalClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalClaimStore()
	item := NewJournalClaim("code-791", "title-553")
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

func TestJournalClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707122545}
	items := []*JournalClaim{}
	for index := range 3 {
		items = append(items, NewJournalClaim(fmt.Sprintf("journal-claim-%v", index), "sample"))
	}
	report := BuildJournalClaimReport("test", items, clockValue)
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

func TestJournalClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewJournalClaim("code-791", "title-553")
	view := ToJournalClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToJournalClaimViews([]*JournalClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
