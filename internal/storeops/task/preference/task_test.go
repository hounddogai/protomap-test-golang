package preference

import (
	"testing"
)

func TestTaskPolicyStartsInRequested(t *testing.T) {
	item := NewTaskPolicy("code-586", "title-303")
	if got, want := item.Status, TaskPolicyStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskPolicyMovesToRevoked(t *testing.T) {
	item := NewTaskPolicy("code-586", "title-303")
	if err := item.MoveTo(TaskPolicyStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskPolicyStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskPolicyRejectsMovesFromExpired(t *testing.T) {
	item := NewTaskPolicy("code-586", "title-303")
	item.Status = TaskPolicyStatusExpired
	if err := item.MoveTo(TaskPolicyStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}
