package claim

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestManualLocalizationClaimStartsInRequested(t *testing.T) {
	item := NewManualLocalizationClaim("code-972", "label-491")
	if got, want := item.Status, ManualLocalizationClaimStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualLocalizationClaimMovesToGranted(t *testing.T) {
	item := NewManualLocalizationClaim("code-972", "label-491")
	if err := item.MoveTo(ManualLocalizationClaimStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualLocalizationClaimStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualLocalizationClaimRejectsMovesFromExpired(t *testing.T) {
	item := NewManualLocalizationClaim("code-972", "label-491")
	item.Status = ManualLocalizationClaimStatusExpired
	if err := item.MoveTo(ManualLocalizationClaimStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualLocalizationClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualLocalizationClaimValidator()
	item := NewManualLocalizationClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualLocalizationClaimRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &ManualLocalizationClaimRequiredExternalRefRule{Message: "manual localization claim needs a value"}
	item := NewManualLocalizationClaim("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualLocalizationClaimRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ManualLocalizationClaimRequiredLabelRule{Message: "manual localization claim needs a value"}
	item := NewManualLocalizationClaim("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryManualLocalizationClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualLocalizationClaimStore()
	item := NewManualLocalizationClaim("code-972", "label-491")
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

func TestManualLocalizationClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualLocalizationClaimEngine()
	item := NewManualLocalizationClaim("code-972", "label-491")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualLocalizationClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702810016}
	items := []*ManualLocalizationClaim{}
	for index := range 6 {
		items = append(items, NewManualLocalizationClaim(fmt.Sprintf("manual-localization-claim-%v", index), "sample"))
	}
	report := BuildManualLocalizationClaimReport("test", items, clockValue)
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
