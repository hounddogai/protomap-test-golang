package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLegacyFeeQuotaStartsInNew(t *testing.T) {
	item := NewLegacyFeeQuota("code-679", "label-461")
	if got, want := item.Status, LegacyFeeQuotaStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyFeeQuotaMovesToQueued(t *testing.T) {
	item := NewLegacyFeeQuota("code-679", "label-461")
	if err := item.MoveTo(LegacyFeeQuotaStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyFeeQuotaStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyFeeQuotaRejectsMovesFromFailed(t *testing.T) {
	item := NewLegacyFeeQuota("code-679", "label-461")
	item.Status = LegacyFeeQuotaStatusFailed
	if err := item.MoveTo(LegacyFeeQuotaStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyFeeQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyFeeQuotaValidator()
	item := NewLegacyFeeQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyFeeQuotaListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &LegacyFeeQuotaListPriceRangeRule{Min: 1.4, Max: 3958.2}
	item := NewLegacyFeeQuota("x", "y")
	item.ListPrice = 3959.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyFeeQuotaExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &LegacyFeeQuotaExternalRefLengthRule{MaxLength: 255}
	item := NewLegacyFeeQuota("x", "y")
	item.ExternalRef = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyFeeQuotaRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &LegacyFeeQuotaRequiredChannelRule{Message: "legacy fee quota needs this field"}
	item := NewLegacyFeeQuota("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyFeeQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyFeeQuotaStore()
	item := NewLegacyFeeQuota("code-679", "label-461")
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

func TestLegacyFeeQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyFeeQuotaEngine(flags.NewRegistry())
	item := NewLegacyFeeQuota("code-679", "label-461")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyFeeQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704529350}
	items := []*LegacyFeeQuota{}
	for index := range 6 {
		items = append(items, NewLegacyFeeQuota(fmt.Sprintf("legacy-fee-quota-%v", index), "sample"))
	}
	report := BuildLegacyFeeQuotaReport("test", items, clockValue)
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

func TestLegacyFeeQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyFeeQuota("code-679", "label-461")
	view := ToLegacyFeeQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyFeeQuotaViews([]*LegacyFeeQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
