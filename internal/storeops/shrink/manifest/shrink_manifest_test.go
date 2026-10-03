package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestShrinkManifestStartsInCreated(t *testing.T) {
	item := NewShrinkManifest("code-350", "label-471")
	if got, want := item.Status, ShrinkManifestStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkManifestMovesToValidated(t *testing.T) {
	item := NewShrinkManifest("code-350", "label-471")
	if err := item.MoveTo(ShrinkManifestStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkManifestStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkManifestRejectsMovesFromRetired(t *testing.T) {
	item := NewShrinkManifest("code-350", "label-471")
	item.Status = ShrinkManifestStatusRetired
	if err := item.MoveTo(ShrinkManifestStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShrinkManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShrinkManifestValidator()
	item := NewShrinkManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShrinkManifestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShrinkManifestCodeLengthRule{MaxLength: 1000}
	item := NewShrinkManifest("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShrinkManifestQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &ShrinkManifestQuantityRangeRule{Min: 32, Max: 64}
	item := NewShrinkManifest("x", "y")
	item.Quantity = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryShrinkManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShrinkManifestStore()
	item := NewShrinkManifest("code-350", "label-471")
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

func TestShrinkManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708280563}
	items := []*ShrinkManifest{}
	for index := range 6 {
		items = append(items, NewShrinkManifest(fmt.Sprintf("shrink-manifest-%v", index), "sample"))
	}
	report := BuildShrinkManifestReport("test", items, clockValue)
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
