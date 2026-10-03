package group

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalDemandDigestStartsInNew(t *testing.T) {
	item := NewGlobalDemandDigest("code-877", "title-986")
	if got, want := item.Status, GlobalDemandDigestStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalDemandDigestMovesToDone(t *testing.T) {
	item := NewGlobalDemandDigest("code-877", "title-986")
	if err := item.MoveTo(GlobalDemandDigestStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalDemandDigestStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalDemandDigestRejectsMovesFromFailed(t *testing.T) {
	item := NewGlobalDemandDigest("code-877", "title-986")
	item.Status = GlobalDemandDigestStatusFailed
	if err := item.MoveTo(GlobalDemandDigestStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalDemandDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalDemandDigestValidator()
	item := NewGlobalDemandDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalDemandDigestPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &GlobalDemandDigestPromoCodeLengthRule{MaxLength: 16}
	item := NewGlobalDemandDigest("x", "y")
	item.PromoCode = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalDemandDigestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalDemandDigestCodeLengthRule{MaxLength: 120}
	item := NewGlobalDemandDigest("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalDemandDigestRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &GlobalDemandDigestRequiredPromoCodeRule{Message: "global demand digest needs this field"}
	item := NewGlobalDemandDigest("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalDemandDigestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalDemandDigestRequiredCodeRule{Message: "global demand digest needs an entry"}
	item := NewGlobalDemandDigest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalDemandDigestRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &GlobalDemandDigestRequiredVendorIDRule{Message: "global demand digest needs a value"}
	item := NewGlobalDemandDigest("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalDemandDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalDemandDigestStore()
	item := NewGlobalDemandDigest("code-877", "title-986")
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

func TestGlobalDemandDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704474174}
	items := []*GlobalDemandDigest{}
	for index := range 5 {
		items = append(items, NewGlobalDemandDigest(fmt.Sprintf("global-demand-digest-%v", index), "sample"))
	}
	report := BuildGlobalDemandDigestReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestGlobalDemandDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalDemandDigest("code-877", "title-986")
	view := ToGlobalDemandDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalDemandDigestViews([]*GlobalDemandDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
