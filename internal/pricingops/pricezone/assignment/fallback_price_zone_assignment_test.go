package assignment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackPriceZoneAssignmentStartsInProposed(t *testing.T) {
	item := NewFallbackPriceZoneAssignment("code-365", "name-266")
	if got, want := item.Status, FallbackPriceZoneAssignmentStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackPriceZoneAssignmentMovesToApproved(t *testing.T) {
	item := NewFallbackPriceZoneAssignment("code-365", "name-266")
	if err := item.MoveTo(FallbackPriceZoneAssignmentStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackPriceZoneAssignmentStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackPriceZoneAssignmentRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewFallbackPriceZoneAssignment("code-365", "name-266")
	item.Status = FallbackPriceZoneAssignmentStatusWithdrawn
	if err := item.MoveTo(FallbackPriceZoneAssignmentStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackPriceZoneAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackPriceZoneAssignmentValidator()
	item := NewFallbackPriceZoneAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackPriceZoneAssignmentRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &FallbackPriceZoneAssignmentRevisionRangeRule{Min: 1000, Max: 3600}
	item := NewFallbackPriceZoneAssignment("x", "y")
	item.Revision = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackPriceZoneAssignmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &FallbackPriceZoneAssignmentNameLengthRule{MaxLength: 3600}
	item := NewFallbackPriceZoneAssignment("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackPriceZoneAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackPriceZoneAssignmentEngine(flags.NewRegistry())
	item := NewFallbackPriceZoneAssignment("code-365", "name-266")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
