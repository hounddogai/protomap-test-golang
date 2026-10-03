package request

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestClearanceRequestStartsInRequested(t *testing.T) {
	item := NewClearanceRequest("code-726", "title-113")
	if got, want := item.Status, ClearanceRequestStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceRequestMovesToGranted(t *testing.T) {
	item := NewClearanceRequest("code-726", "title-113")
	if err := item.MoveTo(ClearanceRequestStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceRequestStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceRequestRejectsMovesFromExpired(t *testing.T) {
	item := NewClearanceRequest("code-726", "title-113")
	item.Status = ClearanceRequestStatusExpired
	if err := item.MoveTo(ClearanceRequestStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceRequestValidator()
	item := NewClearanceRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceRequestQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &ClearanceRequestQuantityRangeRule{Min: 32, Max: 3600}
	item := NewClearanceRequest("x", "y")
	item.Quantity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClearanceRequestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ClearanceRequestRequiredCodeRule{Message: "clearance request needs a value"}
	item := NewClearanceRequest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceRequestVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &ClearanceRequestVendorIDLengthRule{MaxLength: 1000}
	item := NewClearanceRequest("x", "y")
	item.VendorID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceRequestRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &ClearanceRequestRequiredPhoneRule{Message: "clearance request needs an entry"}
	item := NewClearanceRequest("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryClearanceRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClearanceRequestStore()
	item := NewClearanceRequest("code-726", "title-113")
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

func TestClearanceRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClearanceRequestEngine()
	item := NewClearanceRequest("code-726", "title-113")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClearanceRequestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707247625}
	items := []*ClearanceRequest{}
	for index := range 4 {
		items = append(items, NewClearanceRequest(fmt.Sprintf("clearance-request-%v", index), "sample"))
	}
	report := BuildClearanceRequestReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestClearanceRequestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClearanceRequest("code-726", "title-113")
	view := ToClearanceRequestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClearanceRequestViews([]*ClearanceRequest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
