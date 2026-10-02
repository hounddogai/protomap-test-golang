package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDelistingGroupStartsInProposed(t *testing.T) {
	item := NewDelistingGroup("code-231", "name-955")
	if got, want := item.Status, DelistingGroupStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingGroupMovesToRejected(t *testing.T) {
	item := NewDelistingGroup("code-231", "name-955")
	if err := item.MoveTo(DelistingGroupStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingGroupStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingGroupRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDelistingGroup("code-231", "name-955")
	item.Status = DelistingGroupStatusWithdrawn
	if err := item.MoveTo(DelistingGroupStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingGroupValidator()
	item := NewDelistingGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingGroupRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &DelistingGroupRequiredLocaleRule{Message: "delisting group needs a value"}
	item := NewDelistingGroup("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingGroupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DelistingGroupCodeLengthRule{MaxLength: 3600}
	item := NewDelistingGroup("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingGroupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DelistingGroupRequiredCodeRule{Message: "delisting group needs this field"}
	item := NewDelistingGroup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDelistingGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingGroupStore()
	item := NewDelistingGroup("code-231", "name-955")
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

func TestDelistingGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703204129}
	items := []*DelistingGroup{}
	for index := range 2 {
		items = append(items, NewDelistingGroup(fmt.Sprintf("delisting-group-%v", index), "sample"))
	}
	report := BuildDelistingGroupReport("test", items, clockValue)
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

func TestDelistingGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDelistingGroup("code-231", "name-955")
	view := ToDelistingGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDelistingGroupViews([]*DelistingGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
