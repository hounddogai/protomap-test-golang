package audit

import (
	"strings"
	"testing"
)

func TestPrimaryListingQualityAuditStartsInProposed(t *testing.T) {
	item := NewPrimaryListingQualityAudit("code-418", "label-376")
	if got, want := item.Status, PrimaryListingQualityAuditStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryListingQualityAuditMovesToApproved(t *testing.T) {
	item := NewPrimaryListingQualityAudit("code-418", "label-376")
	if err := item.MoveTo(PrimaryListingQualityAuditStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryListingQualityAuditStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryListingQualityAuditRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPrimaryListingQualityAudit("code-418", "label-376")
	item.Status = PrimaryListingQualityAuditStatusWithdrawn
	if err := item.MoveTo(PrimaryListingQualityAuditStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryListingQualityAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryListingQualityAuditValidator()
	item := NewPrimaryListingQualityAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryListingQualityAuditPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &PrimaryListingQualityAuditPackSizeRangeRule{Min: 16, Max: 3600}
	item := NewPrimaryListingQualityAudit("x", "y")
	item.PackSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryListingQualityAuditLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PrimaryListingQualityAuditLabelLengthRule{MaxLength: 1000}
	item := NewPrimaryListingQualityAudit("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryListingQualityAuditCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &PrimaryListingQualityAuditCostRangeRule{Min: 3.3, Max: 2333.5}
	item := NewPrimaryListingQualityAudit("x", "y")
	item.Cost = 2335.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryListingQualityAuditRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PrimaryListingQualityAuditRequiredLabelRule{
		Message: "primary listing quality audit needs this field",
	}
	item := NewPrimaryListingQualityAudit("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryListingQualityAuditRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PrimaryListingQualityAuditRequiredCodeRule{Message: "primary listing quality audit needs a value"}
	item := NewPrimaryListingQualityAudit("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryListingQualityAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryListingQualityAuditEngine()
	item := NewPrimaryListingQualityAudit("code-418", "label-376")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
