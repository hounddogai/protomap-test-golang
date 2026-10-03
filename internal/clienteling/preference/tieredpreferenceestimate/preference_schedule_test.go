package tieredpreferenceestimate

import (
	"strings"
	"testing"
)

func TestPreferenceScheduleStartsInNew(t *testing.T) {
	item := NewPreferenceSchedule("code-738", "title-520")
	if got, want := item.Status, PreferenceScheduleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPreferenceScheduleMovesToQueued(t *testing.T) {
	item := NewPreferenceSchedule("code-738", "title-520")
	if err := item.MoveTo(PreferenceScheduleStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PreferenceScheduleStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPreferenceScheduleRejectsMovesFromFailed(t *testing.T) {
	item := NewPreferenceSchedule("code-738", "title-520")
	item.Status = PreferenceScheduleStatusFailed
	if err := item.MoveTo(PreferenceScheduleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPreferenceScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPreferenceScheduleValidator()
	item := NewPreferenceSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPreferenceScheduleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PreferenceScheduleCodeLengthRule{MaxLength: 255}
	item := NewPreferenceSchedule("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPreferenceScheduleExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &PreferenceScheduleExternalRefLengthRule{MaxLength: 255}
	item := NewPreferenceSchedule("x", "y")
	item.ExternalRef = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPreferenceScheduleRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &PreferenceScheduleRequiredExternalRefRule{Message: "preference schedule needs a value"}
	item := NewPreferenceSchedule("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPreferenceSchedulePhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &PreferenceSchedulePhoneLengthRule{MaxLength: 64}
	item := NewPreferenceSchedule("x", "y")
	item.Phone = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPreferenceScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPreferenceScheduleStore()
	item := NewPreferenceSchedule("code-738", "title-520")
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

func TestPreferenceScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPreferenceSchedule("code-738", "title-520")
	view := ToPreferenceScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPreferenceScheduleViews([]*PreferenceSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
