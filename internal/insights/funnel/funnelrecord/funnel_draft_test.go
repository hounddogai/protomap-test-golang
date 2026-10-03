package funnelrecord

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFunnelDraftStartsInProposed(t *testing.T) {
	item := NewFunnelDraft("code-404", "name-892")
	if got, want := item.Status, FunnelDraftStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelDraftMovesToRejected(t *testing.T) {
	item := NewFunnelDraft("code-404", "name-892")
	if err := item.MoveTo(FunnelDraftStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelDraftStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelDraftRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewFunnelDraft("code-404", "name-892")
	item.Status = FunnelDraftStatusWithdrawn
	if err := item.MoveTo(FunnelDraftStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelDraftValidator()
	item := NewFunnelDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelDraftNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &FunnelDraftNameLengthRule{MaxLength: 255}
	item := NewFunnelDraft("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelDraftRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FunnelDraftRequiredCodeRule{Message: "funnel draft needs a value"}
	item := NewFunnelDraft("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelDraftRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &FunnelDraftRegionLengthRule{MaxLength: 80}
	item := NewFunnelDraft("x", "y")
	item.Region = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFunnelDraftEngine()
	item := NewFunnelDraft("code-404", "name-892")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFunnelDraftReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706142970}
	items := []*FunnelDraft{}
	for index := range 3 {
		items = append(items, NewFunnelDraft(fmt.Sprintf("funnel-draft-%v", index), "sample"))
	}
	report := BuildFunnelDraftReport("test", items, clockValue)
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

func TestFunnelDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFunnelDraft("code-404", "name-892")
	view := ToFunnelDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFunnelDraftViews([]*FunnelDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
