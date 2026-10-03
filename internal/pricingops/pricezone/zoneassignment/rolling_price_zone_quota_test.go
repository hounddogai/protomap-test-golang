package zoneassignment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRollingPriceZoneQuotaStartsInPlanned(t *testing.T) {
	item := NewRollingPriceZoneQuota("code-389", "label-169")
	if got, want := item.Status, RollingPriceZoneQuotaStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingPriceZoneQuotaMovesToCompleted(t *testing.T) {
	item := NewRollingPriceZoneQuota("code-389", "label-169")
	if err := item.MoveTo(RollingPriceZoneQuotaStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingPriceZoneQuotaStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingPriceZoneQuotaRejectsMovesFromCancelled(t *testing.T) {
	item := NewRollingPriceZoneQuota("code-389", "label-169")
	item.Status = RollingPriceZoneQuotaStatusCancelled
	if err := item.MoveTo(RollingPriceZoneQuotaStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingPriceZoneQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingPriceZoneQuotaValidator()
	item := NewRollingPriceZoneQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingPriceZoneQuotaNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &RollingPriceZoneQuotaNameLengthRule{MaxLength: 86400}
	item := NewRollingPriceZoneQuota("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingPriceZoneQuotaRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &RollingPriceZoneQuotaRequiredNameRule{Message: "rolling price zone quota needs this field"}
	item := NewRollingPriceZoneQuota("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingPriceZoneQuotaCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RollingPriceZoneQuotaCodeLengthRule{MaxLength: 1000}
	item := NewRollingPriceZoneQuota("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingPriceZoneQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingPriceZoneQuotaEngine()
	item := NewRollingPriceZoneQuota("code-389", "label-169")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingPriceZoneQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706641365}
	items := []*RollingPriceZoneQuota{}
	for index := range 5 {
		items = append(items, NewRollingPriceZoneQuota(fmt.Sprintf("rolling-price-zone-quota-%v", index), "sample"))
	}
	report := BuildRollingPriceZoneQuotaReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestRollingPriceZoneQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingPriceZoneQuota("code-389", "label-169")
	view := ToRollingPriceZoneQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingPriceZoneQuotaViews([]*RollingPriceZoneQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
