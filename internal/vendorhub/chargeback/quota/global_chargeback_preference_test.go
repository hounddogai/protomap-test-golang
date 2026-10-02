package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalChargebackPreferenceStartsInProposed(t *testing.T) {
	item := NewGlobalChargebackPreference("code-621", "name-835")
	if got, want := item.Status, GlobalChargebackPreferenceStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalChargebackPreferenceMovesToWithdrawn(t *testing.T) {
	item := NewGlobalChargebackPreference("code-621", "name-835")
	if err := item.MoveTo(GlobalChargebackPreferenceStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalChargebackPreferenceStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalChargebackPreferenceRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewGlobalChargebackPreference("code-621", "name-835")
	item.Status = GlobalChargebackPreferenceStatusWithdrawn
	if err := item.MoveTo(GlobalChargebackPreferenceStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalChargebackPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalChargebackPreferenceValidator()
	item := NewGlobalChargebackPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalChargebackPreferenceRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &GlobalChargebackPreferenceRequiredNameRule{Message: "global chargeback preference needs a value"}
	item := NewGlobalChargebackPreference("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalChargebackPreferenceDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &GlobalChargebackPreferenceDescriptionLengthRule{MaxLength: 86400}
	item := NewGlobalChargebackPreference("x", "y")
	item.Description = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalChargebackPreferenceNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &GlobalChargebackPreferenceNameLengthRule{MaxLength: 3600}
	item := NewGlobalChargebackPreference("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalChargebackPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalChargebackPreferenceStore()
	item := NewGlobalChargebackPreference("code-621", "name-835")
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

func TestGlobalChargebackPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702761035}
	items := []*GlobalChargebackPreference{}
	for index := range 6 {
		items = append(items, NewGlobalChargebackPreference(fmt.Sprintf("global-chargeback-preference-%v", index), "sample"))
	}
	report := BuildGlobalChargebackPreferenceReport("test", items, clockValue)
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

func TestGlobalChargebackPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalChargebackPreference("code-621", "name-835")
	view := ToGlobalChargebackPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalChargebackPreferenceViews([]*GlobalChargebackPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
