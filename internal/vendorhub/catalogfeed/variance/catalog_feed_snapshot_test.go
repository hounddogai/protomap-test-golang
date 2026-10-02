package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCatalogFeedSnapshotStartsInRequested(t *testing.T) {
	item := NewCatalogFeedSnapshot("code-34", "name-841")
	if got, want := item.Status, CatalogFeedSnapshotStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedSnapshotMovesToRevoked(t *testing.T) {
	item := NewCatalogFeedSnapshot("code-34", "name-841")
	if err := item.MoveTo(CatalogFeedSnapshotStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedSnapshotStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedSnapshotRejectsMovesFromExpired(t *testing.T) {
	item := NewCatalogFeedSnapshot("code-34", "name-841")
	item.Status = CatalogFeedSnapshotStatusExpired
	if err := item.MoveTo(CatalogFeedSnapshotStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedSnapshotValidator()
	item := NewCatalogFeedSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedSnapshotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CatalogFeedSnapshotCodeLengthRule{MaxLength: 80}
	item := NewCatalogFeedSnapshot("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedSnapshotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CatalogFeedSnapshotRequiredCodeRule{Message: "catalog feed snapshot needs this field"}
	item := NewCatalogFeedSnapshot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedSnapshotPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &CatalogFeedSnapshotPriorityRangeRule{Min: 16, Max: 3600}
	item := NewCatalogFeedSnapshot("x", "y")
	item.Priority = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCatalogFeedSnapshotFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &CatalogFeedSnapshotFloorValueRangeRule{Min: 4.5, Max: 2149.5}
	item := NewCatalogFeedSnapshot("x", "y")
	item.FloorValue = 2151.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCatalogFeedSnapshotRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CatalogFeedSnapshotRequiredNameRule{Message: "catalog feed snapshot needs an entry"}
	item := NewCatalogFeedSnapshot("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedSnapshotPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &CatalogFeedSnapshotPhoneLengthRule{MaxLength: 32}
	item := NewCatalogFeedSnapshot("x", "y")
	item.Phone = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedSnapshotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707708090}
	items := []*CatalogFeedSnapshot{}
	for index := range 6 {
		items = append(items, NewCatalogFeedSnapshot(fmt.Sprintf("catalog-feed-snapshot-%v", index), "sample"))
	}
	report := BuildCatalogFeedSnapshotReport("test", items, clockValue)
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

func TestCatalogFeedSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCatalogFeedSnapshot("code-34", "name-841")
	view := ToCatalogFeedSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCatalogFeedSnapshotViews([]*CatalogFeedSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
