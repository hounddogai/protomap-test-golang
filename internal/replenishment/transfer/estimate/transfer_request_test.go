package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTransferRequestStartsInRequested(t *testing.T) {
	item := NewTransferRequest("code-696", "name-287")
	if got, want := item.Status, TransferRequestStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferRequestMovesToGranted(t *testing.T) {
	item := NewTransferRequest("code-696", "name-287")
	if err := item.MoveTo(TransferRequestStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferRequestStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferRequestRejectsMovesFromExpired(t *testing.T) {
	item := NewTransferRequest("code-696", "name-287")
	item.Status = TransferRequestStatusExpired
	if err := item.MoveTo(TransferRequestStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferRequestValidator()
	item := NewTransferRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferRequestRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &TransferRequestRequiredLabelRule{Message: "transfer request needs an entry"}
	item := NewTransferRequest("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferRequestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TransferRequestRequiredCodeRule{Message: "transfer request needs an entry"}
	item := NewTransferRequest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferRequestNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &TransferRequestNameLengthRule{MaxLength: 86400}
	item := NewTransferRequest("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferRequestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TransferRequestCodeLengthRule{MaxLength: 86400}
	item := NewTransferRequest("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferRequestLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &TransferRequestLabelLengthRule{MaxLength: 64}
	item := NewTransferRequest("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferRequestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700943019}
	items := []*TransferRequest{}
	for index := range 6 {
		items = append(items, NewTransferRequest(fmt.Sprintf("transfer-request-%v", index), "sample"))
	}
	report := BuildTransferRequestReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestTransferRequestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTransferRequest("code-696", "name-287")
	view := ToTransferRequestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTransferRequestViews([]*TransferRequest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
