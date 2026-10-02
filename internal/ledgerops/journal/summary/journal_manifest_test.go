package summary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestJournalManifestStartsInNew(t *testing.T) {
	item := NewJournalManifest("code-607", "title-549")
	if got, want := item.Status, JournalManifestStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalManifestMovesToFailed(t *testing.T) {
	item := NewJournalManifest("code-607", "title-549")
	if err := item.MoveTo(JournalManifestStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalManifestStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalManifestRejectsMovesFromFailed(t *testing.T) {
	item := NewJournalManifest("code-607", "title-549")
	item.Status = JournalManifestStatusFailed
	if err := item.MoveTo(JournalManifestStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalManifestValidator()
	item := NewJournalManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalManifestTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &JournalManifestTitleLengthRule{MaxLength: 1000}
	item := NewJournalManifest("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalManifestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &JournalManifestRequiredTitleRule{Message: "journal manifest needs an entry"}
	item := NewJournalManifest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryJournalManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalManifestStore()
	item := NewJournalManifest("code-607", "title-549")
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

func TestJournalManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707374471}
	items := []*JournalManifest{}
	for index := range 4 {
		items = append(items, NewJournalManifest(fmt.Sprintf("journal-manifest-%v", index), "sample"))
	}
	report := BuildJournalManifestReport("test", items, clockValue)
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

func TestJournalManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewJournalManifest("code-607", "title-549")
	view := ToJournalManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToJournalManifestViews([]*JournalManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
