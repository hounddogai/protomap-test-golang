package window

import (
	"testing"
)

func TestElasticityWindowStartsInDraft(t *testing.T) {
	item := NewElasticityWindow("code-476", "name-92")
	if got, want := item.Status, ElasticityWindowStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticityWindowMovesToActive(t *testing.T) {
	item := NewElasticityWindow("code-476", "name-92")
	if err := item.MoveTo(ElasticityWindowStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticityWindowStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticityWindowRejectsMovesFromClosed(t *testing.T) {
	item := NewElasticityWindow("code-476", "name-92")
	item.Status = ElasticityWindowStatusClosed
	if err := item.MoveTo(ElasticityWindowStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestElasticityWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultElasticityWindowEngine()
	item := NewElasticityWindow("code-476", "name-92")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
