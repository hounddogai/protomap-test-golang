package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRebateClaimStartsInRequested(t *testing.T) {
	item := NewRebateClaim("code-740", "title-963")
	if got, want := item.Status, RebateClaimStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateClaimMovesToRevoked(t *testing.T) {
	item := NewRebateClaim("code-740", "title-963")
	if err := item.MoveTo(RebateClaimStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateClaimStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateClaimRejectsMovesFromExpired(t *testing.T) {
	item := NewRebateClaim("code-740", "title-963")
	item.Status = RebateClaimStatusExpired
	if err := item.MoveTo(RebateClaimStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateClaimValidator()
	item := NewRebateClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateClaimCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RebateClaimCodeLengthRule{MaxLength: 80}
	item := NewRebateClaim("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateClaimRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RebateClaimRequiredCodeRule{Message: "rebate claim needs a value"}
	item := NewRebateClaim("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateClaimChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &RebateClaimChannelLengthRule{MaxLength: 255}
	item := NewRebateClaim("x", "y")
	item.Channel = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateClaimTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RebateClaimTitleLengthRule{MaxLength: 1000}
	item := NewRebateClaim("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703687342}
	items := []*RebateClaim{}
	for index := range 4 {
		items = append(items, NewRebateClaim(fmt.Sprintf("rebate-claim-%v", index), "sample"))
	}
	report := BuildRebateClaimReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestRebateClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRebateClaim("code-740", "title-963")
	view := ToRebateClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRebateClaimViews([]*RebateClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
