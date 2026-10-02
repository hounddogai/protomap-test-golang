package allocationledger

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedAllocationTierStatus where a capped allocation tier is in its life cycle.
type CappedAllocationTierStatus string

const (
	CappedAllocationTierStatusPlanned    CappedAllocationTierStatus = "planned"
	CappedAllocationTierStatusScheduled  CappedAllocationTierStatus = "scheduled"
	CappedAllocationTierStatusInProgress CappedAllocationTierStatus = "in_progress"
	CappedAllocationTierStatusCompleted  CappedAllocationTierStatus = "completed"
	CappedAllocationTierStatusCancelled  CappedAllocationTierStatus = "cancelled"
)

// CappedAllocationTier is one capped allocation tier, with what the planners need to act on it.
type CappedAllocationTier struct {
	Code      string
	Label     string
	Threshold float64
	PackSize  int
	Pinned    bool
	Brand     string
	Phone     string
	Cost      float64
	Status    CappedAllocationTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedAllocationTier) IsTerminal() bool {
	switch c.Status {
	case CappedAllocationTierStatusCancelled:
		return true
	}
	return false
}

func (c *CappedAllocationTier) CanMoveTo(next CappedAllocationTierStatus) bool {
	switch c.Status {
	case CappedAllocationTierStatusPlanned:
		switch next {
		case CappedAllocationTierStatusScheduled:
			return true
		}
		return false
	case CappedAllocationTierStatusScheduled:
		switch next {
		case CappedAllocationTierStatusCompleted:
			return true
		}
		return false
	case CappedAllocationTierStatusInProgress:
		switch next {
		case CappedAllocationTierStatusCompleted, CappedAllocationTierStatusCancelled:
			return true
		}
		return false
	case CappedAllocationTierStatusCompleted:
		return next == CappedAllocationTierStatusCancelled
	}
	return false
}

func (c *CappedAllocationTier) MoveTo(next CappedAllocationTierStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped allocation tier %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedAllocationTier) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "capped allocation tier", c.Code)
}

func (c *CappedAllocationTier) ProjectedExposure() float64 {
	return math.Round((c.Cost+float64(c.PackSize))*100) / 100
}

func (c *CappedAllocationTier) Copy() *CappedAllocationTier {
	return &CappedAllocationTier{
		Code:      c.Code,
		Label:     c.Label,
		Threshold: c.Threshold,
		PackSize:  c.PackSize,
		Pinned:    c.Pinned,
		Brand:     c.Brand,
		Phone:     c.Phone,
		Cost:      c.Cost,
		Status:    c.Status,
	}
}

func (c *CappedAllocationTier) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCappedAllocationTier starts a capped allocation tier in status planned.
func NewCappedAllocationTier(code string, label string) *CappedAllocationTier {
	return &CappedAllocationTier{
		Code:      code,
		Label:     label,
		Threshold: 0.0,
		PackSize:  0,
		Pinned:    false,
		Brand:     "",
		Phone:     "",
		Cost:      0.0,
		Status:    CappedAllocationTierStatusPlanned,
	}
}

// CappedAllocationTierRule is a rule a capped allocation tier must pass. Check returns its problems, or none.
type CappedAllocationTierRule interface {
	Check(item *CappedAllocationTier) []string
}

type CappedAllocationTierBrandLengthRule struct {
	MaxLength int
}

var _ CappedAllocationTierRule = (*CappedAllocationTierBrandLengthRule)(nil)

func (c *CappedAllocationTierBrandLengthRule) Check(item *CappedAllocationTier) []string {
	size := len(item.Brand)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedAllocationTierRequiredLabelRule struct {
	Message string
}

var _ CappedAllocationTierRule = (*CappedAllocationTierRequiredLabelRule)(nil)

func (c *CappedAllocationTierRequiredLabelRule) Check(item *CappedAllocationTier) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedAllocationTierRequiredPhoneRule struct {
	Message string
}

var _ CappedAllocationTierRule = (*CappedAllocationTierRequiredPhoneRule)(nil)

func (c *CappedAllocationTierRequiredPhoneRule) Check(item *CappedAllocationTier) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CappedAllocationTierValidator runs every rule of a capped allocation tier.
type CappedAllocationTierValidator struct {
	Rules []CappedAllocationTierRule
}

func (c *CappedAllocationTierValidator) Validate(item *CappedAllocationTier) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CappedAllocationTierValidator) RequireValid(item *CappedAllocationTier) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedAllocationTierValidator) ValidateAll(items []*CappedAllocationTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedAllocationTierValidator() *CappedAllocationTierValidator {
	return &CappedAllocationTierValidator{
		Rules: []CappedAllocationTierRule{
			&CappedAllocationTierBrandLengthRule{MaxLength: 32},
			&CappedAllocationTierRequiredLabelRule{Message: "capped allocation tier needs a value"},
			&CappedAllocationTierRequiredPhoneRule{Message: "capped allocation tier needs an entry"},
		},
	}
}

// CappedAllocationTierReport totals of capped allocation tiers by label.
type CappedAllocationTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedAllocationTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedAllocationTierReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCappedAllocationTierReport(title string, items []*CappedAllocationTier, clockValue clock.Clock) *CappedAllocationTierReport {
	groups := collections.GroupBy(items, func(entry *CappedAllocationTier) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CappedAllocationTier) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &CappedAllocationTierReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CappedAllocationTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func CappedAllocationTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.62
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
