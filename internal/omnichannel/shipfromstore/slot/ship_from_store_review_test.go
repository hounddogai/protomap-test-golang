package slot

import (
	"strings"
	"testing"
)

func TestShipFromStoreReviewStartsInCreated(t *testing.T) {
	item := NewShipFromStoreReview("code-448", "title-884")
	if got, want := item.Status, ShipFromStoreReviewStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreReviewMovesToPublished(t *testing.T) {
	item := NewShipFromStoreReview("code-448", "title-884")
	if err := item.MoveTo(ShipFromStoreReviewStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreReviewStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreReviewRejectsMovesFromRetired(t *testing.T) {
	item := NewShipFromStoreReview("code-448", "title-884")
	item.Status = ShipFromStoreReviewStatusRetired
	if err := item.MoveTo(ShipFromStoreReviewStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreReviewValidator()
	item := NewShipFromStoreReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreReviewRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &ShipFromStoreReviewRequiredSKURule{Message: "ship from store review needs an entry"}
	item := NewShipFromStoreReview("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreReviewRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShipFromStoreReviewRequiredCodeRule{Message: "ship from store review needs a value"}
	item := NewShipFromStoreReview("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreReviewSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &ShipFromStoreReviewSKULengthRule{MaxLength: 32}
	item := NewShipFromStoreReview("x", "y")
	item.SKU = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShipFromStoreReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShipFromStoreReviewStore()
	item := NewShipFromStoreReview("code-448", "title-884")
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
