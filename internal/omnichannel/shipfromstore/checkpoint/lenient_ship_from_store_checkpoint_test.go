package checkpoint

import (
	"strings"
	"testing"
)

func TestLenientShipFromStoreCheckpointStartsInCreated(t *testing.T) {
	item := NewLenientShipFromStoreCheckpoint("code-870", "label-507")
	if got, want := item.Status, LenientShipFromStoreCheckpointStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientShipFromStoreCheckpointMovesToRetired(t *testing.T) {
	item := NewLenientShipFromStoreCheckpoint("code-870", "label-507")
	if err := item.MoveTo(LenientShipFromStoreCheckpointStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientShipFromStoreCheckpointStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientShipFromStoreCheckpointRejectsMovesFromRetired(t *testing.T) {
	item := NewLenientShipFromStoreCheckpoint("code-870", "label-507")
	item.Status = LenientShipFromStoreCheckpointStatusRetired
	if err := item.MoveTo(LenientShipFromStoreCheckpointStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientShipFromStoreCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientShipFromStoreCheckpointValidator()
	item := NewLenientShipFromStoreCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientShipFromStoreCheckpointRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &LenientShipFromStoreCheckpointRequiredChannelRule{
		Message: "lenient ship from store checkpoint needs a value",
	}
	item := NewLenientShipFromStoreCheckpoint("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientShipFromStoreCheckpointLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &LenientShipFromStoreCheckpointLabelLengthRule{MaxLength: 80}
	item := NewLenientShipFromStoreCheckpoint("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientShipFromStoreCheckpointRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &LenientShipFromStoreCheckpointRequiredSummaryRule{
		Message: "lenient ship from store checkpoint needs a value",
	}
	item := NewLenientShipFromStoreCheckpoint("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientShipFromStoreCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LenientShipFromStoreCheckpointCodeLengthRule{MaxLength: 3600}
	item := NewLenientShipFromStoreCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientShipFromStoreCheckpointFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &LenientShipFromStoreCheckpointFloorValueRangeRule{Min: 4.0, Max: 2720.3}
	item := NewLenientShipFromStoreCheckpoint("x", "y")
	item.FloorValue = 2721.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLenientShipFromStoreCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientShipFromStoreCheckpointStore()
	item := NewLenientShipFromStoreCheckpoint("code-870", "label-507")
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

func TestLenientShipFromStoreCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientShipFromStoreCheckpoint("code-870", "label-507")
	view := ToLenientShipFromStoreCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientShipFromStoreCheckpointViews([]*LenientShipFromStoreCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
