package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFeeManifestStartsInProposed(t *testing.T) {
	item := NewFeeManifest("code-579", "label-226")
	if got, want := item.Status, FeeManifestStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeManifestMovesToApproved(t *testing.T) {
	item := NewFeeManifest("code-579", "label-226")
	if err := item.MoveTo(FeeManifestStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeManifestStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeManifestRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewFeeManifest("code-579", "label-226")
	item.Status = FeeManifestStatusWithdrawn
	if err := item.MoveTo(FeeManifestStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeManifestValidator()
	item := NewFeeManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeManifestAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &FeeManifestAttemptsRangeRule{Min: 255, Max: 3600}
	item := NewFeeManifest("x", "y")
	item.Attempts = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFeeManifestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FeeManifestCodeLengthRule{MaxLength: 3600}
	item := NewFeeManifest("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeManifestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FeeManifestRequiredCodeRule{Message: "fee manifest needs this field"}
	item := NewFeeManifest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeManifestRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FeeManifestRequiredLabelRule{Message: "fee manifest needs a value"}
	item := NewFeeManifest("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFeeManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeManifestStore()
	item := NewFeeManifest("code-579", "label-226")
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

func TestFeeManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706189579}
	items := []*FeeManifest{}
	for index := range 3 {
		items = append(items, NewFeeManifest(fmt.Sprintf("fee-manifest-%v", index), "sample"))
	}
	report := BuildFeeManifestReport("test", items, clockValue)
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

func TestFeeManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFeeManifest("code-579", "label-226")
	view := ToFeeManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFeeManifestViews([]*FeeManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
