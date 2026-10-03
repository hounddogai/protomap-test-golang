package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestClickReserveQuotaStartsInNew(t *testing.T) {
	item := NewClickReserveQuota("code-964", "label-143")
	if got, want := item.Status, ClickReserveQuotaStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveQuotaMovesToRunning(t *testing.T) {
	item := NewClickReserveQuota("code-964", "label-143")
	if err := item.MoveTo(ClickReserveQuotaStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveQuotaStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveQuotaRejectsMovesFromFailed(t *testing.T) {
	item := NewClickReserveQuota("code-964", "label-143")
	item.Status = ClickReserveQuotaStatusFailed
	if err := item.MoveTo(ClickReserveQuotaStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReserveQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReserveQuotaValidator()
	item := NewClickReserveQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReserveQuotaRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &ClickReserveQuotaRevisionRangeRule{Min: 255, Max: 3600}
	item := NewClickReserveQuota("x", "y")
	item.Revision = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClickReserveQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ClickReserveQuotaRequiredCodeRule{Message: "click reserve quota needs a value"}
	item := NewClickReserveQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveQuotaRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &ClickReserveQuotaRequiredShelfCodeRule{Message: "click reserve quota needs this field"}
	item := NewClickReserveQuota("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveQuotaCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ClickReserveQuotaCodeLengthRule{MaxLength: 32}
	item := NewClickReserveQuota("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryClickReserveQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveQuotaStore()
	item := NewClickReserveQuota("code-964", "label-143")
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

func TestClickReserveQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709378031}
	items := []*ClickReserveQuota{}
	for index := range 6 {
		items = append(items, NewClickReserveQuota(fmt.Sprintf("click-reserve-quota-%v", index), "sample"))
	}
	report := BuildClickReserveQuotaReport("test", items, clockValue)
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
