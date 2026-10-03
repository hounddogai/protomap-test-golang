// Package elasticityassignment holds the capped elasticity assignment records of pricingops's elasticity
// work, and the rules, stores, and calculations around them.
package elasticityassignment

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

// CappedElasticityAssignmentStatus where a capped elasticity assignment is in its life cycle.
type CappedElasticityAssignmentStatus string

const (
	CappedElasticityAssignmentStatusNew     CappedElasticityAssignmentStatus = "new"
	CappedElasticityAssignmentStatusQueued  CappedElasticityAssignmentStatus = "queued"
	CappedElasticityAssignmentStatusRunning CappedElasticityAssignmentStatus = "running"
	CappedElasticityAssignmentStatusDone    CappedElasticityAssignmentStatus = "done"
	CappedElasticityAssignmentStatusFailed  CappedElasticityAssignmentStatus = "failed"
)

// CappedElasticityAssignment is a capped elasticity assignment as the elasticity team keeps it.
type CappedElasticityAssignment struct {
	Code     string
	Name     string
	StoreID  string
	Revision int
	SKU      string
	StartsAt int
	Channel  string
	Minimum  float64
	Status   CappedElasticityAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedElasticityAssignment) IsTerminal() bool {
	switch c.Status {
	case CappedElasticityAssignmentStatusFailed:
		return true
	}
	return false
}

func (c *CappedElasticityAssignment) CanMoveTo(next CappedElasticityAssignmentStatus) bool {
	switch c.Status {
	case CappedElasticityAssignmentStatusNew:
		switch next {
		case CappedElasticityAssignmentStatusQueued, CappedElasticityAssignmentStatusDone:
			return true
		}
		return false
	case CappedElasticityAssignmentStatusQueued:
		return next == CappedElasticityAssignmentStatusRunning || next == CappedElasticityAssignmentStatusFailed
	case CappedElasticityAssignmentStatusRunning:
		return next == CappedElasticityAssignmentStatusDone || next == CappedElasticityAssignmentStatusFailed
	case CappedElasticityAssignmentStatusDone:
		switch next {
		case CappedElasticityAssignmentStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CappedElasticityAssignment) MoveTo(next CappedElasticityAssignmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped elasticity assignment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	c.Revision += 1
	return nil
}

func (c *CappedElasticityAssignment) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Name)
}

func (c *CappedElasticityAssignment) EffectiveLoad() float64 {
	return math.Round((float64(c.Revision)-c.Minimum)*100) / 100
}

func (c *CappedElasticityAssignment) Copy() *CappedElasticityAssignment {
	return &CappedElasticityAssignment{
		Code:     c.Code,
		Name:     c.Name,
		StoreID:  c.StoreID,
		Revision: c.Revision,
		SKU:      c.SKU,
		StartsAt: c.StartsAt,
		Channel:  c.Channel,
		Minimum:  c.Minimum,
		Status:   c.Status,
	}
}

func (c *CappedElasticityAssignment) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewCappedElasticityAssignment starts a capped elasticity assignment in status new.
func NewCappedElasticityAssignment(code string, name string) *CappedElasticityAssignment {
	return &CappedElasticityAssignment{
		Code:     code,
		Name:     name,
		StoreID:  "",
		Revision: 0,
		SKU:      "",
		StartsAt: 0,
		Channel:  "",
		Minimum:  0.0,
		Status:   CappedElasticityAssignmentStatusNew,
	}
}

// CappedElasticityAssignmentRule is a rule a capped elasticity assignment must pass. Check returns its
// problems, or none.
type CappedElasticityAssignmentRule interface {
	Check(item *CappedElasticityAssignment) []string
}

type CappedElasticityAssignmentRevisionRangeRule struct {
	Min int
	Max int
}

var _ CappedElasticityAssignmentRule = (*CappedElasticityAssignmentRevisionRangeRule)(nil)

