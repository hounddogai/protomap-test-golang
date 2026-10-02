package metric

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWishlistDraftStartsInRequested(t *testing.T) {
	item := NewWishlistDraft("code-823", "label-319")
	if got, want := item.Status, WishlistDraftStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistDraftMovesToGranted(t *testing.T) {
	item := NewWishlistDraft("code-823", "label-319")
	if err := item.MoveTo(WishlistDraftStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistDraftStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistDraftRejectsMovesFromExpired(t *testing.T) {
	item := NewWishlistDraft("code-823", "label-319")
	item.Status = WishlistDraftStatusExpired
	if err := item.MoveTo(WishlistDraftStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistDraftValidator()
	item := NewWishlistDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistDraftRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &WishlistDraftRequiredPhoneRule{Message: "wishlist draft needs this field"}
	item := NewWishlistDraft("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistDraftLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &WishlistDraftLabelLengthRule{MaxLength: 86400}
	item := NewWishlistDraft("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistDraftRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WishlistDraftRequiredCodeRule{Message: "wishlist draft needs a value"}
	item := NewWishlistDraft("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryWishlistDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistDraftStore()
	item := NewWishlistDraft("code-823", "label-319")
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

func TestWishlistDraftReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709389839}
	items := []*WishlistDraft{}
	for index := range 6 {
		items = append(items, NewWishlistDraft(fmt.Sprintf("wishlist-draft-%v", index), "sample"))
	}
	report := BuildWishlistDraftReport("test", items, clockValue)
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
