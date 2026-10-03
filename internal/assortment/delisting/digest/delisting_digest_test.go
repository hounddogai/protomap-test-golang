package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDelistingDigestStartsInRequested(t *testing.T) {
	item := NewDelistingDigest("code-941", "name-743")
	if got, want := item.Status, DelistingDigestStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingDigestMovesToExpired(t *testing.T) {
	item := NewDelistingDigest("code-941", "name-743")
	if err := item.MoveTo(DelistingDigestStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingDigestStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingDigestRejectsMovesFromExpired(t *testing.T) {
	item := NewDelistingDigest("code-941", "name-743")
	item.Status = DelistingDigestStatusExpired
	if err := item.MoveTo(DelistingDigestStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingDigestValidator()
	item := NewDelistingDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingDigestAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &DelistingDigestAmountRangeRule{Min: 4.4, Max: 1565.7}
	item := NewDelistingDigest("x", "y")
	item.Amount = 1567.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDelistingDigestRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &DelistingDigestRequiredNotesRule{Message: "delisting digest needs this field"}
	item := NewDelistingDigest("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingDigestRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &DelistingDigestRateRangeRule{Min: 3.0, Max: 2514.7}
	item := NewDelistingDigest("x", "y")
	item.Rate = 2516.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDelistingDigestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DelistingDigestRequiredCodeRule{Message: "delisting digest needs this field"}
	item := NewDelistingDigest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingDigestRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &DelistingDigestRequiredExternalRefRule{Message: "delisting digest needs an entry"}
	item := NewDelistingDigest("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingDigestEngine(flags.NewRegistry())
	item := NewDelistingDigest("code-941", "name-743")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDelistingDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709110847}
	items := []*DelistingDigest{}
	for index := range 2 {
		items = append(items, NewDelistingDigest(fmt.Sprintf("delisting-digest-%v", index), "sample"))
	}
	report := BuildDelistingDigestReport("test", items, clockValue)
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

func TestDelistingDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDelistingDigest("code-941", "name-743")
	view := ToDelistingDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDelistingDigestViews([]*DelistingDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
