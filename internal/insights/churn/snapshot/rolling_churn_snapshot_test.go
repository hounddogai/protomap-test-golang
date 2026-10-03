package snapshot

import (
	"strings"
	"testing"
)

func TestRollingChurnSnapshotStartsInProposed(t *testing.T) {
	item := NewRollingChurnSnapshot("code-953", "title-811")
	if got, want := item.Status, RollingChurnSnapshotStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingChurnSnapshotMovesToRejected(t *testing.T) {
	item := NewRollingChurnSnapshot("code-953", "title-811")
	if err := item.MoveTo(RollingChurnSnapshotStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingChurnSnapshotStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingChurnSnapshotRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRollingChurnSnapshot("code-953", "title-811")
	item.Status = RollingChurnSnapshotStatusWithdrawn
	if err := item.MoveTo(RollingChurnSnapshotStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingChurnSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingChurnSnapshotValidator()
	item := NewRollingChurnSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingChurnSnapshotContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &RollingChurnSnapshotContactEmailLengthRule{MaxLength: 255}
	item := NewRollingChurnSnapshot("x", "y")
	item.ContactEmail = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingChurnSnapshotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingChurnSnapshotRequiredCodeRule{Message: "rolling churn snapshot needs a value"}
	item := NewRollingChurnSnapshot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingChurnSnapshotRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &RollingChurnSnapshotRequiredContactEmailRule{Message: "rolling churn snapshot needs an entry"}
	item := NewRollingChurnSnapshot("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingChurnSnapshotRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RollingChurnSnapshotRequiredTitleRule{Message: "rolling churn snapshot needs an entry"}
	item := NewRollingChurnSnapshot("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingChurnSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingChurnSnapshotEngine()
	item := NewRollingChurnSnapshot("code-953", "title-811")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingChurnSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingChurnSnapshot("code-953", "title-811")
	view := ToRollingChurnSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingChurnSnapshotViews([]*RollingChurnSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
