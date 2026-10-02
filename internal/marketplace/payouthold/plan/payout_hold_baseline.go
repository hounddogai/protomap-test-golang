package plan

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

// PayoutHoldBaselineStatus where a payout hold baseline is in its life cycle.
type PayoutHoldBaselineStatus string

const (
	PayoutHoldBaselineStatusRequested PayoutHoldBaselineStatus = "requested"
	PayoutHoldBaselineStatusGranted   PayoutHoldBaselineStatus = "granted"
	PayoutHoldBaselineStatusRevoked   PayoutHoldBaselineStatus = "revoked"
	PayoutHoldBaselineStatusExpired   PayoutHoldBaselineStatus = "expired"
)

// PayoutHoldBaseline is one payout hold baseline, with what the planners need to act on it.
type PayoutHoldBaseline struct {
	Code         string
	Title        string
	Locale       string
	DiscountRate float64
	Archived     bool
	CreatedAt    int
	Summary      string
	StartsAt     int
	Phone        string
	Label        string
	Segment      string
	Status       PayoutHoldBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldBaseline) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldBaselineStatusExpired:
		return true
	}
	return false
}

func (p *PayoutHoldBaseline) CanMoveTo(next PayoutHoldBaselineStatus) bool {
	switch p.Status {
	case PayoutHoldBaselineStatusRequested:
		return next == PayoutHoldBaselineStatusGranted || next == PayoutHoldBaselineStatusExpired
	case PayoutHoldBaselineStatusGranted:
		switch next {
		case PayoutHoldBaselineStatusExpired:
			return true
		}
		return false
	case PayoutHoldBaselineStatusRevoked:
		switch next {
		case PayoutHoldBaselineStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldBaseline) MoveTo(next PayoutHoldBaselineStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold baseline %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PayoutHoldBaseline) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Title)
}

func (p *PayoutHoldBaseline) ProjectedTotal() float64 {
	return math.Round((p.DiscountRate+float64(p.CreatedAt))*100) / 100
}

func (p *PayoutHoldBaseline) Copy() *PayoutHoldBaseline {
	return &PayoutHoldBaseline{
		Code:         p.Code,
		Title:        p.Title,
		Locale:       p.Locale,
		DiscountRate: p.DiscountRate,
		Archived:     p.Archived,
		CreatedAt:    p.CreatedAt,
		Summary:      p.Summary,
		StartsAt:     p.StartsAt,
		Phone:        p.Phone,
		Label:        p.Label,
		Segment:      p.Segment,
		Status:       p.Status,
	}
}

func (p *PayoutHoldBaseline) GroupKey() string {
	return text.Normalize(p.Locale)
}

// NewPayoutHoldBaseline starts a payout hold baseline in status requested.
func NewPayoutHoldBaseline(code string, title string) *PayoutHoldBaseline {
	return &PayoutHoldBaseline{
		Code:         code,
		Title:        title,
		Locale:       "",
		DiscountRate: 0.0,
		Archived:     false,
		CreatedAt:    0,
		Summary:      "",
		StartsAt:     0,
		Phone:        "",
		Label:        "",
		Segment:      "",
		Status:       PayoutHoldBaselineStatusRequested,
	}
}

// PayoutHoldBaselineRule is a rule a payout hold baseline must pass. Check returns its problems, or none.
type PayoutHoldBaselineRule interface {
	Check(item *PayoutHoldBaseline) []string
}

type PayoutHoldBaselineRequiredCodeRule struct {
	Message string
}

var _ PayoutHoldBaselineRule = (*PayoutHoldBaselineRequiredCodeRule)(nil)

