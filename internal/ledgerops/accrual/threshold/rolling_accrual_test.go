package threshold

import (
	"testing"
)

func TestRollingAccrualPolicyStartsInCreated(t *testing.T) {
	item := NewRollingAccrualPolicy("code-207", "title-441")
	if got, want := item.Status, RollingAccrualPolicyStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingAccrualPolicyMovesToValidated(t *testing.T) {
	item := NewRollingAccrualPolicy("code-207", "title-441")
	if err := item.MoveTo(RollingAccrualPolicyStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingAccrualPolicyStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingAccrualPolicyRejectsMovesFromRetired(t *testing.T) {
	item := NewRollingAccrualPolicy("code-207", "title-441")
	item.Status = RollingAccrualPolicyStatusRetired
	if err := item.MoveTo(RollingAccrualPolicyStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}
