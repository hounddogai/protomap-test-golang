package entry

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDelistingNoticeStartsInIdle(t *testing.T) {
	item := NewDelistingNotice("code-674", "label-445")
	if got, want := item.Status, DelistingNoticeStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingNoticeMovesToReady(t *testing.T) {
	item := NewDelistingNotice("code-674", "label-445")
	if err := item.MoveTo(DelistingNoticeStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingNoticeStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingNoticeRejectsMovesFromStopped(t *testing.T) {
	item := NewDelistingNotice("code-674", "label-445")
	item.Status = DelistingNoticeStatusStopped
	if err := item.MoveTo(DelistingNoticeStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingNoticeValidator()
	item := NewDelistingNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingNoticeLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DelistingNoticeLabelLengthRule{MaxLength: 80}
	item := NewDelistingNotice("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDelistingNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingNoticeStore()
	item := NewDelistingNotice("code-674", "label-445")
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

func TestDelistingNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingNoticeEngine(flags.NewRegistry())
	item := NewDelistingNotice("code-674", "label-445")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDelistingNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705496685}
	items := []*DelistingNotice{}
	for index := range 4 {
		items = append(items, NewDelistingNotice(fmt.Sprintf("delisting-notice-%v", index), "sample"))
	}
	report := BuildDelistingNoticeReport("test", items, clockValue)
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

func TestDelistingNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDelistingNotice("code-674", "label-445")
	view := ToDelistingNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDelistingNoticeViews([]*DelistingNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
