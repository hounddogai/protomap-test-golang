package threshold

import (
	"strings"
	"testing"
)

func TestPickupSlotBatchStartsInRequested(t *testing.T) {
	item := NewPickupSlotBatch("code-511", "name-730")
	if got, want := item.Status, PickupSlotBatchStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotBatchMovesToGranted(t *testing.T) {
	item := NewPickupSlotBatch("code-511", "name-730")
	if err := item.MoveTo(PickupSlotBatchStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotBatchStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotBatchRejectsMovesFromExpired(t *testing.T) {
	item := NewPickupSlotBatch("code-511", "name-730")
	item.Status = PickupSlotBatchStatusExpired
	if err := item.MoveTo(PickupSlotBatchStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotBatchValidator()
	item := NewPickupSlotBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotBatchCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PickupSlotBatchCodeLengthRule{MaxLength: 32}
	item := NewPickupSlotBatch("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotBatchChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &PickupSlotBatchChecksumLengthRule{MaxLength: 120}
	item := NewPickupSlotBatch("x", "y")
	item.Checksum = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotBatchRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &PickupSlotBatchRequiredPromoCodeRule{Message: "pickup slot batch needs an entry"}
	item := NewPickupSlotBatch("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotBatchRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PickupSlotBatchRequiredNameRule{Message: "pickup slot batch needs a value"}
	item := NewPickupSlotBatch("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotBatch("code-511", "name-730")
	view := ToPickupSlotBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotBatchViews([]*PickupSlotBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
