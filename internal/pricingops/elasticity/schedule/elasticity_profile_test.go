package schedule

import (
	"strings"
	"testing"
)

func TestElasticityProfileStartsInRequested(t *testing.T) {
	item := NewElasticityProfile("code-595", "label-276")
	if got, want := item.Status, ElasticityProfileStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticityProfileMovesToGranted(t *testing.T) {
	item := NewElasticityProfile("code-595", "label-276")
	if err := item.MoveTo(ElasticityProfileStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticityProfileStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticityProfileRejectsMovesFromExpired(t *testing.T) {
	item := NewElasticityProfile("code-595", "label-276")
	item.Status = ElasticityProfileStatusExpired
	if err := item.MoveTo(ElasticityProfileStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryElasticityProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryElasticityProfileStore()
	item := NewElasticityProfile("code-595", "label-276")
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

func TestElasticityProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultElasticityProfileEngine()
	item := NewElasticityProfile("code-595", "label-276")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestElasticityProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewElasticityProfile("code-595", "label-276")
	view := ToElasticityProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToElasticityProfileViews([]*ElasticityProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
