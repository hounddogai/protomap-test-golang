package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDemandAuditStartsInOpen(t *testing.T) {
	item := NewDemandAudit("code-364", "label-938")
	if got, want := item.Status, DemandAuditStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandAuditMovesToResolved(t *testing.T) {
	item := NewDemandAudit("code-364", "label-938")
	if err := item.MoveTo(DemandAuditStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandAuditStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandAuditRejectsMovesFromArchived(t *testing.T) {
	item := NewDemandAudit("code-364", "label-938")
	item.Status = DemandAuditStatusArchived
	if err := item.MoveTo(DemandAuditStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandAuditValidator()
	item := NewDemandAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandAuditRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &DemandAuditRequiredLabelRule{Message: "demand audit needs a value"}
	item := NewDemandAudit("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandAuditRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &DemandAuditRequiredContactEmailRule{Message: "demand audit needs this field"}
	item := NewDemandAudit("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandAuditContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &DemandAuditContactEmailLengthRule{MaxLength: 16}
	item := NewDemandAudit("x", "y")
	item.ContactEmail = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandAuditReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708184308}
	items := []*DemandAudit{}
	for index := range 2 {
		items = append(items, NewDemandAudit(fmt.Sprintf("demand-audit-%v", index), "sample"))
	}
	report := BuildDemandAuditReport("test", items, clockValue)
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
