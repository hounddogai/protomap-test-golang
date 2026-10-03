package template

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalLocalizationQuotaStartsInDraft(t *testing.T) {
	item := NewGlobalLocalizationQuota("code-561", "title-465")
	if got, want := item.Status, GlobalLocalizationQuotaStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalLocalizationQuotaMovesToActive(t *testing.T) {
	item := NewGlobalLocalizationQuota("code-561", "title-465")
	if err := item.MoveTo(GlobalLocalizationQuotaStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalLocalizationQuotaStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalLocalizationQuotaRejectsMovesFromClosed(t *testing.T) {
	item := NewGlobalLocalizationQuota("code-561", "title-465")
	item.Status = GlobalLocalizationQuotaStatusClosed
	if err := item.MoveTo(GlobalLocalizationQuotaStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryGlobalLocalizationQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalLocalizationQuotaStore()
	item := NewGlobalLocalizationQuota("code-561", "title-465")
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

func TestGlobalLocalizationQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707011890}
	items := []*GlobalLocalizationQuota{}
	for index := range 3 {
		items = append(items, NewGlobalLocalizationQuota(fmt.Sprintf("global-localization-quota-%v", index), "sample"))
	}
	report := BuildGlobalLocalizationQuotaReport("test", items, clockValue)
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

func TestGlobalLocalizationQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalLocalizationQuota("code-561", "title-465")
	view := ToGlobalLocalizationQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalLocalizationQuotaViews([]*GlobalLocalizationQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
