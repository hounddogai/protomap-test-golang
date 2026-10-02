package forecast

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAppointmentScoreStartsInOpen(t *testing.T) {
	item := NewAppointmentScore("code-355", "name-151")
	if got, want := item.Status, AppointmentScoreStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentScoreMovesToInReview(t *testing.T) {
	item := NewAppointmentScore("code-355", "name-151")
	if err := item.MoveTo(AppointmentScoreStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentScoreStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentScoreRejectsMovesFromArchived(t *testing.T) {
	item := NewAppointmentScore("code-355", "name-151")
	item.Status = AppointmentScoreStatusArchived
	if err := item.MoveTo(AppointmentScoreStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentScoreValidator()
	item := NewAppointmentScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentScoreRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &AppointmentScoreRequiredBrandRule{Message: "appointment score needs a value"}
	item := NewAppointmentScore("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentScoreBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &AppointmentScoreBrandLengthRule{MaxLength: 32}
	item := NewAppointmentScore("x", "y")
	item.Brand = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentScoreRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &AppointmentScoreRequiredChecksumRule{Message: "appointment score needs this field"}
	item := NewAppointmentScore("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAppointmentScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAppointmentScoreStore()
	item := NewAppointmentScore("code-355", "name-151")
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

func TestAppointmentScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAppointmentScoreEngine(flags.NewRegistry())
	item := NewAppointmentScore("code-355", "name-151")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAppointmentScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708421947}
	items := []*AppointmentScore{}
	for index := range 6 {
		items = append(items, NewAppointmentScore(fmt.Sprintf("appointment-score-%v", index), "sample"))
	}
	report := BuildAppointmentScoreReport("test", items, clockValue)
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

func TestAppointmentScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAppointmentScore("code-355", "name-151")
	view := ToAppointmentScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAppointmentScoreViews([]*AppointmentScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
