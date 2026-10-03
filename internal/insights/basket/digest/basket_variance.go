package digest

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketVarianceStatus where a basket variance is in its life cycle.
type BasketVarianceStatus string

const (
	BasketVarianceStatusDraft     BasketVarianceStatus = "draft"
	BasketVarianceStatusPending   BasketVarianceStatus = "pending"
	BasketVarianceStatusActive    BasketVarianceStatus = "active"
	BasketVarianceStatusSuspended BasketVarianceStatus = "suspended"
	BasketVarianceStatusClosed    BasketVarianceStatus = "closed"
)

// BasketVariance is one basket variance, with what the planners need to act on it.
type BasketVariance struct {
	Code      string
	Label     string
	Capacity  int
	PromoCode string
	Threshold float64
	Name      string
	Priority  int
	Segment   string
	EndsAt    int
	Region    string
	Source    string
	Status    BasketVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketVariance) IsTerminal() bool {
	switch b.Status {
	case BasketVarianceStatusClosed:
		return true
	}
	return false
}

func (b *BasketVariance) CanMoveTo(next BasketVarianceStatus) bool {
	switch b.Status {
	case BasketVarianceStatusDraft:
		return next == BasketVarianceStatusSuspended
	case BasketVarianceStatusPending:
		return next == BasketVarianceStatusActive || next == BasketVarianceStatusClosed
	case BasketVarianceStatusActive:
		switch next {
		case BasketVarianceStatusSuspended, BasketVarianceStatusClosed:
			return true
		}
		return false
	case BasketVarianceStatusSuspended:
		return next == BasketVarianceStatusClosed
	}
	return false
}

func (b *BasketVariance) MoveTo(next BasketVarianceStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket variance %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.EndsAt = int(time.Now().Unix())
	return nil
}

func (b *BasketVariance) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Label)
}

func (b *BasketVariance) WeightedTotal() float64 {
	return math.Round((b.Threshold+float64(b.EndsAt))*100) / 100
}

func (b *BasketVariance) Copy() *BasketVariance {
	return &BasketVariance{
		Code:      b.Code,
		Label:     b.Label,
		Capacity:  b.Capacity,
		PromoCode: b.PromoCode,
		Threshold: b.Threshold,
		Name:      b.Name,
		Priority:  b.Priority,
		Segment:   b.Segment,
		EndsAt:    b.EndsAt,
		Region:    b.Region,
		Source:    b.Source,
		Status:    b.Status,
	}
}

func (b *BasketVariance) GroupKey() string {
	return text.Normalize(b.Segment)
}

// NewBasketVariance starts a basket variance in status draft.
func NewBasketVariance(code string, label string) *BasketVariance {
	return &BasketVariance{
		Code:      code,
		Label:     label,
		Capacity:  0,
		PromoCode: "",
		Threshold: 0.0,
		Name:      "",
		Priority:  0,
		Segment:   "",
		EndsAt:    0,
		Region:    "",
		Source:    "",
		Status:    BasketVarianceStatusDraft,
	}
}

// BasketVarianceRule is a rule a basket variance must pass. Check returns its problems, or none.
type BasketVarianceRule interface {
	Check(item *BasketVariance) []string
}

type BasketVarianceAllowedNameRule struct {
	Allowed []string
}

var _ BasketVarianceRule = (*BasketVarianceAllowedNameRule)(nil)

func (b *BasketVarianceAllowedNameRule) Check(item *BasketVariance) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is above maximum", item.Name)}
	}
	return []string{}
}

type BasketVarianceCodeLengthRule struct {
	MaxLength int
}

var _ BasketVarianceRule = (*BasketVarianceCodeLengthRule)(nil)

func (b *BasketVarianceCodeLengthRule) Check(item *BasketVariance) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketVariancePromoCodeLengthRule struct {
	MaxLength int
}

var _ BasketVarianceRule = (*BasketVariancePromoCodeLengthRule)(nil)

func (b *BasketVariancePromoCodeLengthRule) Check(item *BasketVariance) []string {
	size := len(item.PromoCode)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BasketVarianceValidator runs every rule of a basket variance.
type BasketVarianceValidator struct {
	Rules []BasketVarianceRule
}

func (b *BasketVarianceValidator) Validate(item *BasketVariance) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BasketVarianceValidator) RequireValid(item *BasketVariance) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketVarianceValidator) ValidateAll(items []*BasketVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketVarianceValidator() *BasketVarianceValidator {
	return &BasketVarianceValidator{
		Rules: []BasketVarianceRule{
			&BasketVarianceAllowedNameRule{Allowed: []string{"tiered", "seasonal"}},
			&BasketVarianceCodeLengthRule{MaxLength: 86400},
			&BasketVariancePromoCodeLengthRule{MaxLength: 16},
		},
	}
}

// BasketVarianceReport totals of basket variances by segment.
type BasketVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BasketVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BasketVarianceReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBasketVarianceReport(title string, items []*BasketVariance, clockValue clock.Clock) *BasketVarianceReport {
	groups := collections.GroupBy(items, func(entry *BasketVariance) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BasketVariance) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &BasketVarianceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeBasketVariance runs the default retry policy against a probe that succeeds late.
func ProbeBasketVariance() int {
	policy := retry.DefaultPolicy("basket-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// BasketVarianceBudgetFit counts how many amounts fit in a budget of 60765.0, in order.
func BasketVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60765.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeBasketVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
