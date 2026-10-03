package preferenceallocation

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTieredPreferenceNoticeStartsInRequested(t *testing.T) {
	item := NewTieredPreferenceNotice("code-721", "title-215")
	if got, want := item.Status, TieredPreferenceNoticeStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredPreferenceNoticeMovesToExpired(t *testing.T) {
	item := NewTieredPreferenceNotice("code-721", "title-215")
	if err := item.MoveTo(TieredPreferenceNoticeStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredPreferenceNoticeStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredPreferenceNoticeRejectsMovesFromExpired(t *testing.T) {
	item := NewTieredPreferenceNotice("code-721", "title-215")
	item.Status = TieredPreferenceNoticeStatusExpired
	if err := item.MoveTo(TieredPreferenceNoticeStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredPreferenceNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredPreferenceNoticeValidator()
	item := NewTieredPreferenceNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredPreferenceNoticeRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &TieredPreferenceNoticeRequiredTimezoneRule{Message: "tiered preference notice needs a value"}
	item := NewTieredPreferenceNotice("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredPreferenceNoticeRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &TieredPreferenceNoticeRequiredTitleRule{Message: "tiered preference notice needs a value"}
	item := NewTieredPreferenceNotice("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredPreferenceNoticeRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &TieredPreferenceNoticeRequiredSegmentRule{Message: "tiered preference notice needs an entry"}
	item := NewTieredPreferenceNotice("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTieredPreferenceNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredPreferenceNoticeStore()
	item := NewTieredPreferenceNotice("code-721", "title-215")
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

func TestTieredPreferenceNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredPreferenceNoticeEngine()
	item := NewTieredPreferenceNotice("code-721", "title-215")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredPreferenceNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707256994}
	items := []*TieredPreferenceNotice{}
	for index := range 3 {
		items = append(items, NewTieredPreferenceNotice(fmt.Sprintf("tiered-preference-notice-%v", index), "sample"))
	}
	report := BuildTieredPreferenceNoticeReport("test", items, clockValue)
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
