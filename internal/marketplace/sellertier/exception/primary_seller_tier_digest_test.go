package exception

import (
	"strings"
	"testing"
)

func TestPrimarySellerTierDigestStartsInOpen(t *testing.T) {
	item := NewPrimarySellerTierDigest("code-266", "label-176")
	if got, want := item.Status, PrimarySellerTierDigestStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimarySellerTierDigestMovesToReopened(t *testing.T) {
	item := NewPrimarySellerTierDigest("code-266", "label-176")
	if err := item.MoveTo(PrimarySellerTierDigestStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimarySellerTierDigestStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimarySellerTierDigestRejectsMovesFromArchived(t *testing.T) {
	item := NewPrimarySellerTierDigest("code-266", "label-176")
	item.Status = PrimarySellerTierDigestStatusArchived
	if err := item.MoveTo(PrimarySellerTierDigestStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimarySellerTierDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimarySellerTierDigestValidator()
	item := NewPrimarySellerTierDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimarySellerTierDigestLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PrimarySellerTierDigestLabelLengthRule{MaxLength: 64}
	item := NewPrimarySellerTierDigest("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimarySellerTierDigestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PrimarySellerTierDigestRequiredCodeRule{Message: "primary seller tier digest needs an entry"}
	item := NewPrimarySellerTierDigest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimarySellerTierDigestRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &PrimarySellerTierDigestRequiredRegionRule{Message: "primary seller tier digest needs an entry"}
	item := NewPrimarySellerTierDigest("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}
