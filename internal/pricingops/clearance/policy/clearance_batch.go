package policy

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceBatchStatus where a clearance batch is in its life cycle.
type ClearanceBatchStatus string

const (
	ClearanceBatchStatusDraft     ClearanceBatchStatus = "draft"
	ClearanceBatchStatusPending   ClearanceBatchStatus = "pending"
	ClearanceBatchStatusActive    ClearanceBatchStatus = "active"
	ClearanceBatchStatusSuspended ClearanceBatchStatus = "suspended"
	ClearanceBatchStatusClosed    ClearanceBatchStatus = "closed"
)

// ClearanceBatch is the record of a clearance batch and its current status.
type ClearanceBatch struct {
	Code     string
	Title    string
	Region   string
	Category string
	OwnerID  string
	Amount   float64
	Status   ClearanceBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceBatch) IsTerminal() bool {
	switch c.Status {
	case ClearanceBatchStatusClosed:
		return true
	}
	return false
}

func (c *ClearanceBatch) CanMoveTo(next ClearanceBatchStatus) bool {
	switch c.Status {
	case ClearanceBatchStatusDraft:
		switch next {
		case ClearanceBatchStatusClosed:
			return true
		}
		return false
	case ClearanceBatchStatusPending:
		return next == ClearanceBatchStatusActive || next == ClearanceBatchStatusSuspended
	case ClearanceBatchStatusActive:
		switch next {
		case ClearanceBatchStatusSuspended:
			return true
		}
		return false
	case ClearanceBatchStatusSuspended:
		return next == ClearanceBatchStatusClosed
	}
	return false
}

func (c *ClearanceBatch) MoveTo(next ClearanceBatchStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance batch %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceBatch) Label() string {
	return fmt.Sprintf("%v %v", "clearance batch", c.Code)
}

func (c *ClearanceBatch) MeasuredValue() float64 {
	return c.Amount
}

func (c *ClearanceBatch) Copy() *ClearanceBatch {
	return &ClearanceBatch{
		Code:     c.Code,
		Title:    c.Title,
		Region:   c.Region,
		Category: c.Category,
		OwnerID:  c.OwnerID,
		Amount:   c.Amount,
		Status:   c.Status,
	}
}

func (c *ClearanceBatch) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewClearanceBatch starts a clearance batch in status draft.
func NewClearanceBatch(code string, title string) *ClearanceBatch {
	return &ClearanceBatch{
		Code:     code,
		Title:    title,
		Region:   "",
		Category: "",
		OwnerID:  "",
		Amount:   0.0,
		Status:   ClearanceBatchStatusDraft,
	}
}

// ClearanceBatchRule is a rule a clearance batch must pass. Check returns its problems, or none.
type ClearanceBatchRule interface {
	Check(item *ClearanceBatch) []string
}

type ClearanceBatchRequiredTitleRule struct {
	Message string
}

var _ ClearanceBatchRule = (*ClearanceBatchRequiredTitleRule)(nil)

func (c *ClearanceBatchRequiredTitleRule) Check(item *ClearanceBatch) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceBatchRequiredCodeRule struct {
	Message string
}

var _ ClearanceBatchRule = (*ClearanceBatchRequiredCodeRule)(nil)

func (c *ClearanceBatchRequiredCodeRule) Check(item *ClearanceBatch) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceBatchAllowedOwnerIDRule struct {
	Allowed []string
}

var _ ClearanceBatchRule = (*ClearanceBatchAllowedOwnerIDRule)(nil)

func (c *ClearanceBatchAllowedOwnerIDRule) Check(item *ClearanceBatch) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.OwnerID)) {
		return []string{fmt.Sprintf("owner id %v is stale", item.OwnerID)}
	}
	return []string{}
}

type ClearanceBatchRegionLengthRule struct {
	MaxLength int
}

var _ ClearanceBatchRule = (*ClearanceBatchRegionLengthRule)(nil)

func (c *ClearanceBatchRegionLengthRule) Check(item *ClearanceBatch) []string {
	size := len(item.Region)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceBatchCodeLengthRule struct {
	MaxLength int
}

var _ ClearanceBatchRule = (*ClearanceBatchCodeLengthRule)(nil)

func (c *ClearanceBatchCodeLengthRule) Check(item *ClearanceBatch) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceBatchCategoryLengthRule struct {
	MaxLength int
}

var _ ClearanceBatchRule = (*ClearanceBatchCategoryLengthRule)(nil)

func (c *ClearanceBatchCategoryLengthRule) Check(item *ClearanceBatch) []string {
	size := len(item.Category)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClearanceBatchValidator runs every rule of a clearance batch.
type ClearanceBatchValidator struct {
	Rules []ClearanceBatchRule
}

func (c *ClearanceBatchValidator) Validate(item *ClearanceBatch) []string {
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

func (c *ClearanceBatchValidator) RequireValid(item *ClearanceBatch) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceBatchValidator) ValidateAll(items []*ClearanceBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceBatchValidator() *ClearanceBatchValidator {
	return &ClearanceBatchValidator{
		Rules: []ClearanceBatchRule{
			&ClearanceBatchRequiredTitleRule{Message: "clearance batch needs a value"},
			&ClearanceBatchRequiredCodeRule{Message: "clearance batch needs a value"},
			&ClearanceBatchAllowedOwnerIDRule{Allowed: []string{}},
			&ClearanceBatchRegionLengthRule{MaxLength: 80},
			&ClearanceBatchCodeLengthRule{MaxLength: 3600},
			&ClearanceBatchCategoryLengthRule{MaxLength: 3600},
		},
	}
}

// ClearanceBatchReport totals of clearance batches by region.
type ClearanceBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceBatchReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"region", "count", "total", "share"})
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

func BuildClearanceBatchReport(title string, items []*ClearanceBatch, clockValue clock.Clock) *ClearanceBatchReport {
	groups := collections.GroupBy(items, func(entry *ClearanceBatch) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClearanceBatch) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ClearanceBatchReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeClearanceBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ClearanceBatchWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.67
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeClearanceBatch runs the default retry policy against a probe that succeeds late.
func ProbeClearanceBatch() int {
	policyValue := retry.DefaultPolicy("clearance-batch")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ClearanceBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
