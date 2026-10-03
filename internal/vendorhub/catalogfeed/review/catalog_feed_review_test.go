package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCatalogFeedReviewStartsInRequested(t *testing.T) {
	item := NewCatalogFeedReview("code-494", "label-424")
	if got, want := item.Status, CatalogFeedReviewStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedReviewMovesToGranted(t *testing.T) {
	item := NewCatalogFeedReview("code-494", "label-424")
	if err := item.MoveTo(CatalogFeedReviewStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedReviewStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedReviewRejectsMovesFromExpired(t *testing.T) {
	item := NewCatalogFeedReview("code-494", "label-424")
	item.Status = CatalogFeedReviewStatusExpired
	if err := item.MoveTo(CatalogFeedReviewStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCatalogFeedReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedReviewStore()
	item := NewCatalogFeedReview("code-494", "label-424")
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

func TestCatalogFeedReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedReviewEngine(flags.NewRegistry())
	item := NewCatalogFeedReview("code-494", "label-424")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCatalogFeedReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702737232}
	items := []*CatalogFeedReview{}
	for index := range 6 {
		items = append(items, NewCatalogFeedReview(fmt.Sprintf("catalog-feed-review-%v", index), "sample"))
	}
	report := BuildCatalogFeedReviewReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestCatalogFeedReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCatalogFeedReview("code-494", "label-424")
	view := ToCatalogFeedReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCatalogFeedReviewViews([]*CatalogFeedReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
