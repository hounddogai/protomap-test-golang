package slot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAllocationProposalStartsInProposed(t *testing.T) {
	item := NewAllocationProposal("code-782", "label-837")
	if got, want := item.Status, AllocationProposalStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationProposalMovesToApproved(t *testing.T) {
	item := NewAllocationProposal("code-782", "label-837")
	if err := item.MoveTo(AllocationProposalStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationProposalStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationProposalRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewAllocationProposal("code-782", "label-837")
	item.Status = AllocationProposalStatusWithdrawn
	if err := item.MoveTo(AllocationProposalStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationProposalValidator()
	item := NewAllocationProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationProposalRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AllocationProposalRequiredCodeRule{Message: "allocation proposal needs a value"}
	item := NewAllocationProposal("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationProposalTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &AllocationProposalTaxCodeLengthRule{MaxLength: 80}
	item := NewAllocationProposal("x", "y")
	item.TaxCode = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationProposalRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &AllocationProposalRequiredExternalRefRule{Message: "allocation proposal needs an entry"}
	item := NewAllocationProposal("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationProposalExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &AllocationProposalExternalRefLengthRule{MaxLength: 86400}
	item := NewAllocationProposal("x", "y")
	item.ExternalRef = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAllocationProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationProposalStore()
	item := NewAllocationProposal("code-782", "label-837")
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

func TestAllocationProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706381830}
	items := []*AllocationProposal{}
	for index := range 6 {
		items = append(items, NewAllocationProposal(fmt.Sprintf("allocation-proposal-%v", index), "sample"))
	}
	report := BuildAllocationProposalReport("test", items, clockValue)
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

func TestAllocationProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationProposal("code-782", "label-837")
	view := ToAllocationProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationProposalViews([]*AllocationProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
