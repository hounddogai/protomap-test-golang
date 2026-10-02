package checkpoint

import (
	"testing"
)

func TestDefaultUpliftPolicyStartsInRequested(t *testing.T) {
	item := NewDefaultUpliftPolicy("code-675", "label-324")
	if got, want := item.Status, DefaultUpliftPolicyStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultUpliftPolicyMovesToRevoked(t *testing.T) {
	item := NewDefaultUpliftPolicy("code-675", "label-324")
	if err := item.MoveTo(DefaultUpliftPolicyStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultUpliftPolicyStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultUpliftPolicyRejectsMovesFromExpired(t *testing.T) {
	item := NewDefaultUpliftPolicy("code-675", "label-324")
	item.Status = DefaultUpliftPolicyStatusExpired
	if err := item.MoveTo(DefaultUpliftPolicyStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}
