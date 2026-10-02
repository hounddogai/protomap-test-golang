// Package claim holds the planogram claim records of assortment's planogram work, and the rules, stores, and
// calculations around them.
package claim

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramClaimStatus where a planogram claim is in its life cycle.
type PlanogramClaimStatus string

const (
	PlanogramClaimStatusRequested PlanogramClaimStatus = "requested"
	PlanogramClaimStatusGranted   PlanogramClaimStatus = "granted"
	PlanogramClaimStatusRevoked   PlanogramClaimStatus = "revoked"
	PlanogramClaimStatusExpired   PlanogramClaimStatus = "expired"
)

// PlanogramClaim is a planogram claim as the planogram team keeps it.
type PlanogramClaim struct {
	Code         string
	Label        string
	LeadTimeDays int
	Segment      string
	Margin       float64
	Title        string
	Checksum     string
	Status       PlanogramClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramClaim) IsTerminal() bool {
	switch p.Status {
	case PlanogramClaimStatusExpired:
		return true
	}
	return false
}

func (p *PlanogramClaim) CanMoveTo(next PlanogramClaimStatus) bool {
	switch p.Status {
	case PlanogramClaimStatusRequested:
		return next == PlanogramClaimStatusGranted || next == PlanogramClaimStatusExpired
	case PlanogramClaimStatusGranted:
		switch next {
		case PlanogramClaimStatusRevoked:
			return true
		}
		return false
	case PlanogramClaimStatusRevoked:
		switch next {
		case PlanogramClaimStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PlanogramClaim) MoveTo(next PlanogramClaimStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram claim %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramClaim) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PlanogramClaim) NetLoad() float64 {
	return math.Round(p.Margin*float64(p.LeadTimeDays)*100) / 100
}

func (p *PlanogramClaim) Copy() *PlanogramClaim {
	return &PlanogramClaim{
		Code:         p.Code,
		Label:        p.Label,
		LeadTimeDays: p.LeadTimeDays,
		Segment:      p.Segment,
		Margin:       p.Margin,
		Title:        p.Title,
		Checksum:     p.Checksum,
		Status:       p.Status,
	}
}

func (p *PlanogramClaim) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPlanogramClaim starts a planogram claim in status requested.
func NewPlanogramClaim(code string, label string) *PlanogramClaim {
	return &PlanogramClaim{
		Code:         code,
		Label:        label,
		LeadTimeDays: 0,
		Segment:      "",
		Margin:       0.0,
		Title:        "",
		Checksum:     "",
		Status:       PlanogramClaimStatusRequested,
	}
}

// PlanogramClaimRule is a rule a planogram claim must pass. Check returns its problems, or none.
type PlanogramClaimRule interface {
	Check(item *PlanogramClaim) []string
}

type PlanogramClaimRequiredTitleRule struct {
	Message string
}

var _ PlanogramClaimRule = (*PlanogramClaimRequiredTitleRule)(nil)

func (p *PlanogramClaimRequiredTitleRule) Check(item *PlanogramClaim) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramClaimCodePrefixRule struct {
	Prefix string
}

var _ PlanogramClaimRule = (*PlanogramClaimCodePrefixRule)(nil)

func (p *PlanogramClaimCodePrefixRule) Check(item *PlanogramClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PlanogramClaimSegmentLengthRule struct {
	MaxLength int
}

var _ PlanogramClaimRule = (*PlanogramClaimSegmentLengthRule)(nil)

func (p *PlanogramClaimSegmentLengthRule) Check(item *PlanogramClaim) []string {
	size := len(item.Segment)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramClaimTitleLengthRule struct {
	MaxLength int
}

var _ PlanogramClaimRule = (*PlanogramClaimTitleLengthRule)(nil)

func (p *PlanogramClaimTitleLengthRule) Check(item *PlanogramClaim) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PlanogramClaimValidator runs every rule of a planogram claim.
type PlanogramClaimValidator struct {
	Rules []PlanogramClaimRule
}

func (p *PlanogramClaimValidator) Validate(item *PlanogramClaim) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PlanogramClaimValidator) RequireValid(item *PlanogramClaim) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramClaimValidator) ValidateAll(items []*PlanogramClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramClaimValidator() *PlanogramClaimValidator {
	return &PlanogramClaimValidator{
		Rules: []PlanogramClaimRule{
			&PlanogramClaimRequiredTitleRule{Message: "planogram claim needs this field"},
			&PlanogramClaimCodePrefixRule{Prefix: "ACM"},
			&PlanogramClaimSegmentLengthRule{MaxLength: 32},
			&PlanogramClaimTitleLengthRule{MaxLength: 32},
		},
	}
}

// PlanogramClaimFactor is one step of the planogram claim calculation.
type PlanogramClaimFactor interface {
	Describe() string
	Adjust(item *PlanogramClaim, value float64) float64
}

type RoundingPlanogramClaimAdjuster struct {
	Step float64
}

var _ PlanogramClaimFactor = (*RoundingPlanogramClaimAdjuster)(nil)

func (r *RoundingPlanogramClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPlanogramClaimAdjuster) Adjust(item *PlanogramClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedPlanogramClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PlanogramClaimFactor = (*FlaggedPlanogramClaimAdjuster)(nil)

func (f *FlaggedPlanogramClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPlanogramClaimAdjuster) Adjust(item *PlanogramClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumPlanogramClaimAdjuster struct {
	Minimum float64
}

var _ PlanogramClaimFactor = (*MinimumPlanogramClaimAdjuster)(nil)

func (m *MinimumPlanogramClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPlanogramClaimAdjuster) Adjust(item *PlanogramClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PlanogramClaimMarginOffsetAdjuster struct {
	Weight float64
}

var _ PlanogramClaimFactor = (*PlanogramClaimMarginOffsetAdjuster)(nil)

func (p *PlanogramClaimMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", p.Weight)
}

func (p *PlanogramClaimMarginOffsetAdjuster) Adjust(item *PlanogramClaim, value float64) float64 {
	return value + item.Margin*p.Weight
}

type SegmentPlanogramClaimAdjuster struct {
	Factors map[string]float64
}

var _ PlanogramClaimFactor = (*SegmentPlanogramClaimAdjuster)(nil)

func (s *SegmentPlanogramClaimAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentPlanogramClaimAdjuster) Adjust(item *PlanogramClaim, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PlanogramClaimEngine runs the planogram claim steps in order and keeps a trace of each.
type PlanogramClaimEngine struct {
	Steps   []PlanogramClaimFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramClaimEngine) Compute(item *PlanogramClaim) float64 {
	current := item.NetLoad()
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

func (p *PlanogramClaimEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramClaimEngine) EvaluateAll(items []*PlanogramClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPlanogramClaimEngine(flagsValue *flags.Registry) *PlanogramClaimEngine {
	return &PlanogramClaimEngine{
		Steps: []PlanogramClaimFactor{
			&RoundingPlanogramClaimAdjuster{Step: 5.0},
			&FlaggedPlanogramClaimAdjuster{Flags: flagsValue, Flag: "planogram-claim-rolling", Percent: 2.1},
			&MinimumPlanogramClaimAdjuster{Minimum: 29.8},
			&PlanogramClaimMarginOffsetAdjuster{Weight: 1.39},
			&SegmentPlanogramClaimAdjuster{Factors: map[string]float64{"south": 0.98}},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 69720.7,
	}
}

// PlanogramClaimView how screens and exports show a planogram claim.
type PlanogramClaimView struct {
	Code         string
	Label        string
	LeadTimeDays string
	Segment      string
	Margin       string
	TitleText    string
	ChecksumText string
	StatusLabel  string
}

func ToPlanogramClaimView(item *PlanogramClaim) *PlanogramClaimView {
	return &PlanogramClaimView{
		Code:         text.Truncate(item.Code, 64),
		Label:        text.Truncate(item.Label, 120),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Segment:      text.Truncate(item.Segment, 40),
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		TitleText:    item.Title,
		ChecksumText: item.Checksum,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramClaimViews(items []*PlanogramClaim) []*PlanogramClaimView {
	views := []*PlanogramClaimView{}
	for _, item := range items {
		views = append(views, ToPlanogramClaimView(item))
	}
	return views
}

func SumPlanogramClaimView(view *PlanogramClaimView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return float64(parsedLeadTimeDays) + parsedMargin, nil
}

// PlanogramClaimReport totals of planogram claims by segment.
type PlanogramClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PlanogramClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PlanogramClaimReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"segment", "count", "total", "share"})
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

func BuildPlanogramClaimReport(title string, items []*PlanogramClaim, clockValue clock.Clock) *PlanogramClaimReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &PlanogramClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func PlanogramClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizePlanogramClaimCode puts a planogram claim code in its canonical PC- form.
func NormalizePlanogramClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PC-") {
		return clean
	}
	return fmt.Sprintf("PC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbePlanogramClaim runs the default retry policy against a probe that succeeds late.
func ProbePlanogramClaim() int {
	policy := retry.DefaultPolicy("planogram-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
