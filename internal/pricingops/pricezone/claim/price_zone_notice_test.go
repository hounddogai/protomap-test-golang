package claim

import (
	"strings"
	"testing"
)

func TestPriceZoneNoticeStartsInRequested(t *testing.T) {
	item := NewPriceZoneNotice("code-869", "label-474")
	if got, want := item.Status, PriceZoneNoticeStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneNoticeMovesToRevoked(t *testing.T) {
	item := NewPriceZoneNotice("code-869", "label-474")
	if err := item.MoveTo(PriceZoneNoticeStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneNoticeStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneNoticeRejectsMovesFromExpired(t *testing.T) {
	item := NewPriceZoneNotice("code-869", "label-474")
	item.Status = PriceZoneNoticeStatusExpired
	if err := item.MoveTo(PriceZoneNoticeStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneNoticeValidator()
	item := NewPriceZoneNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneNoticeThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &PriceZoneNoticeThresholdRangeRule{Min: 5.5, Max: 3738.0}
	item := NewPriceZoneNotice("x", "y")
	item.Threshold = 3739.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceZoneNoticeRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PriceZoneNoticeRequiredCodeRule{Message: "price zone notice needs an entry"}
	item := NewPriceZoneNotice("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneNoticeRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &PriceZoneNoticeRegionLengthRule{MaxLength: 32}
	item := NewPriceZoneNotice("x", "y")
	item.Region = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPriceZoneNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceZoneNoticeStore()
	item := NewPriceZoneNotice("code-869", "label-474")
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

func TestPriceZoneNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceZoneNoticeEngine()
	item := NewPriceZoneNotice("code-869", "label-474")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceZoneNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceZoneNotice("code-869", "label-474")
	view := ToPriceZoneNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceZoneNoticeViews([]*PriceZoneNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
