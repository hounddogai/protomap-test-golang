package variance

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

// CurbsideCheckpointStatus where a curbside checkpoint is in its life cycle.
type CurbsideCheckpointStatus string

const (
	CurbsideCheckpointStatusNew     CurbsideCheckpointStatus = "new"
	CurbsideCheckpointStatusQueued  CurbsideCheckpointStatus = "queued"
	CurbsideCheckpointStatusRunning CurbsideCheckpointStatus = "running"
	CurbsideCheckpointStatusDone    CurbsideCheckpointStatus = "done"
	CurbsideCheckpointStatusFailed  CurbsideCheckpointStatus = "failed"
)

// CurbsideCheckpoint is a curbside checkpoint. Its code is unique within a tenant.
type CurbsideCheckpoint struct {
	Code         string
	Label        string
	Active       bool
	Amount       float64
	Ratio        float64
	Weight       float64
	DiscountRate float64
	Status       CurbsideCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideCheckpoint) IsTerminal() bool {
	switch c.Status {
	case CurbsideCheckpointStatusFailed:
		return true
	}
	return false
}

func (c *CurbsideCheckpoint) CanMoveTo(next CurbsideCheckpointStatus) bool {
	switch c.Status {
	case CurbsideCheckpointStatusNew:
		switch next {
		case CurbsideCheckpointStatusFailed:
			return true
		}
		return false
	case CurbsideCheckpointStatusQueued:
		return next == CurbsideCheckpointStatusFailed
	case CurbsideCheckpointStatusRunning:
		return next == CurbsideCheckpointStatusDone
	case CurbsideCheckpointStatusDone:
		switch next {
		case CurbsideCheckpointStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CurbsideCheckpoint) MoveTo(next CurbsideCheckpointStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside checkpoint %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CurbsideCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CurbsideCheckpoint) AdjustedValue() float64 {
	return math.Round((c.Amount+c.Ratio)*100) / 100
}

func (c *CurbsideCheckpoint) Copy() *CurbsideCheckpoint {
	return &CurbsideCheckpoint{
		Code:         c.Code,
		Label:        c.Label,
		Active:       c.Active,
		Amount:       c.Amount,
		Ratio:        c.Ratio,
		Weight:       c.Weight,
		DiscountRate: c.DiscountRate,
		Status:       c.Status,
	}
}

func (c *CurbsideCheckpoint) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCurbsideCheckpoint starts a curbside checkpoint in status new.
func NewCurbsideCheckpoint(code string, label string) *CurbsideCheckpoint {
	return &CurbsideCheckpoint{
		Code:         code,
		Label:        label,
		Active:       false,
		Amount:       0.0,
		Ratio:        0.0,
		Weight:       0.0,
		DiscountRate: 0.0,
		Status:       CurbsideCheckpointStatusNew,
	}
}

// CurbsideCheckpointRule is a rule a curbside checkpoint must pass. Check returns its problems, or none.
type CurbsideCheckpointRule interface {
	Check(item *CurbsideCheckpoint) []string
}

type CurbsideCheckpointAllowedCodeRule struct {
	Allowed []string
}

var _ CurbsideCheckpointRule = (*CurbsideCheckpointAllowedCodeRule)(nil)

func (c *CurbsideCheckpointAllowedCodeRule) Check(item *CurbsideCheckpoint) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

type CurbsideCheckpointCodePrefixRule struct {
	Prefix string
}

var _ CurbsideCheckpointRule = (*CurbsideCheckpointCodePrefixRule)(nil)

func (c *CurbsideCheckpointCodePrefixRule) Check(item *CurbsideCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CurbsideCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ CurbsideCheckpointRule = (*CurbsideCheckpointCodeLengthRule)(nil)

func (c *CurbsideCheckpointCodeLengthRule) Check(item *CurbsideCheckpoint) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideCheckpointLabelLengthRule struct {
	MaxLength int
}

var _ CurbsideCheckpointRule = (*CurbsideCheckpointLabelLengthRule)(nil)

func (c *CurbsideCheckpointLabelLengthRule) Check(item *CurbsideCheckpoint) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideCheckpointActiveGuardRule struct {
	Limit float64
}

var _ CurbsideCheckpointRule = (*CurbsideCheckpointActiveGuardRule)(nil)

func (c *CurbsideCheckpointActiveGuardRule) Check(item *CurbsideCheckpoint) []string {
	if item.Active && item.Amount > c.Limit {
		return []string{fmt.Sprintf("amount %v exceeds %v while active", item.Amount, c.Limit)}
	}
	return []string{}
}

// CurbsideCheckpointValidator runs every rule of a curbside checkpoint.
type CurbsideCheckpointValidator struct {
	Rules []CurbsideCheckpointRule
}

func (c *CurbsideCheckpointValidator) Validate(item *CurbsideCheckpoint) []string {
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

func (c *CurbsideCheckpointValidator) RequireValid(item *CurbsideCheckpoint) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideCheckpointValidator) ValidateAll(items []*CurbsideCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideCheckpointValidator() *CurbsideCheckpointValidator {
	return &CurbsideCheckpointValidator{
		Rules: []CurbsideCheckpointRule{
			&CurbsideCheckpointAllowedCodeRule{Allowed: []string{"adaptive"}},
			&CurbsideCheckpointCodePrefixRule{Prefix: "X"},
			&CurbsideCheckpointCodeLengthRule{MaxLength: 80},
			&CurbsideCheckpointLabelLengthRule{MaxLength: 255},
			&CurbsideCheckpointActiveGuardRule{Limit: 2.3},
		},
	}
}

// CurbsideCheckpointFactor is one step of the curbside checkpoint calculation.
type CurbsideCheckpointFactor interface {
	Describe() string
	Adjust(item *CurbsideCheckpoint, value float64) float64
}

type LabelCurbsideCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ CurbsideCheckpointFactor = (*LabelCurbsideCheckpointAdjuster)(nil)

func (l *LabelCurbsideCheckpointAdjuster) Describe() string {
	return "by label"
}

func (l *LabelCurbsideCheckpointAdjuster) Adjust(item *CurbsideCheckpoint, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredCurbsideCheckpointAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CurbsideCheckpointFactor = (*TieredCurbsideCheckpointAdjuster)(nil)

func (tcca *TieredCurbsideCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcca.Bounds))
}

func (tcca *TieredCurbsideCheckpointAdjuster) Adjust(item *CurbsideCheckpoint, value float64) float64 {
	for index := range len(tcca.Bounds) {
		if value <= tcca.Bounds[index] && index < len(tcca.Rates) {
			return value * tcca.Rates[index]
		}
	}
	return value
}

type CapCurbsideCheckpointAdjuster struct {
	Cap float64
}

var _ CurbsideCheckpointFactor = (*CapCurbsideCheckpointAdjuster)(nil)

func (c *CapCurbsideCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCurbsideCheckpointAdjuster) Adjust(item *CurbsideCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

// CurbsideCheckpointEngine runs the curbside checkpoint steps in order and keeps a trace of each.
type CurbsideCheckpointEngine struct {
	Steps   []CurbsideCheckpointFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CurbsideCheckpointEngine) Compute(item *CurbsideCheckpoint) float64 {
	current := item.AdjustedValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CurbsideCheckpointEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CurbsideCheckpointEngine) EvaluateAll(items []*CurbsideCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCurbsideCheckpointEngine() *CurbsideCheckpointEngine {
	return &CurbsideCheckpointEngine{
		Steps: []CurbsideCheckpointFactor{
			&LabelCurbsideCheckpointAdjuster{Factors: map[string]float64{"north": 1.19, "retail": 0.87}},
			&TieredCurbsideCheckpointAdjuster{
				Bounds: []float64{4188.0, 5583.0, 7491.0, 9519.0},
				Rates:  []float64{0.84, 0.99, 1.06, 1.15},
			},
			&CapCurbsideCheckpointAdjuster{Cap: 32405.0},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 55991.7,
	}
}

// CurbsideCheckpointReport totals of curbside checkpoints by label.
type CurbsideCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CurbsideCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CurbsideCheckpointReport) Render() string {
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

func BuildCurbsideCheckpointReport(title string, items []*CurbsideCheckpoint, clockValue clock.Clock) *CurbsideCheckpointReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &CurbsideCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CurbsideCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.32
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeCurbsideCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeCurbsideCheckpoint() int {
	policy := retry.DefaultPolicy("curbside-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CurbsideCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
