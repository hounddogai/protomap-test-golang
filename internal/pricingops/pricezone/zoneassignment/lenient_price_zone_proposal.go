package zoneassignment

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientPriceZoneProposalStatus where a lenient price zone proposal is in its life cycle.
type LenientPriceZoneProposalStatus string

const (
	LenientPriceZoneProposalStatusNew     LenientPriceZoneProposalStatus = "new"
	LenientPriceZoneProposalStatusQueued  LenientPriceZoneProposalStatus = "queued"
	LenientPriceZoneProposalStatusRunning LenientPriceZoneProposalStatus = "running"
	LenientPriceZoneProposalStatusDone    LenientPriceZoneProposalStatus = "done"
	LenientPriceZoneProposalStatusFailed  LenientPriceZoneProposalStatus = "failed"
)

// LenientPriceZoneProposal is a lenient price zone proposal. Its code is unique within a tenant.
type LenientPriceZoneProposal struct {
	Code         string
	Label        string
	MarginRate   float64
	StoreID      string
	ReorderPoint int
	Minimum      float64
	ListPrice    float64
	Status       LenientPriceZoneProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientPriceZoneProposal) IsTerminal() bool {
	switch l.Status {
	case LenientPriceZoneProposalStatusFailed:
		return true
	}
	return false
}

func (l *LenientPriceZoneProposal) CanMoveTo(next LenientPriceZoneProposalStatus) bool {
	switch l.Status {
	case LenientPriceZoneProposalStatusNew:
		switch next {
		case LenientPriceZoneProposalStatusFailed:
			return true
		}
		return false
	case LenientPriceZoneProposalStatusQueued:
		return next == LenientPriceZoneProposalStatusDone
	case LenientPriceZoneProposalStatusRunning:
		switch next {
		case LenientPriceZoneProposalStatusDone, LenientPriceZoneProposalStatusFailed:
			return true
		}
		return false
	case LenientPriceZoneProposalStatusDone:
		return next == LenientPriceZoneProposalStatusFailed
	}
	return false
}

func (l *LenientPriceZoneProposal) MoveTo(next LenientPriceZoneProposalStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient price zone proposal %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientPriceZoneProposal) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "lenient price zone proposal", l.Code)
}

func (l *LenientPriceZoneProposal) WeightedVolume() float64 {
	return math.Round((l.ListPrice+l.MarginRate)*100) / 100
}

func (l *LenientPriceZoneProposal) Copy() *LenientPriceZoneProposal {
	return &LenientPriceZoneProposal{
		Code:         l.Code,
		Label:        l.Label,
		MarginRate:   l.MarginRate,
		StoreID:      l.StoreID,
		ReorderPoint: l.ReorderPoint,
		Minimum:      l.Minimum,
		ListPrice:    l.ListPrice,
		Status:       l.Status,
	}
}

func (l *LenientPriceZoneProposal) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLenientPriceZoneProposal starts a lenient price zone proposal in status new.
func NewLenientPriceZoneProposal(code string, label string) *LenientPriceZoneProposal {
	return &LenientPriceZoneProposal{
		Code:         code,
		Label:        label,
		MarginRate:   0.0,
		StoreID:      "",
		ReorderPoint: 0,
		Minimum:      0.0,
		ListPrice:    0.0,
		Status:       LenientPriceZoneProposalStatusNew,
	}
}

// LenientPriceZoneProposalRule is a rule a lenient price zone proposal must pass. Check returns its problems,
// or none.
type LenientPriceZoneProposalRule interface {
	Check(item *LenientPriceZoneProposal) []string
}

type LenientPriceZoneProposalRequiredStoreIDRule struct {
	Message string
}

var _ LenientPriceZoneProposalRule = (*LenientPriceZoneProposalRequiredStoreIDRule)(nil)

func (l *LenientPriceZoneProposalRequiredStoreIDRule) Check(item *LenientPriceZoneProposal) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientPriceZoneProposalMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ LenientPriceZoneProposalRule = (*LenientPriceZoneProposalMarginRateRangeRule)(nil)

func (l *LenientPriceZoneProposalMarginRateRangeRule) Check(item *LenientPriceZoneProposal) []string {
	value := item.MarginRate
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LenientPriceZoneProposalListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ LenientPriceZoneProposalRule = (*LenientPriceZoneProposalListPriceRangeRule)(nil)

func (l *LenientPriceZoneProposalListPriceRangeRule) Check(item *LenientPriceZoneProposal) []string {
	value := item.ListPrice
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, l.Max))
	}
	return problems
}

type LenientPriceZoneProposalRequiredCodeRule struct {
	Message string
}

var _ LenientPriceZoneProposalRule = (*LenientPriceZoneProposalRequiredCodeRule)(nil)

func (l *LenientPriceZoneProposalRequiredCodeRule) Check(item *LenientPriceZoneProposal) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientPriceZoneProposalAllowedStoreIDRule struct {
	Allowed []string
}

var _ LenientPriceZoneProposalRule = (*LenientPriceZoneProposalAllowedStoreIDRule)(nil)

func (l *LenientPriceZoneProposalAllowedStoreIDRule) Check(item *LenientPriceZoneProposal) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.StoreID)) {
		return []string{fmt.Sprintf("store id %v is inconsistent", item.StoreID)}
	}
	return []string{}
}

type LenientPriceZoneProposalMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ LenientPriceZoneProposalRule = (*LenientPriceZoneProposalMinimumRangeRule)(nil)

func (l *LenientPriceZoneProposalMinimumRangeRule) Check(item *LenientPriceZoneProposal) []string {
	value := item.Minimum
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LenientPriceZoneProposalValidator runs every rule of a lenient price zone proposal.
type LenientPriceZoneProposalValidator struct {
	Rules []LenientPriceZoneProposalRule
}

func (l *LenientPriceZoneProposalValidator) Validate(item *LenientPriceZoneProposal) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (l *LenientPriceZoneProposalValidator) RequireValid(item *LenientPriceZoneProposal) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientPriceZoneProposalValidator) ValidateAll(items []*LenientPriceZoneProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientPriceZoneProposalValidator() *LenientPriceZoneProposalValidator {
	return &LenientPriceZoneProposalValidator{
		Rules: []LenientPriceZoneProposalRule{
			&LenientPriceZoneProposalRequiredStoreIDRule{Message: "lenient price zone proposal needs a value"},
			&LenientPriceZoneProposalMarginRateRangeRule{Min: 3.1, Max: 2210.5},
			&LenientPriceZoneProposalListPriceRangeRule{Min: 3.1, Max: 4717.6},
			&LenientPriceZoneProposalRequiredCodeRule{Message: "lenient price zone proposal needs this field"},
			&LenientPriceZoneProposalAllowedStoreIDRule{Allowed: []string{"capped"}},
			&LenientPriceZoneProposalMinimumRangeRule{Min: 3.4, Max: 3521.3},
		},
	}
}

func LenientPriceZoneProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func LenientPriceZoneProposalBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeLenientPriceZoneProposalCode puts a lenient price zone proposal code in its canonical LPZP- form.
func NormalizeLenientPriceZoneProposalCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LPZP-") {
		return clean
	}
	return fmt.Sprintf("LPZP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeLenientPriceZoneProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
