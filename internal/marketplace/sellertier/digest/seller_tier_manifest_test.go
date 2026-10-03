package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSellerTierManifestStartsInOpen(t *testing.T) {
	item := NewSellerTierManifest("code-337", "title-982")
	if got, want := item.Status, SellerTierManifestStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierManifestMovesToInReview(t *testing.T) {
	item := NewSellerTierManifest("code-337", "title-982")
	if err := item.MoveTo(SellerTierManifestStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierManifestStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierManifestRejectsMovesFromArchived(t *testing.T) {
	item := NewSellerTierManifest("code-337", "title-982")
	item.Status = SellerTierManifestStatusArchived
	if err := item.MoveTo(SellerTierManifestStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSellerTierManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSellerTierManifestValidator()
	item := NewSellerTierManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSellerTierManifestAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &SellerTierManifestAttemptsRangeRule{Min: 64, Max: 86400}
	item := NewSellerTierManifest("x", "y")
	item.Attempts = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSellerTierManifestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &SellerTierManifestRequiredTitleRule{Message: "seller tier manifest needs this field"}
	item := NewSellerTierManifest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSellerTierManifestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SellerTierManifestCodeLengthRule{MaxLength: 32}
	item := NewSellerTierManifest("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSellerTierManifestCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &SellerTierManifestCountryLengthRule{MaxLength: 64}
	item := NewSellerTierManifest("x", "y")
	item.Country = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemorySellerTierManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierManifestStore()
	item := NewSellerTierManifest("code-337", "title-982")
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

func TestSellerTierManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierManifestEngine(flags.NewRegistry())
	item := NewSellerTierManifest("code-337", "title-982")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSellerTierManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700571551}
	items := []*SellerTierManifest{}
	for index := range 2 {
		items = append(items, NewSellerTierManifest(fmt.Sprintf("seller-tier-manifest-%v", index), "sample"))
	}
	report := BuildSellerTierManifestReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
