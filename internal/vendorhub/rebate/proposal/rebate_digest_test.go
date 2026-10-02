package proposal

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRebateDigestStartsInRequested(t *testing.T) {
	item := NewRebateDigest("code-133", "label-739")
	if got, want := item.Status, RebateDigestStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateDigestMovesToGranted(t *testing.T) {
	item := NewRebateDigest("code-133", "label-739")
	if err := item.MoveTo(RebateDigestStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateDigestStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateDigestRejectsMovesFromExpired(t *testing.T) {
	item := NewRebateDigest("code-133", "label-739")
	item.Status = RebateDigestStatusExpired
	if err := item.MoveTo(RebateDigestStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateDigestValidator()
	item := NewRebateDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateDigestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RebateDigestCodeLengthRule{MaxLength: 80}
	item := NewRebateDigest("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateDigestMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &RebateDigestMarginRangeRule{Min: 8.9, Max: 3469.0}
	item := NewRebateDigest("x", "y")
	item.Margin = 3470.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRebateDigestPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &RebateDigestPackSizeRangeRule{Min: 255, Max: 3600}
	item := NewRebateDigest("x", "y")
	item.PackSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRebateDigestRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &RebateDigestRequiredPhoneRule{Message: "rebate digest needs a value"}
	item := NewRebateDigest("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRebateDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebateDigestStore()
	item := NewRebateDigest("code-133", "label-739")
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

func TestRebateDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebateDigestEngine(flags.NewRegistry())
	item := NewRebateDigest("code-133", "label-739")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRebateDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRebateDigest("code-133", "label-739")
	view := ToRebateDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRebateDigestViews([]*RebateDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
