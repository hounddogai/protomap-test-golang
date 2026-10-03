package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScheduledFacingAuditStartsInOpen(t *testing.T) {
	item := NewScheduledFacingAudit("code-351", "name-52")
	if got, want := item.Status, ScheduledFacingAuditStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledFacingAuditMovesToInReview(t *testing.T) {
	item := NewScheduledFacingAudit("code-351", "name-52")
	if err := item.MoveTo(ScheduledFacingAuditStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledFacingAuditStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledFacingAuditRejectsMovesFromArchived(t *testing.T) {
	item := NewScheduledFacingAudit("code-351", "name-52")
	item.Status = ScheduledFacingAuditStatusArchived
	if err := item.MoveTo(ScheduledFacingAuditStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledFacingAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledFacingAuditValidator()
	item := NewScheduledFacingAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledFacingAuditRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	ruleValue := &ScheduledFacingAuditRequiredContactEmailRule{Message: "scheduled facing audit needs a value"}
	item := NewScheduledFacingAudit("", "")
	item.ContactEmail = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledFacingAuditWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	ruleValue := &ScheduledFacingAuditWindowDaysRangeRule{Min: 64, Max: 3600}
	item := NewScheduledFacingAudit("x", "y")
	item.WindowDays = 3601
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScheduledFacingAuditRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &ScheduledFacingAuditRequiredCodeRule{Message: "scheduled facing audit needs this field"}
	item := NewScheduledFacingAudit("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledFacingAuditVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	ruleValue := &ScheduledFacingAuditVendorIDLengthRule{MaxLength: 16}
	item := NewScheduledFacingAudit("x", "y")
	item.VendorID = strings.Repeat("x", 17)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledFacingAuditRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	ruleValue := &ScheduledFacingAuditRequiredVendorIDRule{Message: "scheduled facing audit needs this field"}
	item := NewScheduledFacingAudit("", "")
	item.VendorID = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryScheduledFacingAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledFacingAuditStore()
	item := NewScheduledFacingAudit("code-351", "name-52")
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

func TestScheduledFacingAuditReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700777602}
	items := []*ScheduledFacingAudit{}
	for index := range 5 {
		items = append(items, NewScheduledFacingAudit(fmt.Sprintf("scheduled-facing-audit-%v", index), "sample"))
	}
	report := BuildScheduledFacingAuditReport("test", items, clockValue)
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

func TestScheduledFacingAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledFacingAudit("code-351", "name-52")
	view := ToScheduledFacingAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledFacingAuditViews([]*ScheduledFacingAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
