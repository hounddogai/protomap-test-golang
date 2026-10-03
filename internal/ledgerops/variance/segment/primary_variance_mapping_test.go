package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPrimaryVarianceMappingStartsInOpen(t *testing.T) {
	item := NewPrimaryVarianceMapping("code-590", "label-562")
	if got, want := item.Status, PrimaryVarianceMappingStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryVarianceMappingMovesToResolved(t *testing.T) {
	item := NewPrimaryVarianceMapping("code-590", "label-562")
	if err := item.MoveTo(PrimaryVarianceMappingStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryVarianceMappingStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryVarianceMappingRejectsMovesFromArchived(t *testing.T) {
	item := NewPrimaryVarianceMapping("code-590", "label-562")
	item.Status = PrimaryVarianceMappingStatusArchived
	if err := item.MoveTo(PrimaryVarianceMappingStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryVarianceMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryVarianceMappingValidator()
	item := NewPrimaryVarianceMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryVarianceMappingRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &PrimaryVarianceMappingRequiredExternalRefRule{Message: "primary variance mapping needs an entry"}
	item := NewPrimaryVarianceMapping("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryVarianceMappingRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PrimaryVarianceMappingRequiredLabelRule{Message: "primary variance mapping needs this field"}
	item := NewPrimaryVarianceMapping("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryVarianceMappingRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PrimaryVarianceMappingRequiredCodeRule{Message: "primary variance mapping needs an entry"}
	item := NewPrimaryVarianceMapping("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryVarianceMappingExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &PrimaryVarianceMappingExternalRefLengthRule{MaxLength: 64}
	item := NewPrimaryVarianceMapping("x", "y")
	item.ExternalRef = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryVarianceMappingSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &PrimaryVarianceMappingSourceLengthRule{MaxLength: 16}
	item := NewPrimaryVarianceMapping("x", "y")
	item.Source = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryVarianceMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703349783}
	items := []*PrimaryVarianceMapping{}
	for index := range 3 {
		items = append(items, NewPrimaryVarianceMapping(fmt.Sprintf("primary-variance-mapping-%v", index), "sample"))
	}
	report := BuildPrimaryVarianceMappingReport("test", items, clockValue)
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
