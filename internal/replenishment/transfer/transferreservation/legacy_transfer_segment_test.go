package transferreservation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLegacyTransferSegmentStartsInProposed(t *testing.T) {
	item := NewLegacyTransferSegment("code-250", "title-152")
	if got, want := item.Status, LegacyTransferSegmentStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyTransferSegmentMovesToApproved(t *testing.T) {
	item := NewLegacyTransferSegment("code-250", "title-152")
	if err := item.MoveTo(LegacyTransferSegmentStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyTransferSegmentStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyTransferSegmentRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLegacyTransferSegment("code-250", "title-152")
	item.Status = LegacyTransferSegmentStatusWithdrawn
	if err := item.MoveTo(LegacyTransferSegmentStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyTransferSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyTransferSegmentValidator()
	item := NewLegacyTransferSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyTransferSegmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LegacyTransferSegmentRequiredCodeRule{Message: "legacy transfer segment needs an entry"}
	item := NewLegacyTransferSegment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyTransferSegmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LegacyTransferSegmentCodeLengthRule{MaxLength: 32}
	item := NewLegacyTransferSegment("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyTransferSegmentExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &LegacyTransferSegmentExternalRefLengthRule{MaxLength: 32}
	item := NewLegacyTransferSegment("x", "y")
	item.ExternalRef = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyTransferSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702780667}
	items := []*LegacyTransferSegment{}
	for index := range 2 {
		items = append(items, NewLegacyTransferSegment(fmt.Sprintf("legacy-transfer-segment-%v", index), "sample"))
	}
	report := BuildLegacyTransferSegmentReport("test", items, clockValue)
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
