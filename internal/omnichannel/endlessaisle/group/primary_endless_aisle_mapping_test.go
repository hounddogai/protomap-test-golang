package group

import (
	"strings"
	"testing"
)

func TestPrimaryEndlessAisleMappingStartsInNew(t *testing.T) {
	item := NewPrimaryEndlessAisleMapping("code-82", "name-561")
	if got, want := item.Status, PrimaryEndlessAisleMappingStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryEndlessAisleMappingMovesToQueued(t *testing.T) {
	item := NewPrimaryEndlessAisleMapping("code-82", "name-561")
	if err := item.MoveTo(PrimaryEndlessAisleMappingStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryEndlessAisleMappingStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryEndlessAisleMappingRejectsMovesFromFailed(t *testing.T) {
	item := NewPrimaryEndlessAisleMapping("code-82", "name-561")
	item.Status = PrimaryEndlessAisleMappingStatusFailed
	if err := item.MoveTo(PrimaryEndlessAisleMappingStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryEndlessAisleMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryEndlessAisleMapping("code-82", "name-561")
	view := ToPrimaryEndlessAisleMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryEndlessAisleMappingViews([]*PrimaryEndlessAisleMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
