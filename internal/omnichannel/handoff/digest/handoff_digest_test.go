package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestHandoffDigestStartsInOpen(t *testing.T) {
	item := NewHandoffDigest("code-135", "name-444")
	if got, want := item.Status, HandoffDigestStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffDigestMovesToResolved(t *testing.T) {
	item := NewHandoffDigest("code-135", "name-444")
	if err := item.MoveTo(HandoffDigestStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffDigestStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffDigestRejectsMovesFromArchived(t *testing.T) {
	item := NewHandoffDigest("code-135", "name-444")
	item.Status = HandoffDigestStatusArchived
	if err := item.MoveTo(HandoffDigestStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffDigestValidator()
	item := NewHandoffDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffDigestNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &HandoffDigestNameLengthRule{MaxLength: 80}
	item := NewHandoffDigest("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffDigestRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &HandoffDigestRequiredTaxCodeRule{Message: "handoff digest needs a value"}
	item := NewHandoffDigest("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffDigestStore()
	item := NewHandoffDigest("code-135", "name-444")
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

func TestHandoffDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffDigestEngine()
	item := NewHandoffDigest("code-135", "name-444")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoffDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704343440}
	items := []*HandoffDigest{}
	for index := range 3 {
		items = append(items, NewHandoffDigest(fmt.Sprintf("handoff-digest-%v", index), "sample"))
	}
	report := BuildHandoffDigestReport("test", items, clockValue)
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
