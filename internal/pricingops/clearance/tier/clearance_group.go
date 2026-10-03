package tier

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceGroupStatus where a clearance group is in its life cycle.
type ClearanceGroupStatus string

const (
	ClearanceGroupStatusCreated   ClearanceGroupStatus = "created"
	ClearanceGroupStatusValidated ClearanceGroupStatus = "validated"
	ClearanceGroupStatusPublished ClearanceGroupStatus = "published"
	ClearanceGroupStatusRetired   ClearanceGroupStatus = "retired"
)

// ClearanceGroup is one clearance group, with what the planners need to act on it.
type ClearanceGroup struct {
	Code       string
	Label      string
	CreatedAt  int
	Margin     float64
	Attributes map[string]string
	UnitPrice  float64
	Tags       []string
	GraceDays  int
	ListPrice  float64
	Locale     string
	PackSize   int
	Status     ClearanceGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceGroup) IsTerminal() bool {
	switch c.Status {
	case ClearanceGroupStatusRetired:
		return true
	}
	return false
}

func (c *ClearanceGroup) CanMoveTo(next ClearanceGroupStatus) bool {
	switch c.Status {
	case ClearanceGroupStatusCreated:
		switch next {
		case ClearanceGroupStatusValidated, ClearanceGroupStatusPublished:
			return true
		}
		return false
	case ClearanceGroupStatusValidated:
		switch next {
		case ClearanceGroupStatusPublished, ClearanceGroupStatusRetired:
			return true
		}
		return false
	case ClearanceGroupStatusPublished:
		return next == ClearanceGroupStatusRetired
	}
	return false
}

func (c *ClearanceGroup) MoveTo(next ClearanceGroupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance group %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *ClearanceGroup) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *ClearanceGroup) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *ClearanceGroup) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *ClearanceGroup) AdjustedExposure() float64 {
	return math.Round(float64(c.GraceDays)*c.ListPrice*100) / 100
}

func (c *ClearanceGroup) Copy() *ClearanceGroup {
	return &ClearanceGroup{
		Code:       c.Code,
		Label:      c.Label,
		CreatedAt:  c.CreatedAt,
		Margin:     c.Margin,
		Attributes: c.Attributes,
		UnitPrice:  c.UnitPrice,
		Tags:       c.Tags,
		GraceDays:  c.GraceDays,
		ListPrice:  c.ListPrice,
		Locale:     c.Locale,
		PackSize:   c.PackSize,
		Status:     c.Status,
	}
}

func (c *ClearanceGroup) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewClearanceGroup starts a clearance group in status created.
func NewClearanceGroup(code string, label string) *ClearanceGroup {
	return &ClearanceGroup{
		Code:       code,
		Label:      label,
		CreatedAt:  0,
		Margin:     0.0,
		Attributes: map[string]string{},
		UnitPrice:  0.0,
		Tags:       []string{},
		GraceDays:  0,
		ListPrice:  0.0,
		Locale:     "",
		PackSize:   0,
		Status:     ClearanceGroupStatusCreated,
	}
}

// ClearanceGroupRule is a rule a clearance group must pass. Check returns its problems, or none.
type ClearanceGroupRule interface {
	Check(item *ClearanceGroup) []string
}

type ClearanceGroupRequiredLabelRule struct {
	Message string
}

var _ ClearanceGroupRule = (*ClearanceGroupRequiredLabelRule)(nil)

func (c *ClearanceGroupRequiredLabelRule) Check(item *ClearanceGroup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceGroupCodeLengthRule struct {
	MaxLength int
}

var _ ClearanceGroupRule = (*ClearanceGroupCodeLengthRule)(nil)

func (c *ClearanceGroupCodeLengthRule) Check(item *ClearanceGroup) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceGroupLabelLengthRule struct {
	MaxLength int
}

var _ ClearanceGroupRule = (*ClearanceGroupLabelLengthRule)(nil)

func (c *ClearanceGroupLabelLengthRule) Check(item *ClearanceGroup) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClearanceGroupValidator runs every rule of a clearance group.
type ClearanceGroupValidator struct {
	Rules []ClearanceGroupRule
}

func (c *ClearanceGroupValidator) Validate(item *ClearanceGroup) []string {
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

func (c *ClearanceGroupValidator) RequireValid(item *ClearanceGroup) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceGroupValidator) ValidateAll(items []*ClearanceGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceGroupValidator() *ClearanceGroupValidator {
	return &ClearanceGroupValidator{
		Rules: []ClearanceGroupRule{
			&ClearanceGroupRequiredLabelRule{Message: "clearance group needs an entry"},
			&ClearanceGroupCodeLengthRule{MaxLength: 3600},
			&ClearanceGroupLabelLengthRule{MaxLength: 86400},
		},
	}
}

// ClearanceGroupReport totals of clearance groups by locale.
type ClearanceGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceGroupReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"locale", "count", "total", "share"})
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

func BuildClearanceGroupReport(title string, items []*ClearanceGroup, clockValue clock.Clock) *ClearanceGroupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &ClearanceGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ClearanceGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ClassifyClearanceGroup names the band a clearance group score falls in.
func ClassifyClearanceGroup(score float64) string {
	if score < 4.5 {
		return "high"
	}
	if score < 72.2 {
		return "low"
	}
	return "medium"
}