func (c *CappedElasticityAssignmentRevisionRangeRule) Check(item *CappedElasticityAssignment) []string {
	value := item.Revision
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedElasticityAssignmentSKULengthRule struct {
	MaxLength int
}

var _ CappedElasticityAssignmentRule = (*CappedElasticityAssignmentSKULengthRule)(nil)

func (c *CappedElasticityAssignmentSKULengthRule) Check(item *CappedElasticityAssignment) []string {
	size := len(item.SKU)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedElasticityAssignmentAllowedCodeRule struct {
	Allowed []string
}

var _ CappedElasticityAssignmentRule = (*CappedElasticityAssignmentAllowedCodeRule)(nil)

func (c *CappedElasticityAssignmentAllowedCodeRule) Check(item *CappedElasticityAssignment) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type CappedElasticityAssignmentRequiredCodeRule struct {
	Message string
}

var _ CappedElasticityAssignmentRule = (*CappedElasticityAssignmentRequiredCodeRule)(nil)

func (c *CappedElasticityAssignmentRequiredCodeRule) Check(item *CappedElasticityAssignment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedElasticityAssignmentMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ CappedElasticityAssignmentRule = (*CappedElasticityAssignmentMinimumRangeRule)(nil)

func (c *CappedElasticityAssignmentMinimumRangeRule) Check(item *CappedElasticityAssignment) []string {
	value := item.Minimum
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, c.Max))
	}
	return problems
}

// CappedElasticityAssignmentValidator runs every rule of a capped elasticity assignment.
type CappedElasticityAssignmentValidator struct {
	Rules []CappedElasticityAssignmentRule
}

