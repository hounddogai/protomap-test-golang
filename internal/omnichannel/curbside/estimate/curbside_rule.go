package estimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CurbsideRuleStatus where a curbside rule is in its life cycle.
type CurbsideRuleStatus string

const (
	CurbsideRuleStatusPlanned    CurbsideRuleStatus = "planned"
	CurbsideRuleStatusScheduled  CurbsideRuleStatus = "scheduled"
	CurbsideRuleStatusInProgress CurbsideRuleStatus = "in_progress"
	CurbsideRuleStatusCompleted  CurbsideRuleStatus = "completed"
	CurbsideRuleStatusCancelled  CurbsideRuleStatus = "cancelled"
)

// CurbsideRule is a curbside rule. Its code is unique within a tenant.
type CurbsideRule struct {
	Code       string
	Label      string
	BasketSize int
	Timezone   string
	Channel    string
	ShelfCode  string
	Rate       float64
	Brand      string
	Summary    string
	StartsAt   int
	Status     CurbsideRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideRule) IsTerminal() bool {
	switch c.Status {
	case CurbsideRuleStatusCancelled:
		return true
	}
	return false
}

func (c *CurbsideRule) CanMoveTo(next CurbsideRuleStatus) bool {
	switch c.Status {
	case CurbsideRuleStatusPlanned:
		switch next {
		case CurbsideRuleStatusCancelled:
			return true
		}
		return false
	case CurbsideRuleStatusScheduled:
		return next == CurbsideRuleStatusInProgress || next == CurbsideRuleStatusCancelled
	case CurbsideRuleStatusInProgress:
		return next == CurbsideRuleStatusCancelled
	case CurbsideRuleStatusCompleted:
		switch next {
		case CurbsideRuleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CurbsideRule) MoveTo(next CurbsideRuleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside rule %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *CurbsideRule) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CurbsideRule) EffectiveLoad() float64 {
	return math.Round(float64(c.StartsAt)*float64(c.BasketSize)*100) / 100
}

func (c *CurbsideRule) Copy() *CurbsideRule {
	return &CurbsideRule{
		Code:       c.Code,
		Label:      c.Label,
		BasketSize: c.BasketSize,
		Timezone:   c.Timezone,
		Channel:    c.Channel,
		ShelfCode:  c.ShelfCode,
		Rate:       c.Rate,
		Brand:      c.Brand,
		Summary:    c.Summary,
		StartsAt:   c.StartsAt,
		Status:     c.Status,
	}
}

func (c *CurbsideRule) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewCurbsideRule starts a curbside rule in status planned.
func NewCurbsideRule(code string, label string) *CurbsideRule {
	return &CurbsideRule{
		Code:       code,
		Label:      label,
		BasketSize: 0,
		Timezone:   "",
		Channel:    "",
		ShelfCode:  "",
		Rate:       0.0,
		Brand:      "",
		Summary:    "",
		StartsAt:   0,
		Status:     CurbsideRuleStatusPlanned,
	}
}

// CurbsideRuleRule is a rule a curbside rule must pass. Check returns its problems, or none.
type CurbsideRuleRule interface {
	Check(item *CurbsideRule) []string
}

type CurbsideRuleRequiredChannelRule struct {
	Message string
}

var _ CurbsideRuleRule = (*CurbsideRuleRequiredChannelRule)(nil)

func (c *CurbsideRuleRequiredChannelRule) Check(item *CurbsideRule) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideRuleChannelLengthRule struct {
	MaxLength int
}

var _ CurbsideRuleRule = (*CurbsideRuleChannelLengthRule)(nil)

func (c *CurbsideRuleChannelLengthRule) Check(item *CurbsideRule) []string {
	size := len(item.Channel)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideRuleRequiredCodeRule struct {
	Message string
}

var _ CurbsideRuleRule = (*CurbsideRuleRequiredCodeRule)(nil)

func (c *CurbsideRuleRequiredCodeRule) Check(item *CurbsideRule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CurbsideRuleValidator runs every rule of a curbside rule.
type CurbsideRuleValidator struct {
	Rules []CurbsideRuleRule
}

func (c *CurbsideRuleValidator) Validate(item *CurbsideRule) []string {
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

func (c *CurbsideRuleValidator) RequireValid(item *CurbsideRule) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideRuleValidator) ValidateAll(items []*CurbsideRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideRuleValidator() *CurbsideRuleValidator {
	return &CurbsideRuleValidator{
		Rules: []CurbsideRuleRule{
			&CurbsideRuleRequiredChannelRule{Message: "curbside rule needs an entry"},
			&CurbsideRuleChannelLengthRule{MaxLength: 64},
			&CurbsideRuleRequiredCodeRule{Message: "curbside rule needs this field"},
		},
	}
}

// CurbsideRuleAdjuster is one step of the curbside rule calculation.
type CurbsideRuleAdjuster interface {
	Describe() string
	Adjust(item *CurbsideRule, value float64) float64
}

type RoundingCurbsideRuleAdjuster struct {
	Step float64
}

var _ CurbsideRuleAdjuster = (*RoundingCurbsideRuleAdjuster)(nil)

func (r *RoundingCurbsideRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCurbsideRuleAdjuster) Adjust(item *CurbsideRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentCurbsideRuleAdjuster struct {
	Percent float64
}

var _ CurbsideRuleAdjuster = (*PercentCurbsideRuleAdjuster)(nil)

func (p *PercentCurbsideRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCurbsideRuleAdjuster) Adjust(item *CurbsideRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ChannelCurbsideRuleAdjuster struct {
	Factors map[string]float64
}

var _ CurbsideRuleAdjuster = (*ChannelCurbsideRuleAdjuster)(nil)

func (c *ChannelCurbsideRuleAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelCurbsideRuleAdjuster) Adjust(item *CurbsideRule, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CurbsideRuleBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ CurbsideRuleAdjuster = (*CurbsideRuleBasketSizeOffsetAdjuster)(nil)

func (c *CurbsideRuleBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", c.Weight)
}

func (c *CurbsideRuleBasketSizeOffsetAdjuster) Adjust(item *CurbsideRule, value float64) float64 {
	return value + float64(item.BasketSize)*c.Weight
}

type CapCurbsideRuleAdjuster struct {
	Cap float64
}

var _ CurbsideRuleAdjuster = (*CapCurbsideRuleAdjuster)(nil)

func (c *CapCurbsideRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCurbsideRuleAdjuster) Adjust(item *CurbsideRule, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedCurbsideRuleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CurbsideRuleAdjuster = (*FlaggedCurbsideRuleAdjuster)(nil)

func (f *FlaggedCurbsideRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCurbsideRuleAdjuster) Adjust(item *CurbsideRule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CurbsideRuleEngine runs the curbside rule steps in order and keeps a trace of each.
type CurbsideRuleEngine struct {
	Steps   []CurbsideRuleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CurbsideRuleEngine) Price(item *CurbsideRule) float64 {
	current := item.EffectiveLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CurbsideRuleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CurbsideRuleEngine) EvaluateAll(items []*CurbsideRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCurbsideRuleEngine(flagsValue *flags.Registry) *CurbsideRuleEngine {
	return &CurbsideRuleEngine{
		Steps: []CurbsideRuleAdjuster{
			&RoundingCurbsideRuleAdjuster{Step: 5.0},
			&PercentCurbsideRuleAdjuster{Percent: 23.8},
			&ChannelCurbsideRuleAdjuster{Factors: map[string]float64{"online": 1.19, "south": 1.35}},
			&CurbsideRuleBasketSizeOffsetAdjuster{Weight: 0.35},
			&CapCurbsideRuleAdjuster{Cap: 32439.0},
			&FlaggedCurbsideRuleAdjuster{Flags: flagsValue, Flag: "curbside-rule-capped", Percent: 7.4},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 65361.4,
	}
}

// CurbsideRuleView how screens and exports show a curbside rule.
type CurbsideRuleView struct {
	CodeText     string
	Label        string
	BasketSize   string
	TimezoneText string
	ChannelText  string
	ShelfCode    string
	Rate         string
	BrandText    string
	Summary      string
	StartsAt     string
	StatusLabel  string
}

func ToCurbsideRuleView(item *CurbsideRule) *CurbsideRuleView {
	return &CurbsideRuleView{
		CodeText:     text.Truncate(item.Code, 64),
		Label:        text.Truncate(item.Label, 40),
		BasketSize:   strconv.Itoa(item.BasketSize),
		TimezoneText: item.Timezone,
		ChannelText:  text.Truncate(item.Channel, 80),
		ShelfCode:    text.Truncate(item.ShelfCode, 40),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		BrandText:    item.Brand,
		Summary:      item.Summary,
		StartsAt:     strconv.Itoa(item.StartsAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideRuleViews(items []*CurbsideRule) []*CurbsideRuleView {
	views := []*CurbsideRuleView{}
	for _, item := range items {
		views = append(views, ToCurbsideRuleView(item))
	}
	return views
}

func SumCurbsideRuleView(view *CurbsideRuleView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedBasketSize) + parsedRate + float64(parsedStartsAt), nil
}

// CurbsideRuleReport totals of curbside rules by channel.
type CurbsideRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CurbsideRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CurbsideRuleReport) Render() string {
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

func BuildCurbsideRuleReport(title string, items []*CurbsideRule, clockValue clock.Clock) *CurbsideRuleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &CurbsideRuleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeCurbsideRuleCode puts a curbside rule code in its canonical CR- form.
func NormalizeCurbsideRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CR-") {
		return clean
	}
	return fmt.Sprintf("CR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CurbsideRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeCurbsideRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CurbsideRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.79
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
