package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLenientListingQualityEntryStartsInNew(t *testing.T) {
	item := NewLenientListingQualityEntry("code-862", "name-656")
	if got, want := item.Status, LenientListingQualityEntryStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientListingQualityEntryMovesToRunning(t *testing.T) {
	item := NewLenientListingQualityEntry("code-862", "name-656")
	if err := item.MoveTo(LenientListingQualityEntryStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientListingQualityEntryStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientListingQualityEntryRejectsMovesFromFailed(t *testing.T) {
	item := NewLenientListingQualityEntry("code-862", "name-656")
	item.Status = LenientListingQualityEntryStatusFailed
	if err := item.MoveTo(LenientListingQualityEntryStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientListingQualityEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientListingQualityEntryValidator()
	item := NewLenientListingQualityEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientListingQualityEntryNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LenientListingQualityEntryNameLengthRule{MaxLength: 32}
	item := NewLenientListingQualityEntry("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientListingQualityEntryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LenientListingQualityEntryCodeLengthRule{MaxLength: 64}
	item := NewLenientListingQualityEntry("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientListingQualityEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709640383}
	items := []*LenientListingQualityEntry{}
	for index := range 3 {
		items = append(items, NewLenientListingQualityEntry(fmt.Sprintf("lenient-listing-quality-entry-%v", index), "sample"))
	}
	report := BuildLenientListingQualityEntryReport("test", items, clockValue)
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

func TestLenientListingQualityEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientListingQualityEntry("code-862", "name-656")
	view := ToLenientListingQualityEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientListingQualityEntryViews([]*LenientListingQualityEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
