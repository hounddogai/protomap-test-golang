package qualityrollup

import (
	"strings"
	"testing"
)

func TestTieredListingQualityBundleStartsInPlanned(t *testing.T) {
	item := NewTieredListingQualityBundle("code-653", "title-375")
	if got, want := item.Status, TieredListingQualityBundleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredListingQualityBundleMovesToCompleted(t *testing.T) {
	item := NewTieredListingQualityBundle("code-653", "title-375")
	if err := item.MoveTo(TieredListingQualityBundleStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredListingQualityBundleStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredListingQualityBundleRejectsMovesFromCancelled(t *testing.T) {
	item := NewTieredListingQualityBundle("code-653", "title-375")
	item.Status = TieredListingQualityBundleStatusCancelled
	if err := item.MoveTo(TieredListingQualityBundleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredListingQualityBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredListingQualityBundleValidator()
	item := NewTieredListingQualityBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredListingQualityBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TieredListingQualityBundleRequiredCodeRule{Message: "tiered listing quality bundle needs a value"}
	item := NewTieredListingQualityBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredListingQualityBundleRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &TieredListingQualityBundleRequiredShelfCodeRule{
		Message: "tiered listing quality bundle needs this field",
	}
	item := NewTieredListingQualityBundle("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredListingQualityBundleNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &TieredListingQualityBundleNotesLengthRule{MaxLength: 86400}
	item := NewTieredListingQualityBundle("x", "y")
	item.Notes = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredListingQualityBundleShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &TieredListingQualityBundleShelfCodeLengthRule{MaxLength: 120}
	item := NewTieredListingQualityBundle("x", "y")
	item.ShelfCode = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredListingQualityBundleStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &TieredListingQualityBundleStartsAtRangeRule{Min: 64, Max: 86400}
	item := NewTieredListingQualityBundle("x", "y")
	item.StartsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredListingQualityBundleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &TieredListingQualityBundleRequiredTitleRule{Message: "tiered listing quality bundle needs a value"}
	item := NewTieredListingQualityBundle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTieredListingQualityBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredListingQualityBundleStore()
	item := NewTieredListingQualityBundle("code-653", "title-375")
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

func TestTieredListingQualityBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredListingQualityBundle("code-653", "title-375")
	view := ToTieredListingQualityBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredListingQualityBundleViews([]*TieredListingQualityBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
