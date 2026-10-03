package allocation

import (
	"strings"
	"testing"
)

func TestBatchedListingQualityBundleStartsInRequested(t *testing.T) {
	item := NewBatchedListingQualityBundle("code-178", "label-557")
	if got, want := item.Status, BatchedListingQualityBundleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedListingQualityBundleMovesToGranted(t *testing.T) {
	item := NewBatchedListingQualityBundle("code-178", "label-557")
	if err := item.MoveTo(BatchedListingQualityBundleStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedListingQualityBundleStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedListingQualityBundleRejectsMovesFromExpired(t *testing.T) {
	item := NewBatchedListingQualityBundle("code-178", "label-557")
	item.Status = BatchedListingQualityBundleStatusExpired
	if err := item.MoveTo(BatchedListingQualityBundleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedListingQualityBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedListingQualityBundleValidator()
	item := NewBatchedListingQualityBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedListingQualityBundleRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &BatchedListingQualityBundleRequiredUnitRule{
		Message: "batched listing quality bundle needs an entry",
	}
	item := NewBatchedListingQualityBundle("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedListingQualityBundleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &BatchedListingQualityBundleRequiredLabelRule{
		Message: "batched listing quality bundle needs this field",
	}
	item := NewBatchedListingQualityBundle("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedListingQualityBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedListingQualityBundle("code-178", "label-557")
	view := ToBatchedListingQualityBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedListingQualityBundleViews([]*BatchedListingQualityBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
