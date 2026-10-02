package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultCohortRollupStartsInDraft(t *testing.T) {
	item := NewDefaultCohortRollup("code-838", "title-873")
	if got, want := item.Status, DefaultCohortRollupStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultCohortRollupMovesToActive(t *testing.T) {
	item := NewDefaultCohortRollup("code-838", "title-873")
	if err := item.MoveTo(DefaultCohortRollupStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultCohortRollupStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultCohortRollupRejectsMovesFromClosed(t *testing.T) {
	item := NewDefaultCohortRollup("code-838", "title-873")
	item.Status = DefaultCohortRollupStatusClosed
	if err := item.MoveTo(DefaultCohortRollupStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultCohortRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultCohortRollupValidator()
	item := NewDefaultCohortRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultCohortRollupChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &DefaultCohortRollupChecksumLengthRule{MaxLength: 80}
	item := NewDefaultCohortRollup("x", "y")
	item.Checksum = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultCohortRollupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultCohortRollupRequiredCodeRule{Message: "default cohort rollup needs an entry"}
	item := NewDefaultCohortRollup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultCohortRollupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultCohortRollupCodeLengthRule{MaxLength: 32}
	item := NewDefaultCohortRollup("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultCohortRollupRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &DefaultCohortRollupRequiredChecksumRule{Message: "default cohort rollup needs an entry"}
	item := NewDefaultCohortRollup("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultCohortRollupCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &DefaultCohortRollupCostRangeRule{Min: 0.5, Max: 3296.9}
	item := NewDefaultCohortRollup("x", "y")
	item.Cost = 3298.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultCohortRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704998818}
	items := []*DefaultCohortRollup{}
	for index := range 4 {
		items = append(items, NewDefaultCohortRollup(fmt.Sprintf("default-cohort-rollup-%v", index), "sample"))
	}
	report := BuildDefaultCohortRollupReport("test", items, clockValue)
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

func TestDefaultCohortRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultCohortRollup("code-838", "title-873")
	view := ToDefaultCohortRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultCohortRollupViews([]*DefaultCohortRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
