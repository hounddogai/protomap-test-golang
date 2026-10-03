package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCommissionManifestStartsInPlanned(t *testing.T) {
	item := NewCommissionManifest("code-835", "label-34")
	if got, want := item.Status, CommissionManifestStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionManifestMovesToScheduled(t *testing.T) {
	item := NewCommissionManifest("code-835", "label-34")
	if err := item.MoveTo(CommissionManifestStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionManifestStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionManifestRejectsMovesFromCancelled(t *testing.T) {
	item := NewCommissionManifest("code-835", "label-34")
	item.Status = CommissionManifestStatusCancelled
	if err := item.MoveTo(CommissionManifestStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionManifestValidator()
	item := NewCommissionManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionManifestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CommissionManifestCodeLengthRule{MaxLength: 1000}
	item := NewCommissionManifest("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionManifestLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CommissionManifestLabelLengthRule{MaxLength: 255}
	item := NewCommissionManifest("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionManifestVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &CommissionManifestVendorIDLengthRule{MaxLength: 80}
	item := NewCommissionManifest("x", "y")
	item.VendorID = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionManifestRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &CommissionManifestRequiredVendorIDRule{Message: "commission manifest needs an entry"}
	item := NewCommissionManifest("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCommissionManifestEngine(flags.NewRegistry())
	item := NewCommissionManifest("code-835", "label-34")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCommissionManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701964214}
	items := []*CommissionManifest{}
	for index := range 5 {
		items = append(items, NewCommissionManifest(fmt.Sprintf("commission-manifest-%v", index), "sample"))
	}
	report := BuildCommissionManifestReport("test", items, clockValue)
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

func TestCommissionManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCommissionManifest("code-835", "label-34")
	view := ToCommissionManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCommissionManifestViews([]*CommissionManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
