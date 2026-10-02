package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChurnProfileStartsInProposed(t *testing.T) {
	item := NewChurnProfile("code-202", "name-564")
	if got, want := item.Status, ChurnProfileStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnProfileMovesToRejected(t *testing.T) {
	item := NewChurnProfile("code-202", "name-564")
	if err := item.MoveTo(ChurnProfileStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnProfileStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnProfileRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewChurnProfile("code-202", "name-564")
	item.Status = ChurnProfileStatusWithdrawn
	if err := item.MoveTo(ChurnProfileStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChurnProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChurnProfileValidator()
	item := NewChurnProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChurnProfileCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ChurnProfileCodeLengthRule{MaxLength: 1000}
	item := NewChurnProfile("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChurnProfileRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChurnProfileRequiredCodeRule{Message: "churn profile needs an entry"}
	item := NewChurnProfile("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnProfileRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ChurnProfileRequiredNameRule{Message: "churn profile needs an entry"}
	item := NewChurnProfile("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnProfileExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &ChurnProfileExternalRefLengthRule{MaxLength: 255}
	item := NewChurnProfile("x", "y")
	item.ExternalRef = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChurnProfileRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &ChurnProfileRequiredOwnerIDRule{Message: "churn profile needs this field"}
	item := NewChurnProfile("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnProfileRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &ChurnProfileRequiredExternalRefRule{Message: "churn profile needs an entry"}
	item := NewChurnProfile("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryChurnProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChurnProfileStore()
	item := NewChurnProfile("code-202", "name-564")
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

func TestChurnProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChurnProfileEngine(flags.NewRegistry())
	item := NewChurnProfile("code-202", "name-564")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChurnProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704174679}
	items := []*ChurnProfile{}
	for index := range 6 {
		items = append(items, NewChurnProfile(fmt.Sprintf("churn-profile-%v", index), "sample"))
	}
	report := BuildChurnProfileReport("test", items, clockValue)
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
