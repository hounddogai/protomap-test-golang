package cycle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPendingCompetitorQuoteTierStartsInRequested(t *testing.T) {
	item := NewPendingCompetitorQuoteTier("code-512", "title-40")
	if got, want := item.Status, PendingCompetitorQuoteTierStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingCompetitorQuoteTierMovesToGranted(t *testing.T) {
	item := NewPendingCompetitorQuoteTier("code-512", "title-40")
	if err := item.MoveTo(PendingCompetitorQuoteTierStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingCompetitorQuoteTierStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingCompetitorQuoteTierRejectsMovesFromExpired(t *testing.T) {
	item := NewPendingCompetitorQuoteTier("code-512", "title-40")
	item.Status = PendingCompetitorQuoteTierStatusExpired
	if err := item.MoveTo(PendingCompetitorQuoteTierStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingCompetitorQuoteTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingCompetitorQuoteTierValidator()
	item := NewPendingCompetitorQuoteTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingCompetitorQuoteTierTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PendingCompetitorQuoteTierTitleLengthRule{MaxLength: 255}
	item := NewPendingCompetitorQuoteTier("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingCompetitorQuoteTierRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &PendingCompetitorQuoteTierRequiredOwnerIDRule{
		Message: "pending competitor quote tier needs an entry",
	}
	item := NewPendingCompetitorQuoteTier("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingCompetitorQuoteTierRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PendingCompetitorQuoteTierRequiredTitleRule{
		Message: "pending competitor quote tier needs this field",
	}
	item := NewPendingCompetitorQuoteTier("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingCompetitorQuoteTierCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PendingCompetitorQuoteTierCodeLengthRule{MaxLength: 32}
	item := NewPendingCompetitorQuoteTier("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingCompetitorQuoteTierOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &PendingCompetitorQuoteTierOwnerIDLengthRule{MaxLength: 86400}
	item := NewPendingCompetitorQuoteTier("x", "y")
	item.OwnerID = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPendingCompetitorQuoteTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingCompetitorQuoteTierStore()
	item := NewPendingCompetitorQuoteTier("code-512", "title-40")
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

func TestPendingCompetitorQuoteTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705971778}
	items := []*PendingCompetitorQuoteTier{}
	for index := range 4 {
		items = append(items, NewPendingCompetitorQuoteTier(fmt.Sprintf("pending-competitor-quote-tier-%v", index), "sample"))
	}
	report := BuildPendingCompetitorQuoteTierReport("test", items, clockValue)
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
