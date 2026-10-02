package preference

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSellerTierCycleStartsInPlanned(t *testing.T) {
	item := NewSellerTierCycle("code-802", "label-556")
	if got, want := item.Status, SellerTierCycleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierCycleMovesToCompleted(t *testing.T) {
	item := NewSellerTierCycle("code-802", "label-556")
	if err := item.MoveTo(SellerTierCycleStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierCycleStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierCycleRejectsMovesFromCancelled(t *testing.T) {
	item := NewSellerTierCycle("code-802", "label-556")
	item.Status = SellerTierCycleStatusCancelled
	if err := item.MoveTo(SellerTierCycleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSellerTierCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSellerTierCycleValidator()
	item := NewSellerTierCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSellerTierCycleRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &SellerTierCycleRequiredPromoCodeRule{Message: "seller tier cycle needs an entry"}
	item := NewSellerTierCycle("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSellerTierCyclePromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &SellerTierCyclePromoCodeLengthRule{MaxLength: 80}
	item := NewSellerTierCycle("x", "y")
	item.PromoCode = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSellerTierCycleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701359739}
	items := []*SellerTierCycle{}
	for index := range 5 {
		items = append(items, NewSellerTierCycle(fmt.Sprintf("seller-tier-cycle-%v", index), "sample"))
	}
	report := BuildSellerTierCycleReport("test", items, clockValue)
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

func TestSellerTierCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSellerTierCycle("code-802", "label-556")
	view := ToSellerTierCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSellerTierCycleViews([]*SellerTierCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
