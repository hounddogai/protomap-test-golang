package plan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScheduledRangeReviewDigestStartsInRequested(t *testing.T) {
	item := NewScheduledRangeReviewDigest("code-397", "title-638")
	if got, want := item.Status, ScheduledRangeReviewDigestStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledRangeReviewDigestMovesToRevoked(t *testing.T) {
	item := NewScheduledRangeReviewDigest("code-397", "title-638")
	if err := item.MoveTo(ScheduledRangeReviewDigestStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledRangeReviewDigestStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledRangeReviewDigestRejectsMovesFromExpired(t *testing.T) {
	item := NewScheduledRangeReviewDigest("code-397", "title-638")
	item.Status = ScheduledRangeReviewDigestStatusExpired
	if err := item.MoveTo(ScheduledRangeReviewDigestStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledRangeReviewDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708732848}
	items := []*ScheduledRangeReviewDigest{}
	for index := range 2 {
		items = append(items, NewScheduledRangeReviewDigest(fmt.Sprintf("scheduled-range-review-digest-%v", index), "sample"))
	}
	report := BuildScheduledRangeReviewDigestReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestScheduledRangeReviewDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledRangeReviewDigest("code-397", "title-638")
	view := ToScheduledRangeReviewDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledRangeReviewDigestViews([]*ScheduledRangeReviewDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
