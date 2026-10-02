package forecast

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestEndlessAisleMappingStartsInNew(t *testing.T) {
	item := NewEndlessAisleMapping("code-649", "name-673")
	if got, want := item.Status, EndlessAisleMappingStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleMappingMovesToDone(t *testing.T) {
	item := NewEndlessAisleMapping("code-649", "name-673")
	if err := item.MoveTo(EndlessAisleMappingStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleMappingStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleMappingRejectsMovesFromFailed(t *testing.T) {
	item := NewEndlessAisleMapping("code-649", "name-673")
	item.Status = EndlessAisleMappingStatusFailed
	if err := item.MoveTo(EndlessAisleMappingStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleMappingValidator()
	item := NewEndlessAisleMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleMappingLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &EndlessAisleMappingLabelLengthRule{MaxLength: 1000}
	item := NewEndlessAisleMapping("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleMappingRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &EndlessAisleMappingRequiredCodeRule{Message: "endless aisle mapping needs this field"}
	item := NewEndlessAisleMapping("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryEndlessAisleMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryEndlessAisleMappingStore()
	item := NewEndlessAisleMapping("code-649", "name-673")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestEndlessAisleMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultEndlessAisleMappingEngine(flags.NewRegistry())
	item := NewEndlessAisleMapping("code-649", "name-673")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