func (c *CappedElasticityAssignmentValidator) Validate(item *CappedElasticityAssignment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedElasticityAssignmentValidator) RequireValid(item *CappedElasticityAssignment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedElasticityAssignmentValidator) ValidateAll(items []*CappedElasticityAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedElasticityAssignmentValidator() *CappedElasticityAssignmentValidator {
	return &CappedElasticityAssignmentValidator{
		Rules: []CappedElasticityAssignmentRule{
			&CappedElasticityAssignmentRevisionRangeRule{Min: 64, Max: 1000},
			&CappedElasticityAssignmentSKULengthRule{MaxLength: 86400},
			&CappedElasticityAssignmentAllowedCodeRule{Allowed: []string{"adaptive", "rolling", "regional"}},
			&CappedElasticityAssignmentRequiredCodeRule{
				Message: "capped elasticity assignment needs this field",
			},
			&CappedElasticityAssignmentMinimumRangeRule{Min: 4.0, Max: 4802.2},
		},
	}
}

// CappedElasticityAssignmentAdjuster is one step of the capped elasticity assignment calculation.
type CappedElasticityAssignmentAdjuster interface {
	Describe() string
	Adjust(item *CappedElasticityAssignment, value float64) float64
}

type CappedElasticityAssignmentMinimumOffsetAdjuster struct {
	Weight float64
}

var _ CappedElasticityAssignmentAdjuster = (*CappedElasticityAssignmentMinimumOffsetAdjuster)(nil)

func (c *CappedElasticityAssignmentMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", c.Weight)
}

func (c *CappedElasticityAssignmentMinimumOffsetAdjuster) Adjust(item *CappedElasticityAssignment, value float64) float64 {
	return value + item.Minimum*c.Weight
}

type RoundingCappedElasticityAssignmentAdjuster struct {
	Step float64
}

var _ CappedElasticityAssignmentAdjuster = (*RoundingCappedElasticityAssignmentAdjuster)(nil)

func (r *RoundingCappedElasticityAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCappedElasticityAssignmentAdjuster) Adjust(item *CappedElasticityAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumCappedElasticityAssignmentAdjuster struct {
	Minimum float64
}

var _ CappedElasticityAssignmentAdjuster = (*MinimumCappedElasticityAssignmentAdjuster)(nil)

func (m *MinimumCappedElasticityAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedElasticityAssignmentAdjuster) Adjust(item *CappedElasticityAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapCappedElasticityAssignmentAdjuster struct {
	Cap float64
}

var _ CappedElasticityAssignmentAdjuster = (*CapCappedElasticityAssignmentAdjuster)(nil)

func (c *CapCappedElasticityAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedElasticityAssignmentAdjuster) Adjust(item *CappedElasticityAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type PercentCappedElasticityAssignmentAdjuster struct {
	Percent float64
}

var _ CappedElasticityAssignmentAdjuster = (*PercentCappedElasticityAssignmentAdjuster)(nil)

func (p *PercentCappedElasticityAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCappedElasticityAssignmentAdjuster) Adjust(item *CappedElasticityAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// CappedElasticityAssignmentEngine runs the capped elasticity assignment steps in order and keeps a trace of
// each.
type CappedElasticityAssignmentEngine struct {
	Steps   []CappedElasticityAssignmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedElasticityAssignmentEngine) Price(item *CappedElasticityAssignment) float64 {
	current := item.EffectiveLoad()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CappedElasticityAssignmentEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedElasticityAssignmentEngine) EvaluateAll(items []*CappedElasticityAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCappedElasticityAssignmentEngine() *CappedElasticityAssignmentEngine {
	return &CappedElasticityAssignmentEngine{
		Steps: []CappedElasticityAssignmentAdjuster{
			&CappedElasticityAssignmentMinimumOffsetAdjuster{Weight: 1.56},
			&RoundingCappedElasticityAssignmentAdjuster{Step: 0.5},
			&MinimumCappedElasticityAssignmentAdjuster{Minimum: 1.9},
			&CapCappedElasticityAssignmentAdjuster{Cap: 29897.0},
			&PercentCappedElasticityAssignmentAdjuster{Percent: -15.2},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 95924.4,
	}
}

// CappedElasticityAssignmentView how screens and exports show a capped elasticity assignment.
type CappedElasticityAssignmentView struct {
	Code        string
	Name        string
	StoreID     string
	Revision    string
	SKU         string
	StartsAt    string
	ChannelText string
	Minimum     string
	StatusLabel string
}

func ToCappedElasticityAssignmentView(item *CappedElasticityAssignment) *CappedElasticityAssignmentView {
	return &CappedElasticityAssignmentView{
		Code:        text.Truncate(item.Code, 120),
		Name:        text.Truncate(item.Name, 64),
		StoreID:     item.StoreID,
		Revision:    strconv.Itoa(item.Revision),
		SKU:         text.Truncate(item.SKU, 80),
		StartsAt:    strconv.Itoa(item.StartsAt),
		ChannelText: item.Channel,
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCappedElasticityAssignmentViews(items []*CappedElasticityAssignment) []*CappedElasticityAssignmentView {
	views := []*CappedElasticityAssignmentView{}
	for _, item := range items {
		views = append(views, ToCappedElasticityAssignmentView(item))
	}
	return views
}

func SumCappedElasticityAssignmentView(view *CappedElasticityAssignmentView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedRevision) + float64(parsedStartsAt) + parsedMinimum, nil
}

// CappedElasticityAssignmentReport totals of capped elasticity assignments by channel.
type CappedElasticityAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedElasticityAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedElasticityAssignmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"channel", "count", "total", "share"})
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

func BuildCappedElasticityAssignmentReport(title string, items []*CappedElasticityAssignment, clockValue clock.Clock) *CappedElasticityAssignmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &CappedElasticityAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CappedElasticityAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.09
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeCappedElasticityAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeCappedElasticityAssignmentCode puts a capped elasticity assignment code in its canonical CEA-
// form.
func NormalizeCappedElasticityAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CEA-") {
		return clean
	}
	return fmt.Sprintf("CEA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeCappedElasticityAssignment runs the default retry policy against a probe that succeeds late.
func ProbeCappedElasticityAssignment() int {
	policy := retry.DefaultPolicy("capped-elasticity-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
