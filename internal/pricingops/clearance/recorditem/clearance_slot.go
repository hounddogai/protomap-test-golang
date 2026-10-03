package recorditem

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

// ClearanceSlotStatus where a clearance slot is in its life cycle.
type ClearanceSlotStatus string

const (
	ClearanceSlotStatusNew     ClearanceSlotStatus = "new"
	ClearanceSlotStatusQueued  ClearanceSlotStatus = "queued"
	ClearanceSlotStatusRunning ClearanceSlotStatus = "running"
	ClearanceSlotStatusDone    ClearanceSlotStatus = "done"
	ClearanceSlotStatusFailed  ClearanceSlotStatus = "failed"
)

// ClearanceSlot is one clearance slot, with what the planners need to act on it.
type ClearanceSlot struct {
	Code     string
	Label    string
	Unit     string
	Revision int
	Title    string
	Tags     []string
	Checksum string
	PackSize int
	Status   ClearanceSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceSlot) IsTerminal() bool {
	switch c.Status {
	case ClearanceSlotStatusFailed:
		return true
	}
	return false
}

func (c *ClearanceSlot) CanMoveTo(next ClearanceSlotStatus) bool {
	switch c.Status {
	case ClearanceSlotStatusNew:
		switch next {
		case ClearanceSlotStatusRunning:
			return true
		}
		return false
	case ClearanceSlotStatusQueued:
		switch next {
		case ClearanceSlotStatusDone, ClearanceSlotStatusFailed:
			return true
		}
		return false
	case ClearanceSlotStatusRunning:
		switch next {
		case ClearanceSlotStatusFailed:
			return true
		}
		return false
	case ClearanceSlotStatusDone:
		return next == ClearanceSlotStatusFailed
	}
	return false
}

func (c *ClearanceSlot) MoveTo(next ClearanceSlotStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance slot %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Revision += 1
	return nil
}

func (c *ClearanceSlot) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *ClearanceSlot) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *ClearanceSlot) AdjustedExposure() float64 {
	return math.Round((float64(c.Revision)+float64(c.PackSize))*100) / 100
}

func (c *ClearanceSlot) Copy() *ClearanceSlot {
	return &ClearanceSlot{
		Code:     c.Code,
		Label:    c.Label,
		Unit:     c.Unit,
		Revision: c.Revision,
		Title:    c.Title,
		Tags:     c.Tags,
		Checksum: c.Checksum,
		PackSize: c.PackSize,
		Status:   c.Status,
	}
}

func (c *ClearanceSlot) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewClearanceSlot starts a clearance slot in status new.
func NewClearanceSlot(code string, label string) *ClearanceSlot {
	return &ClearanceSlot{
		Code:     code,
		Label:    label,
		Unit:     "",
		Revision: 0,
		Title:    "",
		Tags:     []string{},
		Checksum: "",
		PackSize: 0,
		Status:   ClearanceSlotStatusNew,
	}
}

// ClearanceSlotRule is a rule a clearance slot must pass. Check returns its problems, or none.
type ClearanceSlotRule interface {
	Check(item *ClearanceSlot) []string
}

type ClearanceSlotTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ ClearanceSlotRule = (*ClearanceSlotTagsLimitRule)(nil)

func (c *ClearanceSlotTagsLimitRule) Check(item *ClearanceSlot) []string {
	problems := []string{}
	if len(item.Tags) > c.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), c.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(c.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type ClearanceSlotRevisionRangeRule struct {
	Min int
	Max int
}

var _ ClearanceSlotRule = (*ClearanceSlotRevisionRangeRule)(nil)

func (c *ClearanceSlotRevisionRangeRule) Check(item *ClearanceSlot) []string {
	value := item.Revision
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClearanceSlotCodeLengthRule struct {
	MaxLength int
}

var _ ClearanceSlotRule = (*ClearanceSlotCodeLengthRule)(nil)

func (c *ClearanceSlotCodeLengthRule) Check(item *ClearanceSlot) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClearanceSlotValidator runs every rule of a clearance slot.
type ClearanceSlotValidator struct {
	Rules []ClearanceSlotRule
}

func (c *ClearanceSlotValidator) Validate(item *ClearanceSlot) []string {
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

func (c *ClearanceSlotValidator) RequireValid(item *ClearanceSlot) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceSlotValidator) ValidateAll(items []*ClearanceSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceSlotValidator() *ClearanceSlotValidator {
	return &ClearanceSlotValidator{
		Rules: []ClearanceSlotRule{
			&ClearanceSlotTagsLimitRule{MaxCount: 120, Banned: []string{}},
			&ClearanceSlotRevisionRangeRule{Min: 255, Max: 86400},
			&ClearanceSlotCodeLengthRule{MaxLength: 1000},
		},
	}
}

// ClearanceSlotReport totals of clearance slots by unit.
type ClearanceSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceSlotReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"unit", "count", "total", "share"})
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

func BuildClearanceSlotReport(title string, items []*ClearanceSlot, clockValue clock.Clock) *ClearanceSlotReport {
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
	return &ClearanceSlotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeClearanceSlot runs the default retry policy against a probe that succeeds late.
func ProbeClearanceSlot() int {
	policy := retry.DefaultPolicy("clearance-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyClearanceSlot names the band a clearance slot score falls in.
func ClassifyClearanceSlot(score float64) string {
	if score < 15.0 {
		return "watch"
	}
	if score < 38.4 {
		return "medium"
	}
	if score < 71.8 {
		return "elevated"
	}
	if score < 78.1 {
		return "critical"
	}
	return "ok"
}

func ClearanceSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// ClearanceSlotBudgetFit counts how many amounts fit in a budget of 3143.0, in order.
func ClearanceSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 3143.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
