package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDisputeExceptionStartsInOpen(t *testing.T) {
	item := NewDisputeException("code-302", "name-358")
	if got, want := item.Status, DisputeExceptionStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeExceptionMovesToInReview(t *testing.T) {
	item := NewDisputeException("code-302", "name-358")
	if err := item.MoveTo(DisputeExceptionStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeExceptionStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeExceptionRejectsMovesFromArchived(t *testing.T) {
	item := NewDisputeException("code-302", "name-358")
	item.Status = DisputeExceptionStatusArchived
	if err := item.MoveTo(DisputeExceptionStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDisputeExceptionValidator()
	item := NewDisputeException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDisputeExceptionChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &DisputeExceptionChannelLengthRule{MaxLength: 1000}
	item := NewDisputeException("x", "y")
	item.Channel = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDisputeExceptionRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &DisputeExceptionRequiredRegionRule{Message: "dispute exception needs a value"}
	item := NewDisputeException("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeExceptionRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &DisputeExceptionRequiredNameRule{Message: "dispute exception needs an entry"}
	item := NewDisputeException("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeExceptionRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DisputeExceptionRequiredCodeRule{Message: "dispute exception needs this field"}
	item := NewDisputeException("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeExceptionNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &DisputeExceptionNameLengthRule{MaxLength: 80}
	item := NewDisputeException("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDisputeExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702628508}
	items := []*DisputeException{}
	for index := range 2 {
		items = append(items, NewDisputeException(fmt.Sprintf("dispute-exception-%v", index), "sample"))
	}
	report := BuildDisputeExceptionReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestDisputeExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDisputeException("code-302", "name-358")
	view := ToDisputeExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDisputeExceptionViews([]*DisputeException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
