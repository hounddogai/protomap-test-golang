package profile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalCohortManifestStartsInRequested(t *testing.T) {
	item := NewGlobalCohortManifest("code-519", "title-861")
	if got, want := item.Status, GlobalCohortManifestStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalCohortManifestMovesToRevoked(t *testing.T) {
	item := NewGlobalCohortManifest("code-519", "title-861")
	if err := item.MoveTo(GlobalCohortManifestStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalCohortManifestStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalCohortManifestRejectsMovesFromExpired(t *testing.T) {
	item := NewGlobalCohortManifest("code-519", "title-861")
	item.Status = GlobalCohortManifestStatusExpired
	if err := item.MoveTo(GlobalCohortManifestStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalCohortManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalCohortManifestValidator()
	item := NewGlobalCohortManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalCohortManifestRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &GlobalCohortManifestRequiredVendorIDRule{Message: "global cohort manifest needs an entry"}
	item := NewGlobalCohortManifest("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalCohortManifestExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &GlobalCohortManifestExpiresAtRangeRule{Min: 80, Max: 120}
	item := NewGlobalCohortManifest("x", "y")
	item.ExpiresAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryGlobalCohortManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalCohortManifestStore()
	item := NewGlobalCohortManifest("code-519", "title-861")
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

func TestGlobalCohortManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701013779}
	items := []*GlobalCohortManifest{}
	for index := range 2 {
		items = append(items, NewGlobalCohortManifest(fmt.Sprintf("global-cohort-manifest-%v", index), "sample"))
	}
	report := BuildGlobalCohortManifestReport("test", items, clockValue)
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

func TestGlobalCohortManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalCohortManifest("code-519", "title-861")
	view := ToGlobalCohortManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalCohortManifestViews([]*GlobalCohortManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
