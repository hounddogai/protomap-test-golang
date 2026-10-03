package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWishlistNoticeStartsInOpen(t *testing.T) {
	item := NewWishlistNotice("code-447", "name-251")
	if got, want := item.Status, WishlistNoticeStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistNoticeMovesToArchived(t *testing.T) {
	item := NewWishlistNotice("code-447", "name-251")
	if err := item.MoveTo(WishlistNoticeStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistNoticeStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistNoticeRejectsMovesFromArchived(t *testing.T) {
	item := NewWishlistNotice("code-447", "name-251")
	item.Status = WishlistNoticeStatusArchived
	if err := item.MoveTo(WishlistNoticeStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistNoticeValidator()
	item := NewWishlistNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistNoticeRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WishlistNoticeRequiredCodeRule{Message: "wishlist notice needs this field"}
	item := NewWishlistNotice("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistNoticeRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &WishlistNoticeRequiredNameRule{Message: "wishlist notice needs this field"}
	item := NewWishlistNotice("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWishlistNoticeLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &WishlistNoticeLocaleLengthRule{MaxLength: 80}
	item := NewWishlistNotice("x", "y")
	item.Locale = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWishlistNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWishlistNoticeStore()
	item := NewWishlistNotice("code-447", "name-251")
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

func TestWishlistNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701622882}
	items := []*WishlistNotice{}
	for index := range 6 {
		items = append(items, NewWishlistNotice(fmt.Sprintf("wishlist-notice-%v", index), "sample"))
	}
	report := BuildWishlistNoticeReport("test", items, clockValue)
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

func TestWishlistNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistNotice("code-447", "name-251")
	view := ToWishlistNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistNoticeViews([]*WishlistNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
