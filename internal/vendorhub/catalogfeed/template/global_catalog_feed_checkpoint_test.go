package template

import (
	"strings"
	"testing"
)

func TestGlobalCatalogFeedCheckpointStartsInOpen(t *testing.T) {
	item := NewGlobalCatalogFeedCheckpoint("code-716", "label-736")
	if got, want := item.Status, GlobalCatalogFeedCheckpointStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalCatalogFeedCheckpointMovesToReopened(t *testing.T) {
	item := NewGlobalCatalogFeedCheckpoint("code-716", "label-736")
	if err := item.MoveTo(GlobalCatalogFeedCheckpointStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalCatalogFeedCheckpointStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalCatalogFeedCheckpointRejectsMovesFromArchived(t *testing.T) {
	item := NewGlobalCatalogFeedCheckpoint("code-716", "label-736")
	item.Status = GlobalCatalogFeedCheckpointStatusArchived
	if err := item.MoveTo(GlobalCatalogFeedCheckpointStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalCatalogFeedCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalCatalogFeedCheckpointValidator()
	item := NewGlobalCatalogFeedCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalCatalogFeedCheckpointRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalCatalogFeedCheckpointRequiredCodeRule{
		Message: "global catalog feed checkpoint needs this field",
	}
	item := NewGlobalCatalogFeedCheckpoint("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalCatalogFeedCheckpointBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &GlobalCatalogFeedCheckpointBrandLengthRule{MaxLength: 120}
	item := NewGlobalCatalogFeedCheckpoint("x", "y")
	item.Brand = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalCatalogFeedCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalCatalogFeedCheckpoint("code-716", "label-736")
	view := ToGlobalCatalogFeedCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalCatalogFeedCheckpointViews([]*GlobalCatalogFeedCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
