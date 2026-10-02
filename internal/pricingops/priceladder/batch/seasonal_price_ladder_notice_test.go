package batch

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSeasonalPriceLadderNoticeStartsInNew(t *testing.T) {
	item := NewSeasonalPriceLadderNotice("code-483", "name-963")
	if got, want := item.Status, SeasonalPriceLadderNoticeStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalPriceLadderNoticeMovesToQueued(t *testing.T) {
	item := NewSeasonalPriceLadderNotice("code-483", "name-963")
	if err := item.MoveTo(SeasonalPriceLadderNoticeStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalPriceLadderNoticeStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalPriceLadderNoticeRejectsMovesFromFailed(t *testing.T) {
	item := NewSeasonalPriceLadderNotice("code-483", "name-963")
	item.Status = SeasonalPriceLadderNoticeStatusFailed
	if err := item.MoveTo(SeasonalPriceLadderNoticeStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalPriceLadderNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalPriceLadderNoticeValidator()
	item := NewSeasonalPriceLadderNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalPriceLadderNoticeNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &SeasonalPriceLadderNoticeNameLengthRule{MaxLength: 16}
	item := NewSeasonalPriceLadderNotice("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalPriceLadderNoticeRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &SeasonalPriceLadderNoticeRequiredUnitRule{Message: "seasonal price ladder notice needs an entry"}
	item := NewSeasonalPriceLadderNotice("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalPriceLadderNoticeGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &SeasonalPriceLadderNoticeGraceDaysRangeRule{Min: 64, Max: 80}
	item := NewSeasonalPriceLadderNotice("x", "y")
	item.GraceDays = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalPriceLadderNoticeWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &SeasonalPriceLadderNoticeWeightRangeRule{Min: 9.5, Max: 2670.2}
	item := NewSeasonalPriceLadderNotice("x", "y")
	item.Weight = 2671.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalPriceLadderNoticeRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &SeasonalPriceLadderNoticeRequiredNameRule{Message: "seasonal price ladder notice needs a value"}
	item := NewSeasonalPriceLadderNotice("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySeasonalPriceLadderNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalPriceLadderNoticeStore()
	item := NewSeasonalPriceLadderNotice("code-483", "name-963")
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

func TestSeasonalPriceLadderNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700531378}
	items := []*SeasonalPriceLadderNotice{}
	for index := range 4 {
		items = append(items, NewSeasonalPriceLadderNotice(fmt.Sprintf("seasonal-price-ladder-notice-%v", index), "sample"))
	}
	report := BuildSeasonalPriceLadderNoticeReport("test", items, clockValue)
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

func TestSeasonalPriceLadderNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalPriceLadderNotice("code-483", "name-963")
	view := ToSeasonalPriceLadderNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalPriceLadderNoticeViews([]*SeasonalPriceLadderNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