func (p *PayoutHoldBaselineRequiredCodeRule) Check(item *PayoutHoldBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldBaselineRequiredLocaleRule struct {
	Message string
}

var _ PayoutHoldBaselineRule = (*PayoutHoldBaselineRequiredLocaleRule)(nil)

func (p *PayoutHoldBaselineRequiredLocaleRule) Check(item *PayoutHoldBaseline) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldBaselineTitleLengthRule struct {
	MaxLength int
}

var _ PayoutHoldBaselineRule = (*PayoutHoldBaselineTitleLengthRule)(nil)

func (p *PayoutHoldBaselineTitleLengthRule) Check(item *PayoutHoldBaseline) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldBaselineAllowedPhoneRule struct {
	Allowed []string
}

var _ PayoutHoldBaselineRule = (*PayoutHoldBaselineAllowedPhoneRule)(nil)

func (p *PayoutHoldBaselineAllowedPhoneRule) Check(item *PayoutHoldBaseline) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Phone)) {
		return []string{fmt.Sprintf("phone %v is not allowed", item.Phone)}
	}
	return []string{}
}

type PayoutHoldBaselineRequiredTitleRule struct {
	Message string
}

var _ PayoutHoldBaselineRule = (*PayoutHoldBaselineRequiredTitleRule)(nil)

func (p *PayoutHoldBaselineRequiredTitleRule) Check(item *PayoutHoldBaseline) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PayoutHoldBaselineValidator runs every rule of a payout hold baseline.
type PayoutHoldBaselineValidator struct {
	Rules []PayoutHoldBaselineRule
}

