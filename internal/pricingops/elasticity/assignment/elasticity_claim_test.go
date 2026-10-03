package assignment

import (
	"strings"
	"testing"
)

func TestElasticityClaimStartsInProposed(t *testing.T) {
	item := NewElasticityClaim("code-520", "name-477")
	if got, want := item.Status, ElasticityClaimStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticityClaimMovesToApproved(t *testing.T) {
	item := NewElasticityClaim("code-520", "name-477")
	if err := item.MoveTo(ElasticityClaimStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticityClaimStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticityClaimRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewElasticityClaim("code-520", "name-477")
	item.Status = ElasticityClaimStatusWithdrawn
	if err := item.MoveTo(ElasticityClaimStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryElasticityClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryElasticityClaimStore()
	item := NewElasticityClaim("code-520", "name-477")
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

func TestElasticityClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewElasticityClaim("code-520", "name-477")
	view := ToElasticityClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToElasticityClaimViews([]*ElasticityClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
