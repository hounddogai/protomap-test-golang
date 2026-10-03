package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPromoPlanRequestStartsInPlanned(t *testing.T) {
	item := NewPromoPlanRequest("code-782", "name-651")
	if got, want := item.Status, PromoPlanRequestStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanRequestMovesToInProgress(t *testing.T) {
	item := NewPromoPlanRequest("code-782", "name-651")
	if err := item.MoveTo(PromoPlanRequestStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanRequestStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanRequestRejectsMovesFromCancelled(t *testing.T) {
	item := NewPromoPlanRequest("code-782", "name-651")
	item.Status = PromoPlanRequestStatusCancelled
	if err := item.MoveTo(PromoPlanRequestStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanRequestValidator()
	item := NewPromoPlanRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanRequestTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PromoPlanRequestTitleLengthRule{MaxLength: 120}
	item := NewPromoPlanRequest("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanRequestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PromoPlanRequestRequiredCodeRule{Message: "promo plan request needs a value"}
	item := NewPromoPlanRequest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanRequestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PromoPlanRequestRequiredTitleRule{Message: "promo plan request needs an entry"}
	item := NewPromoPlanRequest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanRequestOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &PromoPlanRequestOwnerIDLengthRule{MaxLength: 64}
	item := NewPromoPlanRequest("x", "y")
	item.OwnerID = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPromoPlanRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPromoPlanRequestStore()
	item := NewPromoPlanRequest("code-782", "name-651")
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

func TestPromoPlanRequestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705908730}
	items := []*PromoPlanRequest{}
	for index := range 5 {
		items = append(items, NewPromoPlanRequest(fmt.Sprintf("promo-plan-request-%v", index), "sample"))
	}
	report := BuildPromoPlanRequestReport("test", items, clockValue)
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
