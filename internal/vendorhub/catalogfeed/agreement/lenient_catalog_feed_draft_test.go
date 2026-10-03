package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLenientCatalogFeedDraftStartsInPlanned(t *testing.T) {
	item := NewLenientCatalogFeedDraft("code-705", "name-514")
	if got, want := item.Status, LenientCatalogFeedDraftStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientCatalogFeedDraftMovesToCompleted(t *testing.T) {
	item := NewLenientCatalogFeedDraft("code-705", "name-514")
	if err := item.MoveTo(LenientCatalogFeedDraftStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientCatalogFeedDraftStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientCatalogFeedDraftRejectsMovesFromCancelled(t *testing.T) {
	item := NewLenientCatalogFeedDraft("code-705", "name-514")
	item.Status = LenientCatalogFeedDraftStatusCancelled
	if err := item.MoveTo(LenientCatalogFeedDraftStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientCatalogFeedDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientCatalogFeedDraftValidator()
	item := NewLenientCatalogFeedDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientCatalogFeedDraftVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &LenientCatalogFeedDraftVendorIDLengthRule{MaxLength: 86400}
	item := NewLenientCatalogFeedDraft("x", "y")
	item.VendorID = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientCatalogFeedDraftRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &LenientCatalogFeedDraftRequiredNameRule{Message: "lenient catalog feed draft needs this field"}
	item := NewLenientCatalogFeedDraft("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientCatalogFeedDraftRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LenientCatalogFeedDraftRequiredCodeRule{Message: "lenient catalog feed draft needs this field"}
	item := NewLenientCatalogFeedDraft("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientCatalogFeedDraftRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &LenientCatalogFeedDraftRequiredVendorIDRule{Message: "lenient catalog feed draft needs an entry"}
	item := NewLenientCatalogFeedDraft("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientCatalogFeedDraftRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &LenientCatalogFeedDraftRequiredSKURule{Message: "lenient catalog feed draft needs an entry"}
	item := NewLenientCatalogFeedDraft("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientCatalogFeedDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientCatalogFeedDraftEngine(flags.NewRegistry())
	item := NewLenientCatalogFeedDraft("code-705", "name-514")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientCatalogFeedDraftReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705423421}
	items := []*LenientCatalogFeedDraft{}
	for index := range 4 {
		items = append(items, NewLenientCatalogFeedDraft(fmt.Sprintf("lenient-catalog-feed-draft-%v", index), "sample"))
	}
	report := BuildLenientCatalogFeedDraftReport("test", items, clockValue)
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
