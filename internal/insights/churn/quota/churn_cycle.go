package quota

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

// ChurnCycleStatus where a churn cycle is in its life cycle.
type ChurnCycleStatus string

const (
	ChurnCycleStatusRequested ChurnCycleStatus = "requested"
	ChurnCycleStatusGranted   ChurnCycleStatus = "granted"
	ChurnCycleStatusRevoked   ChurnCycleStatus = "revoked"
	ChurnCycleStatusExpired   ChurnCycleStatus = "expired"
)

// ChurnCycle is the record of a churn cycle and its current status.
type ChurnCycle struct {
	Code         string
	Name         string
	Phone        string
	Unit         string
	DiscountRate float64
	SKU          string
	Archived     bool
	ListPrice    float64
	Status       ChurnCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnCycle) IsTerminal() bool {
	switch c.Status {
	case ChurnCycleStatusExpired:
		return true
	}
	return false
}

func (c *ChurnCycle) CanMoveTo(next ChurnCycleStatus) bool {
	switch c.Status {
	case ChurnCycleStatusRequested:
		switch next {
		case ChurnCycleStatusExpired:
			return true
		}
		return false
	case ChurnCycleStatusGranted:
		switch next {
		case ChurnCycleStatusExpired:
			return true
		}
		return false
	case ChurnCycleStatusRevoked:
		return next == ChurnCycleStatusExpired
	}
	return false
}

func (c *ChurnCycle) MoveTo(next ChurnCycleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn cycle %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChurnCycle) Label() string {
	return fmt.Sprintf("%v %v", "churn cycle", c.Code)
}

func (c *ChurnCycle) WeightedTotal() float64 {
	return math.Round((c.ListPrice+c.DiscountRate)*100) / 100
}

func (c *ChurnCycle) Copy() *ChurnCycle {
	return &ChurnCycle{
		Code:         c.Code,
		Name:         c.Name,
		Phone:        c.Phone,
		Unit:         c.Unit,
		DiscountRate: c.DiscountRate,
		SKU:          c.SKU,
		Archived:     c.Archived,
		ListPrice:    c.ListPrice,
		Status:       c.Status,
	}
}

func (c *ChurnCycle) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewChurnCycle starts a churn cycle in status requested.
func NewChurnCycle(code string, name string) *ChurnCycle {
	return &ChurnCycle{
		Code:         code,
		Name:         name,
		Phone:        "",
		Unit:         "",
		DiscountRate: 0.0,
		SKU:          "",
		Archived:     false,
		ListPrice:    0.0,
		Status:       ChurnCycleStatusRequested,
	}
}

// ChurnCycleRule is a rule a churn cycle must pass. Check returns its problems, or none.
type ChurnCycleRule interface {
	Check(item *ChurnCycle) []string
}

type ChurnCycleDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ ChurnCycleRule = (*ChurnCycleDiscountRateRangeRule)(nil)

