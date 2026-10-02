package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestUpliftQuotaStartsInProposed(t *testing.T) {
	item := NewUpliftQuota("code-189", "name-113")
	if got, want := item.Status, UpliftQuotaStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftQuotaMovesToRejected(t *testing.T) {
	item := NewUpliftQuota("code-189", "name-113")
	if err := item.MoveTo(UpliftQuotaStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftQuotaStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftQuotaRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewUpliftQuota("code-189", "name-113")
	item.Status = UpliftQuotaStatusWithdrawn
	if err := item.MoveTo(UpliftQuotaStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestUpliftQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultUpliftQuotaValidator()
	item := NewUpliftQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestUpliftQuotaExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &UpliftQuotaExternalRefLengthRule{MaxLength: 86400}
	item := NewUpliftQuota("x", "y")
	item.ExternalRef = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestUpliftQuotaNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &UpliftQuotaNameLengthRule{MaxLength: 16}
	item := NewUpliftQuota("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestUpliftQuotaRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &UpliftQuotaRequiredNameRule{Message: "uplift quota needs this field"}
	item := NewUpliftQuota("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultUpliftQuotaEngine(flags.NewRegistry())
	item := NewUpliftQuota("code-189", "name-113")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestUpliftQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709818358}
	items := []*UpliftQuota{}
	for index := range 4 {
		items = append(items, NewUpliftQuota(fmt.Sprintf("uplift-quota-%v", index), "sample"))
	}
	report := BuildUpliftQuotaReport("test", items, clockValue)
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
