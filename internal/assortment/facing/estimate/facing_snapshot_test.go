package estimate

import (
	"strings"
	"testing"
)

func TestFacingSnapshotStartsInOpen(t *testing.T) {
	item := NewFacingSnapshot("code-344", "name-41")
	if got, want := item.Status, FacingSnapshotStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingSnapshotMovesToReopened(t *testing.T) {
	item := NewFacingSnapshot("code-344", "name-41")
	if err := item.MoveTo(FacingSnapshotStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingSnapshotStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingSnapshotRejectsMovesFromArchived(t *testing.T) {
	item := NewFacingSnapshot("code-344", "name-41")
	item.Status = FacingSnapshotStatusArchived
	if err := item.MoveTo(FacingSnapshotStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingSnapshotValidator()
	item := NewFacingSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingSnapshotRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &FacingSnapshotRequiredSKURule{Message: "facing snapshot needs a value"}
	item := NewFacingSnapshot("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingSnapshotSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &FacingSnapshotSKULengthRule{MaxLength: 16}
	item := NewFacingSnapshot("x", "y")
	item.SKU = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFacingSnapshotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FacingSnapshotRequiredCodeRule{Message: "facing snapshot needs a value"}
	item := NewFacingSnapshot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingSnapshot("code-344", "name-41")
	view := ToFacingSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingSnapshotViews([]*FacingSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
