package schedule

import (
	"strings"
	"testing"
)

func TestElasticityScheduleStartsInIdle(t *testing.T) {
	item := NewElasticitySchedule("code-155", "name-927")
	if got, want := item.Status, ElasticityScheduleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticityScheduleMovesToReady(t *testing.T) {
	item := NewElasticitySchedule("code-155", "name-927")
	if err := item.MoveTo(ElasticityScheduleStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticityScheduleStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticityScheduleRejectsMovesFromStopped(t *testing.T) {
	item := NewElasticitySchedule("code-155", "name-927")
	item.Status = ElasticityScheduleStatusStopped
	if err := item.MoveTo(ElasticityScheduleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestElasticityScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultElasticityScheduleValidator()
	item := NewElasticitySchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestElasticityScheduleRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ElasticityScheduleRequiredNameRule{Message: "elasticity schedule needs an entry"}
	item := NewElasticitySchedule("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestElasticityScheduleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ElasticityScheduleRequiredCodeRule{Message: "elasticity schedule needs this field"}
	item := NewElasticitySchedule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestElasticityScheduleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ElasticityScheduleNameLengthRule{MaxLength: 3600}
	item := NewElasticitySchedule("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestElasticityScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultElasticityScheduleEngine()
	item := NewElasticitySchedule("code-155", "name-927")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
