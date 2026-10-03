package schedule

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCompetitorQuoteDigestStartsInNew(t *testing.T) {
	item := NewCompetitorQuoteDigest("code-435", "title-249")
	if got, want := item.Status, CompetitorQuoteDigestStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteDigestMovesToDone(t *testing.T) {
	item := NewCompetitorQuoteDigest("code-435", "title-249")
	if err := item.MoveTo(CompetitorQuoteDigestStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteDigestStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteDigestRejectsMovesFromFailed(t *testing.T) {
	item := NewCompetitorQuoteDigest("code-435", "title-249")
	item.Status = CompetitorQuoteDigestStatusFailed
	if err := item.MoveTo(CompetitorQuoteDigestStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteDigestEngine(flags.NewRegistry())
	item := NewCompetitorQuoteDigest("code-435", "title-249")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
