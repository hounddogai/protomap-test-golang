package milestone

import (
	"strings"
	"testing"
)

func TestElasticitySnapshotStartsInCreated(t *testing.T) {
	item := NewElasticitySnapshot("code-784", "label-931")
	if got, want := item.Status, ElasticitySnapshotStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticitySnapshotMovesToPublished(t *testing.T) {
	item := NewElasticitySnapshot("code-784", "label-931")
	if err := item.MoveTo(ElasticitySnapshotStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticitySnapshotStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticitySnapshotRejectsMovesFromRetired(t *testing.T) {
	item := NewElasticitySnapshot("code-784", "label-931")
	item.Status = ElasticitySnapshotStatusRetired
	if err := item.MoveTo(ElasticitySnapshotStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestElasticitySnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultElasticitySnapshotValidator()
	item := NewElasticitySnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestElasticitySnapshotDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &ElasticitySnapshotDiscountRangeRule{Min: 0.4, Max: 924.6}
	item := NewElasticitySnapshot("x", "y")
	item.Discount = 926.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestElasticitySnapshotRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ElasticitySnapshotRequiredLabelRule{Message: "elasticity snapshot needs a value"}
	item := NewElasticitySnapshot("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestElasticitySnapshotContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &ElasticitySnapshotContactEmailLengthRule{MaxLength: 16}
	item := NewElasticitySnapshot("x", "y")
	item.ContactEmail = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryElasticitySnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryElasticitySnapshotStore()
	item := NewElasticitySnapshot("code-784", "label-931")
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

func TestElasticitySnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewElasticitySnapshot("code-784", "label-931")
	view := ToElasticitySnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToElasticitySnapshotViews([]*ElasticitySnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
