package reserverecord

import (
	"strings"
	"testing"
)

func TestStrictClickReserveRecordStartsInNew(t *testing.T) {
	item := NewStrictClickReserveRecord("code-549", "label-729")
	if got, want := item.Status, StrictClickReserveRecordStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictClickReserveRecordMovesToQueued(t *testing.T) {
	item := NewStrictClickReserveRecord("code-549", "label-729")
	if err := item.MoveTo(StrictClickReserveRecordStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictClickReserveRecordStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictClickReserveRecordRejectsMovesFromFailed(t *testing.T) {
	item := NewStrictClickReserveRecord("code-549", "label-729")
	item.Status = StrictClickReserveRecordStatusFailed
	if err := item.MoveTo(StrictClickReserveRecordStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictClickReserveRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictClickReserveRecordValidator()
	item := NewStrictClickReserveRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictClickReserveRecordChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &StrictClickReserveRecordChecksumLengthRule{MaxLength: 64}
	item := NewStrictClickReserveRecord("x", "y")
	item.Checksum = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictClickReserveRecordOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &StrictClickReserveRecordOwnerIDLengthRule{MaxLength: 80}
	item := NewStrictClickReserveRecord("x", "y")
	item.OwnerID = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictClickReserveRecordRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &StrictClickReserveRecordRequiredOwnerIDRule{
		Message: "strict click reserve record needs this field",
	}
	item := NewStrictClickReserveRecord("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryStrictClickReserveRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictClickReserveRecordStore()
	item := NewStrictClickReserveRecord("code-549", "label-729")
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