func (p *PayoutHoldBaselineValidator) Validate(item *PayoutHoldBaseline) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PayoutHoldBaselineValidator) RequireValid(item *PayoutHoldBaseline) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldBaselineValidator) ValidateAll(items []*PayoutHoldBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldBaselineValidator() *PayoutHoldBaselineValidator {
	return &PayoutHoldBaselineValidator{
		Rules: []PayoutHoldBaselineRule{
			&PayoutHoldBaselineRequiredCodeRule{Message: "payout hold baseline needs an entry"},
			&PayoutHoldBaselineRequiredLocaleRule{Message: "payout hold baseline needs this field"},
			&PayoutHoldBaselineTitleLengthRule{MaxLength: 3600},
			&PayoutHoldBaselineAllowedPhoneRule{Allowed: []string{}},
			&PayoutHoldBaselineRequiredTitleRule{Message: "payout hold baseline needs a value"},
		},
	}
}

// PayoutHoldBaselineStep is one step of the payout hold baseline calculation.
type PayoutHoldBaselineStep interface {
	Describe() string
	Adjust(item *PayoutHoldBaseline, value float64) float64
}

type PercentPayoutHoldBaselineAdjuster struct {
	Percent float64
}

var _ PayoutHoldBaselineStep = (*PercentPayoutHoldBaselineAdjuster)(nil)

func (p *PercentPayoutHoldBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPayoutHoldBaselineAdjuster) Adjust(item *PayoutHoldBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingPayoutHoldBaselineAdjuster struct {
	Step float64
}

var _ PayoutHoldBaselineStep = (*RoundingPayoutHoldBaselineAdjuster)(nil)

func (r *RoundingPayoutHoldBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPayoutHoldBaselineAdjuster) Adjust(item *PayoutHoldBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumPayoutHoldBaselineAdjuster struct {
	Minimum float64
}

var _ PayoutHoldBaselineStep = (*MinimumPayoutHoldBaselineAdjuster)(nil)

func (m *MinimumPayoutHoldBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPayoutHoldBaselineAdjuster) Adjust(item *PayoutHoldBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PayoutHoldBaselineStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ PayoutHoldBaselineStep = (*PayoutHoldBaselineStartsAtOffsetAdjuster)(nil)

func (p *PayoutHoldBaselineStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", p.Weight)
}

func (p *PayoutHoldBaselineStartsAtOffsetAdjuster) Adjust(item *PayoutHoldBaseline, value float64) float64 {
	return value + float64(item.StartsAt)*p.Weight
}

type TieredPayoutHoldBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PayoutHoldBaselineStep = (*TieredPayoutHoldBaselineAdjuster)(nil)

func (tphba *TieredPayoutHoldBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tphba.Bounds))
}

func (tphba *TieredPayoutHoldBaselineAdjuster) Adjust(item *PayoutHoldBaseline, value float64) float64 {
	for index := range len(tphba.Bounds) {
		if value <= tphba.Bounds[index] && index < len(tphba.Rates) {
			return value * tphba.Rates[index]
		}
	}
	return value
}

type LocalePayoutHoldBaselineAdjuster struct {
	Factors map[string]float64
}

var _ PayoutHoldBaselineStep = (*LocalePayoutHoldBaselineAdjuster)(nil)

func (l *LocalePayoutHoldBaselineAdjuster) Describe() string {
	return "by locale"
}

func (l *LocalePayoutHoldBaselineAdjuster) Adjust(item *PayoutHoldBaseline, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PayoutHoldBaselineEngine runs the payout hold baseline steps in order and keeps a trace of each.
type PayoutHoldBaselineEngine struct {
	Steps   []PayoutHoldBaselineStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PayoutHoldBaselineEngine) Compute(item *PayoutHoldBaseline) float64 {
	current := item.ProjectedTotal()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PayoutHoldBaselineEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PayoutHoldBaselineEngine) EvaluateAll(items []*PayoutHoldBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPayoutHoldBaselineEngine() *PayoutHoldBaselineEngine {
	return &PayoutHoldBaselineEngine{
		Steps: []PayoutHoldBaselineStep{
			&PercentPayoutHoldBaselineAdjuster{Percent: 23.1},
			&RoundingPayoutHoldBaselineAdjuster{Step: 0.05},
			&MinimumPayoutHoldBaselineAdjuster{Minimum: 26.1},
			&PayoutHoldBaselineStartsAtOffsetAdjuster{Weight: 0.19},
			&TieredPayoutHoldBaselineAdjuster{
				Bounds: []float64{1689.0, 4030.0, 7177.0},
				Rates:  []float64{0.9, 1.17, 0.95},
			},
			&LocalePayoutHoldBaselineAdjuster{Factors: map[string]float64{"online": 1.34}},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 71566.2,
	}
}

// PayoutHoldBaselineView how screens and exports show a payout hold baseline.
type PayoutHoldBaselineView struct {
	Code         string
	Title        string
	LocaleText   string
	DiscountRate string
	ArchivedText string
	CreatedAt    string
	Summary      string
	StartsAt     string
	Phone        string
	Label        string
	SegmentText  string
	StatusLabel  string
}

func ToPayoutHoldBaselineView(item *PayoutHoldBaseline) *PayoutHoldBaselineView {
	return &PayoutHoldBaselineView{
		Code:         item.Code,
		Title:        item.Title,
		LocaleText:   item.Locale,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		Summary:      item.Summary,
		StartsAt:     strconv.Itoa(item.StartsAt),
		Phone:        item.Phone,
		Label:        item.Label,
		SegmentText:  text.Truncate(item.Segment, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldBaselineViews(items []*PayoutHoldBaseline) []*PayoutHoldBaselineView {
	views := []*PayoutHoldBaselineView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldBaselineView(item))
	}
	return views
}

func SumPayoutHoldBaselineView(view *PayoutHoldBaselineView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedDiscountRate + float64(parsedCreatedAt) + float64(parsedStartsAt), nil
}

// PayoutHoldBaselineReport totals of payout hold baselines by locale.
type PayoutHoldBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldBaselineReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPayoutHoldBaselineReport(title string, items []*PayoutHoldBaseline, clockValue clock.Clock) *PayoutHoldBaselineReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &PayoutHoldBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergePayoutHoldBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyPayoutHoldBaseline names the band a payout hold baseline score falls in.
func ClassifyPayoutHoldBaseline(score float64) string {
	if score < 1.7 {
		return "medium"
	}
	if score < 25.3 {
		return "watch"
	}
	if score < 42.8 {
		return "ok"
	}
	if score < 87.4 {
		return "minimal"
	}
	return "low"
}

// ProbePayoutHoldBaseline runs the default retry policy against a probe that succeeds late.
func ProbePayoutHoldBaseline() int {
	policy := retry.DefaultPolicy("payout-hold-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizePayoutHoldBaselineCode puts a payout hold baseline code in its canonical PHB- form.
func NormalizePayoutHoldBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PHB-") {
		return clean
	}
	return fmt.Sprintf("PHB-%v", strings.ReplaceAll(clean, " ", "-"))
}
