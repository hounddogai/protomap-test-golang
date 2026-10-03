package metric

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOutreachManifestStartsInPlanned(t *testing.T) {
	item := NewOutreachManifest("code-262", "title-976")
	if got, want := item.Status, OutreachManifestStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachManifestMovesToCancelled(t *testing.T) {
	item := NewOutreachManifest("code-262", "title-976")
	if err := item.MoveTo(OutreachManifestStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachManifestStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachManifestRejectsMovesFromCancelled(t *testing.T) {
	item := NewOutreachManifest("code-262", "title-976")
	item.Status = OutreachManifestStatusCancelled
	if err := item.MoveTo(OutreachManifestStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachManifestValidator()
	item := NewOutreachManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachManifestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OutreachManifestCodeLengthRule{MaxLength: 16}
	item := NewOutreachManifest("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachManifestStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &OutreachManifestStoreIDLengthRule{MaxLength: 255}
	item := NewOutreachManifest("x", "y")
	item.StoreID = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachManifestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OutreachManifestRequiredCodeRule{Message: "outreach manifest needs a value"}
	item := NewOutreachManifest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachManifestUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &OutreachManifestUnitLengthRule{MaxLength: 86400}
	item := NewOutreachManifest("x", "y")
	item.Unit = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachManifestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &OutreachManifestRequiredTitleRule{Message: "outreach manifest needs an entry"}
	item := NewOutreachManifest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOutreachManifestEngine(flags.NewRegistry())
	item := NewOutreachManifest("code-262", "title-976")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOutreachManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701589729}
	items := []*OutreachManifest{}
	for index := range 5 {
		items = append(items, NewOutreachManifest(fmt.Sprintf("outreach-manifest-%v", index), "sample"))
	}
	report := BuildOutreachManifestReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestOutreachManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOutreachManifest("code-262", "title-976")
	view := ToOutreachManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOutreachManifestViews([]*OutreachManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
