package summary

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalScorecardProposalStatus where a regional scorecard proposal is in its life cycle.
type RegionalScorecardProposalStatus string

const (
	RegionalScorecardProposalStatusCreated   RegionalScorecardProposalStatus = "created"
	RegionalScorecardProposalStatusValidated RegionalScorecardProposalStatus = "validated"
	RegionalScorecardProposalStatusPublished RegionalScorecardProposalStatus = "published"
	RegionalScorecardProposalStatusRetired   RegionalScorecardProposalStatus = "retired"
)

// RegionalScorecardProposal is the record of a regional scorecard proposal and its current status.
type RegionalScorecardProposal struct {
	Code      string
	Label     string
	Rate      float64
	Visible   bool
	Cost      float64
	Tags      []string
	Sequence  int
	Brand     string
	Active    bool
	ExpiresAt int
	Status    RegionalScorecardProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalScorecardProposal) IsTerminal() bool {
	switch r.Status {
	case RegionalScorecardProposalStatusRetired:
		return true
	}
	return false
}

func (r *RegionalScorecardProposal) CanMoveTo(next RegionalScorecardProposalStatus) bool {
	switch r.Status {
	case RegionalScorecardProposalStatusCreated:
		return next == RegionalScorecardProposalStatusValidated || next == RegionalScorecardProposalStatusPublished
	case RegionalScorecardProposalStatusValidated:
		switch next {
		case RegionalScorecardProposalStatusPublished:
			return true
		}
		return false
	case RegionalScorecardProposalStatusPublished:
		return next == RegionalScorecardProposalStatusRetired
	}
	return false
}

func (r *RegionalScorecardProposal) MoveTo(next RegionalScorecardProposalStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional scorecard proposal %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalScorecardProposal) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "regional scorecard proposal", r.Code)
}

func (r *RegionalScorecardProposal) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RegionalScorecardProposal) WeightedTotal() float64 {
	return math.Round((float64(r.Sequence)+float64(r.ExpiresAt))*100) / 100
}

func (r *RegionalScorecardProposal) Copy() *RegionalScorecardProposal {
	return &RegionalScorecardProposal{
		Code:      r.Code,
		Label:     r.Label,
		Rate:      r.Rate,
		Visible:   r.Visible,
		Cost:      r.Cost,
		Tags:      r.Tags,
		Sequence:  r.Sequence,
		Brand:     r.Brand,
		Active:    r.Active,
		ExpiresAt: r.ExpiresAt,
		Status:    r.Status,
	}
}

func (r *RegionalScorecardProposal) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalScorecardProposal starts a regional scorecard proposal in status created.
func NewRegionalScorecardProposal(code string, label string) *RegionalScorecardProposal {
	return &RegionalScorecardProposal{
		Code:      code,
		Label:     label,
		Rate:      0.0,
		Visible:   false,
		Cost:      0.0,
		Tags:      []string{},
		Sequence:  0,
		Brand:     "",
		Active:    false,
		ExpiresAt: 0,
		Status:    RegionalScorecardProposalStatusCreated,
	}
}

// RegionalScorecardProposalRule is a rule a regional scorecard proposal must pass. Check returns its
// problems, or none.
type RegionalScorecardProposalRule interface {
	Check(item *RegionalScorecardProposal) []string
}

type RegionalScorecardProposalLabelLengthRule struct {
	MaxLength int
}

var _ RegionalScorecardProposalRule = (*RegionalScorecardProposalLabelLengthRule)(nil)

func (r *RegionalScorecardProposalLabelLengthRule) Check(item *RegionalScorecardProposal) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalScorecardProposalRequiredBrandRule struct {
	Message string
}

var _ RegionalScorecardProposalRule = (*RegionalScorecardProposalRequiredBrandRule)(nil)

func (r *RegionalScorecardProposalRequiredBrandRule) Check(item *RegionalScorecardProposal) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalScorecardProposalBrandLengthRule struct {
	MaxLength int
}

