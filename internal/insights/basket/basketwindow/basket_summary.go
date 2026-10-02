package basketwindow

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

// BasketSummaryStatus where a basket summary is in its life cycle.
type BasketSummaryStatus string

const (
	BasketSummaryStatusRequested BasketSummaryStatus = "requested"
	BasketSummaryStatusGranted   BasketSummaryStatus = "granted"
	BasketSummaryStatusRevoked   BasketSummaryStatus = "revoked"
	BasketSummaryStatusExpired   BasketSummaryStatus = "expired"
)

// BasketSummary is the record of a basket summary and its current status.
type BasketSummary struct {
	Code       string
	Label      string
	Segment    string
	FloorValue float64
	Attempts   int
	ExpiresAt  int
	Threshold  float64
	Channel    string
	StoreID    string
	PromoCode  string
	Priority   int
	Status     BasketSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketSummary) IsTerminal() bool {
	switch b.Status {
	case BasketSummaryStatusExpired:
		return true
	}
	return false
}

func (b *BasketSummary) CanMoveTo(next BasketSummaryStatus) bool {
	switch b.Status {
	case BasketSummaryStatusRequested:
		switch next {
		case BasketSummaryStatusGranted:
			return true
		}
		return false
	case BasketSummaryStatusGranted:
		return next == BasketSummaryStatusRevoked
	case BasketSummaryStatusRevoked:
		return next == BasketSummaryStatusExpired
	}
	return false
}

func (b *BasketSummary) MoveTo(next BasketSummaryStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket summary %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (b *BasketSummary) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Label)
}

func (b *BasketSummary) EffectiveValue() float64 {
	return math.Round((float64(b.Priority)-b.Threshold)*100) / 100
}

func (b *BasketSummary) Copy() *BasketSummary {
	return &BasketSummary{
		Code:       b.Code,
		Label:      b.Label,
		Segment:    b.Segment,
		FloorValue: b.FloorValue,
		Attempts:   b.Attempts,
		ExpiresAt:  b.ExpiresAt,
		Threshold:  b.Threshold,
		Channel:    b.Channel,
		StoreID:    b.StoreID,
		PromoCode:  b.PromoCode,
		Priority:   b.Priority,
		Status:     b.Status,
	}
}

func (b *BasketSummary) GroupKey() string {
	return text.Normalize(b.Segment)
}

// NewBasketSummary starts a basket summary in status requested.
func NewBasketSummary(code string, label string) *BasketSummary {
	return &BasketSummary{
		Code:       code,
		Label:      label,
		Segment:    "",
		FloorValue: 0.0,
		Attempts:   0,
		ExpiresAt:  0,
		Threshold:  0.0,
		Channel:    "",
		StoreID:    "",
		PromoCode:  "",
		Priority:   0,
		Status:     BasketSummaryStatusRequested,
	}
}

// BasketSummaryRule is a rule a basket summary must pass. Check returns its problems, or none.
type BasketSummaryRule interface {
	Check(item *BasketSummary) []string
}

type BasketSummaryLabelLengthRule struct {
	MaxLength int
}

var _ BasketSummaryRule = (*BasketSummaryLabelLengthRule)(nil)

func (b *BasketSummaryLabelLengthRule) Check(item *BasketSummary) []string {
	size := len(item.Label)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketSummaryRequiredChannelRule struct {
	Message string
}

var _ BasketSummaryRule = (*BasketSummaryRequiredChannelRule)(nil)

func (b *BasketSummaryRequiredChannelRule) Check(item *BasketSummary) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketSummaryChannelLengthRule struct {
	MaxLength int
}

var _ BasketSummaryRule = (*BasketSummaryChannelLengthRule)(nil)

func (b *BasketSummaryChannelLengthRule) Check(item *BasketSummary) []string {
	size := len(item.Channel)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketSummaryAllowedSegmentRule struct {
	Allowed []string
}

var _ BasketSummaryRule = (*BasketSummaryAllowedSegmentRule)(nil)

func (b *BasketSummaryAllowedSegmentRule) Check(item *BasketSummary) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Segment)) {
		return []string{fmt.Sprintf("segment %v is not allowed", item.Segment)}
	}
	return []string{}
}

type BasketSummaryRequiredSegmentRule struct {
	Message string
}

var _ BasketSummaryRule = (*BasketSummaryRequiredSegmentRule)(nil)

