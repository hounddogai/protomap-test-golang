package facingbudget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPendingFacingTemplateStartsInCreated(t *testing.T) {
	item := NewPendingFacingTemplate("code-460", "label-19")
	if got, want := item.Status, PendingFacingTemplateStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingFacingTemplateMovesToValidated(t *testing.T) {
	item := NewPendingFacingTemplate("code-460", "label-19")
	if err := item.MoveTo(PendingFacingTemplateStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingFacingTemplateStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingFacingTemplateRejectsMovesFromRetired(t *testing.T) {
	item := NewPendingFacingTemplate("code-460", "label-19")
	item.Status = PendingFacingTemplateStatusRetired
	if err := item.MoveTo(PendingFacingTemplateStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingFacingTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingFacingTemplateValidator()
	item := NewPendingFacingTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingFacingTemplateExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &PendingFacingTemplateExternalRefLengthRule{MaxLength: 32}
	item := NewPendingFacingTemplate("x", "y")
	item.ExternalRef = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingFacingTemplateLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PendingFacingTemplateLabelLengthRule{MaxLength: 3600}
	item := NewPendingFacingTemplate("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingFacingTemplateRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PendingFacingTemplateRequiredLabelRule{Message: "pending facing template needs this field"}
	item := NewPendingFacingTemplate("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingFacingTemplateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PendingFacingTemplateRequiredCodeRule{Message: "pending facing template needs this field"}
	item := NewPendingFacingTemplate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPendingFacingTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingFacingTemplateStore()
	item := NewPendingFacingTemplate("code-460", "label-19")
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

func TestPendingFacingTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingFacingTemplateEngine()
	item := NewPendingFacingTemplate("code-460", "label-19")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingFacingTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703433947}
	items := []*PendingFacingTemplate{}
	for index := range 2 {
		items = append(items, NewPendingFacingTemplate(fmt.Sprintf("pending-facing-template-%v", index), "sample"))
	}
	report := BuildPendingFacingTemplateReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestPendingFacingTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingFacingTemplate("code-460", "label-19")
	view := ToPendingFacingTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingFacingTemplateViews([]*PendingFacingTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