var _ RegionalScorecardProposalRule = (*RegionalScorecardProposalBrandLengthRule)(nil)

func (r *RegionalScorecardProposalBrandLengthRule) Check(item *RegionalScorecardProposal) []string {
	size := len(item.Brand)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalScorecardProposalSequenceRangeRule struct {
	Min int
	Max int
}

var _ RegionalScorecardProposalRule = (*RegionalScorecardProposalSequenceRangeRule)(nil)

func (r *RegionalScorecardProposalSequenceRangeRule) Check(item *RegionalScorecardProposal) []string {
	value := item.Sequence
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalScorecardProposalRequiredLabelRule struct {
	Message string
}

var _ RegionalScorecardProposalRule = (*RegionalScorecardProposalRequiredLabelRule)(nil)

func (r *RegionalScorecardProposalRequiredLabelRule) Check(item *RegionalScorecardProposal) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalScorecardProposalCodePrefixRule struct {
	Prefix string
}

var _ RegionalScorecardProposalRule = (*RegionalScorecardProposalCodePrefixRule)(nil)

func (r *RegionalScorecardProposalCodePrefixRule) Check(item *RegionalScorecardProposal) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RegionalScorecardProposalValidator runs every rule of a regional scorecard proposal.
type RegionalScorecardProposalValidator struct {
	Rules []RegionalScorecardProposalRule
}

func (r *RegionalScorecardProposalValidator) Validate(item *RegionalScorecardProposal) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalScorecardProposalValidator) RequireValid(item *RegionalScorecardProposal) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalScorecardProposalValidator) ValidateAll(items []*RegionalScorecardProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalScorecardProposalValidator() *RegionalScorecardProposalValidator {
	return &RegionalScorecardProposalValidator{
		Rules: []RegionalScorecardProposalRule{
			&RegionalScorecardProposalLabelLengthRule{MaxLength: 255},
			&RegionalScorecardProposalRequiredBrandRule{Message: "regional scorecard proposal needs an entry"},
			&RegionalScorecardProposalBrandLengthRule{MaxLength: 32},
			&RegionalScorecardProposalSequenceRangeRule{Min: 80, Max: 3600},
			&RegionalScorecardProposalRequiredLabelRule{Message: "regional scorecard proposal needs a value"},
			&RegionalScorecardProposalCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// RegionalScorecardProposalFactor is one step of the regional scorecard proposal calculation.
type RegionalScorecardProposalFactor interface {
	Describe() string
	Adjust(item *RegionalScorecardProposal, value float64) float64
}

type RoundingRegionalScorecardProposalAdjuster struct {
	Step float64
}

var _ RegionalScorecardProposalFactor = (*RoundingRegionalScorecardProposalAdjuster)(nil)

func (r *RoundingRegionalScorecardProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalScorecardProposalAdjuster) Adjust(item *RegionalScorecardProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentRegionalScorecardProposalAdjuster struct {
	Percent float64
}

var _ RegionalScorecardProposalFactor = (*PercentRegionalScorecardProposalAdjuster)(nil)

func (p *PercentRegionalScorecardProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalScorecardProposalAdjuster) Adjust(item *RegionalScorecardProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedRegionalScorecardProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalScorecardProposalFactor = (*FlaggedRegionalScorecardProposalAdjuster)(nil)

func (f *FlaggedRegionalScorecardProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalScorecardProposalAdjuster) Adjust(item *RegionalScorecardProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredRegionalScorecardProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalScorecardProposalFactor = (*TieredRegionalScorecardProposalAdjuster)(nil)

func (trspa *TieredRegionalScorecardProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trspa.Bounds))
}

func (trspa *TieredRegionalScorecardProposalAdjuster) Adjust(item *RegionalScorecardProposal, value float64) float64 {
	for index := range len(trspa.Bounds) {
		if value <= trspa.Bounds[index] && index < len(trspa.Rates) {
			return value * trspa.Rates[index]
		}
	}
	return value
}

type CapRegionalScorecardProposalAdjuster struct {
	Cap float64
}

var _ RegionalScorecardProposalFactor = (*CapRegionalScorecardProposalAdjuster)(nil)

func (c *CapRegionalScorecardProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalScorecardProposalAdjuster) Adjust(item *RegionalScorecardProposal, value float64) float64 {
	return min(value, c.Cap)
}

// RegionalScorecardProposalEngine runs the regional scorecard proposal steps in order and keeps a trace of
// each.
type RegionalScorecardProposalEngine struct {
	Steps   []RegionalScorecardProposalFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalScorecardProposalEngine) Run(item *RegionalScorecardProposal) float64 {
	current := item.WeightedTotal()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RegionalScorecardProposalEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalScorecardProposalEngine) EvaluateAll(items []*RegionalScorecardProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRegionalScorecardProposalEngine(flagsValue *flags.Registry) *RegionalScorecardProposalEngine {
	return &RegionalScorecardProposalEngine{
		Steps: []RegionalScorecardProposalFactor{
			&RoundingRegionalScorecardProposalAdjuster{Step: 1.0},
			&PercentRegionalScorecardProposalAdjuster{Percent: 23.5},
			&FlaggedRegionalScorecardProposalAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-scorecard-proposal-fallback",
				Percent: -0.7,
			},
			&TieredRegionalScorecardProposalAdjuster{
				Bounds: []float64{2849.0, 2954.0, 4106.0},
				Rates:  []float64{0.94, 0.87, 0.84},
			},
			&CapRegionalScorecardProposalAdjuster{Cap: 7768.0},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 42954.7,
	}
}

// RegionalScorecardProposalView how screens and exports show a regional scorecard proposal.
type RegionalScorecardProposalView struct {
	Code        string
	LabelText   string
	RateText    string
	Visible     string
	CostText    string
	Sequence    string
	Brand       string
	ActiveText  string
	ExpiresAt   string
	StatusLabel string
}

func ToRegionalScorecardProposalView(item *RegionalScorecardProposal) *RegionalScorecardProposalView {
	return &RegionalScorecardProposalView{
		Code:        item.Code,
		LabelText:   text.Truncate(item.Label, 40),
		RateText:    strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Visible:     fmt.Sprintf("%v", item.Visible),
		CostText:    strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Sequence:    strconv.Itoa(item.Sequence),
		Brand:       text.Truncate(item.Brand, 40),
		ActiveText:  fmt.Sprintf("%v", item.Active),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalScorecardProposalViews(items []*RegionalScorecardProposal) []*RegionalScorecardProposalView {
	views := []*RegionalScorecardProposalView{}
	for _, item := range items {
		views = append(views, ToRegionalScorecardProposalView(item))
	}
	return views
}

func SumRegionalScorecardProposalView(view *RegionalScorecardProposalView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return parsedRate + parsedCost + float64(parsedSequence), nil
}

// RegionalScorecardProposalReport totals of regional scorecard proposals by label.
type RegionalScorecardProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalScorecardProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalScorecardProposalReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRegionalScorecardProposalReport(title string, items []*RegionalScorecardProposal, clockValue clock.Clock) *RegionalScorecardProposalReport {
	groups := collections.GroupBy(items, func(entry *RegionalScorecardProposal) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RegionalScorecardProposal) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &RegionalScorecardProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func RegionalScorecardProposalBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeRegionalScorecardProposal runs the default retry policy against a probe that succeeds late.
func ProbeRegionalScorecardProposal() int {
	policy := retry.DefaultPolicy("regional-scorecard-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// RegionalScorecardProposalBudgetFit counts how many amounts fit in a budget of 76051.0, in order.
func RegionalScorecardProposalBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 76051.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyRegionalScorecardProposal names the band a regional scorecard proposal score falls in.
func ClassifyRegionalScorecardProposal(score float64) string {
	if score < 22.5 {
		return "ok"
	}
	if score < 33.1 {
		return "minimal"
	}
	if score < 82.0 {
		return "elevated"
	}
	return "watch"
}