func (c *ChurnCycleDiscountRateRangeRule) Check(item *ChurnCycle) []string {
	value := item.DiscountRate
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ChurnCycleAllowedCodeRule struct {
	Allowed []string
}

var _ ChurnCycleRule = (*ChurnCycleAllowedCodeRule)(nil)

func (c *ChurnCycleAllowedCodeRule) Check(item *ChurnCycle) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

type ChurnCycleRequiredNameRule struct {
	Message string
}

var _ ChurnCycleRule = (*ChurnCycleRequiredNameRule)(nil)

func (c *ChurnCycleRequiredNameRule) Check(item *ChurnCycle) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnCycleRequiredPhoneRule struct {
	Message string
}

var _ ChurnCycleRule = (*ChurnCycleRequiredPhoneRule)(nil)

func (c *ChurnCycleRequiredPhoneRule) Check(item *ChurnCycle) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChurnCycleValidator runs every rule of a churn cycle.
type ChurnCycleValidator struct {
	Rules []ChurnCycleRule
}

func (c *ChurnCycleValidator) Validate(item *ChurnCycle) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChurnCycleValidator) RequireValid(item *ChurnCycle) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnCycleValidator) ValidateAll(items []*ChurnCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnCycleValidator() *ChurnCycleValidator {
	return &ChurnCycleValidator{
		Rules: []ChurnCycleRule{
			&ChurnCycleDiscountRateRangeRule{Min: 8.4, Max: 4008.7},
			&ChurnCycleAllowedCodeRule{Allowed: []string{"manual", "manual"}},
			&ChurnCycleRequiredNameRule{Message: "churn cycle needs an entry"},
			&ChurnCycleRequiredPhoneRule{Message: "churn cycle needs an entry"},
		},
	}
}

// ChurnCycleFactor is one step of the churn cycle calculation.
type ChurnCycleFactor interface {
	Describe() string
	Adjust(item *ChurnCycle, value float64) float64
}

type UnitChurnCycleAdjuster struct {
	Factors map[string]float64
}

var _ ChurnCycleFactor = (*UnitChurnCycleAdjuster)(nil)

func (u *UnitChurnCycleAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitChurnCycleAdjuster) Adjust(item *ChurnCycle, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentChurnCycleAdjuster struct {
	Percent float64
}

var _ ChurnCycleFactor = (*PercentChurnCycleAdjuster)(nil)

func (p *PercentChurnCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChurnCycleAdjuster) Adjust(item *ChurnCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ChurnCycleDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ ChurnCycleFactor = (*ChurnCycleDiscountRateOffsetAdjuster)(nil)

func (c *ChurnCycleDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", c.Weight)
}

func (c *ChurnCycleDiscountRateOffsetAdjuster) Adjust(item *ChurnCycle, value float64) float64 {
	return value + item.DiscountRate*c.Weight
}

type CapChurnCycleAdjuster struct {
	Cap float64
}

var _ ChurnCycleFactor = (*CapChurnCycleAdjuster)(nil)

func (c *CapChurnCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChurnCycleAdjuster) Adjust(item *ChurnCycle, value float64) float64 {
	return min(value, c.Cap)
}

// ChurnCycleEngine runs the churn cycle steps in order and keeps a trace of each.
type ChurnCycleEngine struct {
	Steps   []ChurnCycleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnCycleEngine) Run(item *ChurnCycle) float64 {
	current := item.WeightedTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChurnCycleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnCycleEngine) EvaluateAll(items []*ChurnCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultChurnCycleEngine() *ChurnCycleEngine {
	return &ChurnCycleEngine{
		Steps: []ChurnCycleFactor{
			&UnitChurnCycleAdjuster{Factors: map[string]float64{"north": 0.76, "east": 0.75, "online": 1.29}},
			&PercentChurnCycleAdjuster{Percent: 24.5},
			&ChurnCycleDiscountRateOffsetAdjuster{Weight: 1.54},
			&CapChurnCycleAdjuster{Cap: 33090.0},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 99643.5,
	}
}

// ChurnCycleView how screens and exports show a churn cycle.
type ChurnCycleView struct {
	CodeText     string
	Name         string
	PhoneText    string
	Unit         string
	DiscountRate string
	SKUText      string
	Archived     string
	ListPrice    string
	StatusLabel  string
}

func ToChurnCycleView(item *ChurnCycle) *ChurnCycleView {
	return &ChurnCycleView{
		CodeText:     item.Code,
		Name:         text.Truncate(item.Name, 40),
		PhoneText:    item.Phone,
		Unit:         item.Unit,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		SKUText:      item.SKU,
		Archived:     fmt.Sprintf("%v", item.Archived),
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToChurnCycleViews(items []*ChurnCycle) []*ChurnCycleView {
	views := []*ChurnCycleView{}
	for _, item := range items {
		views = append(views, ToChurnCycleView(item))
	}
	return views
}

func SumChurnCycleView(view *ChurnCycleView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedDiscountRate + parsedListPrice, nil
}

// ChurnCycleReport totals of churn cycles by unit.
type ChurnCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChurnCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChurnCycleReport) Render() string {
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

func BuildChurnCycleReport(title string, items []*ChurnCycle, clockValue clock.Clock) *ChurnCycleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &ChurnCycleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ChurnCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeChurnCycle runs the default retry policy against a probe that succeeds late.
func ProbeChurnCycle() int {
	policy := retry.DefaultPolicy("churn-cycle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ChurnCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func MergeChurnCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
