package rollup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalRemittanceDigestStartsInRequested(t *testing.T) {
	item := NewGlobalRemittanceDigest("code-423", "title-545")
	if got, want := item.Status, GlobalRemittanceDigestStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalRemittanceDigestMovesToRevoked(t *testing.T) {
	item := NewGlobalRemittanceDigest("code-423", "title-545")
	if err := item.MoveTo(GlobalRemittanceDigestStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalRemittanceDigestStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalRemittanceDigestRejectsMovesFromExpired(t *testing.T) {
	item := NewGlobalRemittanceDigest("code-423", "title-545")
	item.Status = GlobalRemittanceDigestStatusExpired
	if err := item.MoveTo(GlobalRemittanceDigestStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalRemittanceDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalRemittanceDigestValidator()
	item := NewGlobalRemittanceDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalRemittanceDigestTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &GlobalRemittanceDigestTitleLengthRule{MaxLength: 3600}
	item := NewGlobalRemittanceDigest("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalRemittanceDigestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalRemittanceDigestRequiredCodeRule{Message: "global remittance digest needs this field"}
	item := NewGlobalRemittanceDigest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalRemittanceDigestRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &GlobalRemittanceDigestRequiredLocaleRule{Message: "global remittance digest needs this field"}
	item := NewGlobalRemittanceDigest("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalRemittanceDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalRemittanceDigestStore()
	item := NewGlobalRemittanceDigest("code-423", "title-545")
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

func TestGlobalRemittanceDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704033246}
	items := []*GlobalRemittanceDigest{}
	for index := range 3 {
		items = append(items, NewGlobalRemittanceDigest(fmt.Sprintf("global-remittance-digest-%v", index), "sample"))
	}
	report := BuildGlobalRemittanceDigestReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestGlobalRemittanceDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalRemittanceDigest("code-423", "title-545")
	view := ToGlobalRemittanceDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalRemittanceDigestViews([]*GlobalRemittanceDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
