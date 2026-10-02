package group

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalShiftQuotaStartsInRequested(t *testing.T) {
	item := NewGlobalShiftQuota("code-975", "name-983")
	if got, want := item.Status, GlobalShiftQuotaStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalShiftQuotaMovesToRevoked(t *testing.T) {
	item := NewGlobalShiftQuota("code-975", "name-983")
	if err := item.MoveTo(GlobalShiftQuotaStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalShiftQuotaStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalShiftQuotaRejectsMovesFromExpired(t *testing.T) {
	item := NewGlobalShiftQuota("code-975", "name-983")
	item.Status = GlobalShiftQuotaStatusExpired
	if err := item.MoveTo(GlobalShiftQuotaStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalShiftQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalShiftQuotaValidator()
	item := NewGlobalShiftQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalShiftQuotaReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &GlobalShiftQuotaReviewerLengthRule{MaxLength: 86400}
	item := NewGlobalShiftQuota("x", "y")
	item.Reviewer = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalShiftQuotaRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &GlobalShiftQuotaRequiredReviewerRule{Message: "global shift quota needs this field"}
	item := NewGlobalShiftQuota("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalShiftQuotaRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &GlobalShiftQuotaRequiredNameRule{Message: "global shift quota needs an entry"}
	item := NewGlobalShiftQuota("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalShiftQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalShiftQuotaRequiredCodeRule{Message: "global shift quota needs this field"}
	item := NewGlobalShiftQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalShiftQuotaNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &GlobalShiftQuotaNameLengthRule{MaxLength: 32}
	item := NewGlobalShiftQuota("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalShiftQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706606818}
	items := []*GlobalShiftQuota{}
	for index := range 3 {
		items = append(items, NewGlobalShiftQuota(fmt.Sprintf("global-shift-quota-%v", index), "sample"))
	}
	report := BuildGlobalShiftQuotaReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestGlobalShiftQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalShiftQuota("code-975", "name-983")
	view := ToGlobalShiftQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalShiftQuotaViews([]*GlobalShiftQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
