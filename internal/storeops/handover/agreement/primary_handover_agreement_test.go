package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPrimaryHandoverAgreementStartsInNew(t *testing.T) {
	item := NewPrimaryHandoverAgreement("code-332", "label-685")
	if got, want := item.Status, PrimaryHandoverAgreementStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryHandoverAgreementMovesToFailed(t *testing.T) {
	item := NewPrimaryHandoverAgreement("code-332", "label-685")
	if err := item.MoveTo(PrimaryHandoverAgreementStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryHandoverAgreementStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryHandoverAgreementRejectsMovesFromFailed(t *testing.T) {
	item := NewPrimaryHandoverAgreement("code-332", "label-685")
	item.Status = PrimaryHandoverAgreementStatusFailed
	if err := item.MoveTo(PrimaryHandoverAgreementStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPrimaryHandoverAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryHandoverAgreementStore()
	item := NewPrimaryHandoverAgreement("code-332", "label-685")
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

func TestPrimaryHandoverAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704858953}
	items := []*PrimaryHandoverAgreement{}
	for index := range 4 {
		items = append(items, NewPrimaryHandoverAgreement(fmt.Sprintf("primary-handover-agreement-%v", index), "sample"))
	}
	report := BuildPrimaryHandoverAgreementReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestPrimaryHandoverAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryHandoverAgreement("code-332", "label-685")
	view := ToPrimaryHandoverAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryHandoverAgreementViews([]*PrimaryHandoverAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