func (b *BasketSummaryRequiredSegmentRule) Check(item *BasketSummary) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BasketSummaryValidator runs every rule of a basket summary.
type BasketSummaryValidator struct {
	Rules []BasketSummaryRule
}

func (b *BasketSummaryValidator) Validate(item *BasketSummary) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BasketSummaryValidator) RequireValid(item *BasketSummary) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketSummaryValidator) ValidateAll(items []*BasketSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketSummaryValidator() *BasketSummaryValidator {
	return &BasketSummaryValidator{
		Rules: []BasketSummaryRule{
			&BasketSummaryLabelLengthRule{MaxLength: 16},
			&BasketSummaryRequiredChannelRule{Message: "basket summary needs this field"},
			&BasketSummaryChannelLengthRule{MaxLength: 32},
			&BasketSummaryAllowedSegmentRule{Allowed: []string{}},
			&BasketSummaryRequiredSegmentRule{Message: "basket summary needs an entry"},
		},
	}
}

// BasketSummaryStep is one step of the basket summary calculation.
type BasketSummaryStep interface {
	Describe() string
	Adjust(item *BasketSummary, value float64) float64
}

type MinimumBasketSummaryAdjuster struct {
	Minimum float64
}

var _ BasketSummaryStep = (*MinimumBasketSummaryAdjuster)(nil)

func (m *MinimumBasketSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBasketSummaryAdjuster) Adjust(item *BasketSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SegmentBasketSummaryAdjuster struct {
	Factors map[string]float64
}

var _ BasketSummaryStep = (*SegmentBasketSummaryAdjuster)(nil)

func (s *SegmentBasketSummaryAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentBasketSummaryAdjuster) Adjust(item *BasketSummary, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentBasketSummaryAdjuster struct {
	Percent float64
}

var _ BasketSummaryStep = (*PercentBasketSummaryAdjuster)(nil)

func (p *PercentBasketSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBasketSummaryAdjuster) Adjust(item *BasketSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingBasketSummaryAdjuster struct {
	Step float64
}

var _ BasketSummaryStep = (*RoundingBasketSummaryAdjuster)(nil)

func (r *RoundingBasketSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketSummaryAdjuster) Adjust(item *BasketSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedBasketSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BasketSummaryStep = (*FlaggedBasketSummaryAdjuster)(nil)

func (f *FlaggedBasketSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBasketSummaryAdjuster) Adjust(item *BasketSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapBasketSummaryAdjuster struct {
	Cap float64
}

var _ BasketSummaryStep = (*CapBasketSummaryAdjuster)(nil)

func (c *CapBasketSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBasketSummaryAdjuster) Adjust(item *BasketSummary, value float64) float64 {
	return min(value, c.Cap)
}

// BasketSummaryEngine runs the basket summary steps in order and keeps a trace of each.
type BasketSummaryEngine struct {
	Steps   []BasketSummaryStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketSummaryEngine) Price(item *BasketSummary) float64 {
	current := item.EffectiveValue()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BasketSummaryEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketSummaryEngine) EvaluateAll(items []*BasketSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Price(item)
	}
	return results
}

func DefaultBasketSummaryEngine(flagsValue *flags.Registry) *BasketSummaryEngine {
	return &BasketSummaryEngine{
		Steps: []BasketSummaryStep{
			&MinimumBasketSummaryAdjuster{Minimum: 35.2},
			&SegmentBasketSummaryAdjuster{Factors: map[string]float64{"central": 1.32, "retail": 1.09}},
			&PercentBasketSummaryAdjuster{Percent: -2.8},
			&RoundingBasketSummaryAdjuster{Step: 0.5},
			&FlaggedBasketSummaryAdjuster{Flags: flagsValue, Flag: "basket-summary-global", Percent: -7.5},
			&CapBasketSummaryAdjuster{Cap: 21681.0},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 38783.7,
	}
}

// BasketSummaryReport totals of basket summaries by segment.
type BasketSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BasketSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BasketSummaryReport) Render() string {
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

func BuildBasketSummaryReport(title string, items []*BasketSummary, clockValue clock.Clock) *BasketSummaryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &BasketSummaryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func BasketSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.03
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// BasketSummaryBudgetFit counts how many amounts fit in a budget of 4018.0, in order.
func BasketSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 4018.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
