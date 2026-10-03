package score

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalDisputeMilestoneStatus where a regional dispute milestone is in its life cycle.
type RegionalDisputeMilestoneStatus string

const (
	RegionalDisputeMilestoneStatusCreated   RegionalDisputeMilestoneStatus = "created"
	RegionalDisputeMilestoneStatusValidated RegionalDisputeMilestoneStatus = "validated"
	RegionalDisputeMilestoneStatusPublished RegionalDisputeMilestoneStatus = "published"
	RegionalDisputeMilestoneStatusRetired   RegionalDisputeMilestoneStatus = "retired"
)

// RegionalDisputeMilestone is a regional dispute milestone. Its code is unique within a tenant.
type RegionalDisputeMilestone struct {
	Code        string
	Name        string
	Description string
	StartsAt    int
	Minimum     float64
	ExpiresAt   int
	Country     string
	Approved    bool
	Maximum     float64
	Currency    string
	Status      RegionalDisputeMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalDisputeMilestone) IsTerminal() bool {
	switch r.Status {
	case RegionalDisputeMilestoneStatusRetired:
		return true
	}
	return false
}

func (r *RegionalDisputeMilestone) CanMoveTo(next RegionalDisputeMilestoneStatus) bool {
	switch r.Status {
	case RegionalDisputeMilestoneStatusCreated:
		switch next {
		case RegionalDisputeMilestoneStatusPublished, RegionalDisputeMilestoneStatusRetired:
			return true
		}
		return false
	case RegionalDisputeMilestoneStatusValidated:
		return next == RegionalDisputeMilestoneStatusRetired
	case RegionalDisputeMilestoneStatusPublished:
		switch next {
		case RegionalDisputeMilestoneStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalDisputeMilestone) MoveTo(next RegionalDisputeMilestoneStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional dispute milestone %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.StartsAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalDisputeMilestone) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *RegionalDisputeMilestone) AdjustedValue() float64 {
	return math.Round(r.Maximum*float64(r.StartsAt)*100) / 100
}

func (r *RegionalDisputeMilestone) Copy() *RegionalDisputeMilestone {
	return &RegionalDisputeMilestone{
		Code:        r.Code,
		Name:        r.Name,
		Description: r.Description,
		StartsAt:    r.StartsAt,
		Minimum:     r.Minimum,
		ExpiresAt:   r.ExpiresAt,
		Country:     r.Country,
		Approved:    r.Approved,
		Maximum:     r.Maximum,
		Currency:    r.Currency,
		Status:      r.Status,
	}
}

func (r *RegionalDisputeMilestone) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewRegionalDisputeMilestone starts a regional dispute milestone in status created.
func NewRegionalDisputeMilestone(code string, name string) *RegionalDisputeMilestone {
	return &RegionalDisputeMilestone{
		Code:        code,
		Name:        name,
		Description: "",
		StartsAt:    0,
		Minimum:     0.0,
		ExpiresAt:   0,
		Country:     "",
		Approved:    false,
		Maximum:     0.0,
		Currency:    "",
		Status:      RegionalDisputeMilestoneStatusCreated,
	}
}

// RegionalDisputeMilestoneRule is a rule a regional dispute milestone must pass. Check returns its problems,
// or none.
type RegionalDisputeMilestoneRule interface {
	Check(item *RegionalDisputeMilestone) []string
}

type RegionalDisputeMilestoneDescriptionLengthRule struct {
	MaxLength int
}

var _ RegionalDisputeMilestoneRule = (*RegionalDisputeMilestoneDescriptionLengthRule)(nil)

func (r *RegionalDisputeMilestoneDescriptionLengthRule) Check(item *RegionalDisputeMilestone) []string {
	size := len(item.Description)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalDisputeMilestoneMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalDisputeMilestoneRule = (*RegionalDisputeMilestoneMaximumRangeRule)(nil)

func (r *RegionalDisputeMilestoneMaximumRangeRule) Check(item *RegionalDisputeMilestone) []string {
	value := item.Maximum
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalDisputeMilestoneMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalDisputeMilestoneRule = (*RegionalDisputeMilestoneMinimumRangeRule)(nil)

func (r *RegionalDisputeMilestoneMinimumRangeRule) Check(item *RegionalDisputeMilestone) []string {
	value := item.Minimum
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RegionalDisputeMilestoneValidator runs every rule of a regional dispute milestone.
type RegionalDisputeMilestoneValidator struct {
	Rules []RegionalDisputeMilestoneRule
}

func (r *RegionalDisputeMilestoneValidator) Validate(item *RegionalDisputeMilestone) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RegionalDisputeMilestoneValidator) RequireValid(item *RegionalDisputeMilestone) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalDisputeMilestoneValidator) ValidateAll(items []*RegionalDisputeMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalDisputeMilestoneValidator() *RegionalDisputeMilestoneValidator {
	return &RegionalDisputeMilestoneValidator{
		Rules: []RegionalDisputeMilestoneRule{
			&RegionalDisputeMilestoneDescriptionLengthRule{MaxLength: 64},
			&RegionalDisputeMilestoneMaximumRangeRule{Min: 4.1, Max: 376.8},
			&RegionalDisputeMilestoneMinimumRangeRule{Min: 3.3, Max: 3455.3},
		},
	}
}

// RegionalDisputeMilestoneModifier is one step of the regional dispute milestone calculation.
type RegionalDisputeMilestoneModifier interface {
	Describe() string
	Adjust(item *RegionalDisputeMilestone, value float64) float64
}

type PercentRegionalDisputeMilestoneAdjuster struct {
	Percent float64
}

var _ RegionalDisputeMilestoneModifier = (*PercentRegionalDisputeMilestoneAdjuster)(nil)

func (p *PercentRegionalDisputeMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalDisputeMilestoneAdjuster) Adjust(item *RegionalDisputeMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingRegionalDisputeMilestoneAdjuster struct {
	Step float64
}

var _ RegionalDisputeMilestoneModifier = (*RoundingRegionalDisputeMilestoneAdjuster)(nil)

func (r *RoundingRegionalDisputeMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalDisputeMilestoneAdjuster) Adjust(item *RegionalDisputeMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapRegionalDisputeMilestoneAdjuster struct {
	Cap float64
}

var _ RegionalDisputeMilestoneModifier = (*CapRegionalDisputeMilestoneAdjuster)(nil)

func (c *CapRegionalDisputeMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalDisputeMilestoneAdjuster) Adjust(item *RegionalDisputeMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type TieredRegionalDisputeMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalDisputeMilestoneModifier = (*TieredRegionalDisputeMilestoneAdjuster)(nil)

func (trdma *TieredRegionalDisputeMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trdma.Bounds))
}

func (trdma *TieredRegionalDisputeMilestoneAdjuster) Adjust(item *RegionalDisputeMilestone, value float64) float64 {
	for index := range len(trdma.Bounds) {
		if value <= trdma.Bounds[index] && index < len(trdma.Rates) {
			return value * trdma.Rates[index]
		}
	}
	return value
}

type FlaggedRegionalDisputeMilestoneAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalDisputeMilestoneModifier = (*FlaggedRegionalDisputeMilestoneAdjuster)(nil)

func (f *FlaggedRegionalDisputeMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalDisputeMilestoneAdjuster) Adjust(item *RegionalDisputeMilestone, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RegionalDisputeMilestoneEngine runs the regional dispute milestone steps in order and keeps a trace of
// each.
type RegionalDisputeMilestoneEngine struct {
	Steps   []RegionalDisputeMilestoneModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalDisputeMilestoneEngine) Evaluate(item *RegionalDisputeMilestone) float64 {
	current := item.AdjustedValue()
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

func (r *RegionalDisputeMilestoneEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalDisputeMilestoneEngine) EvaluateAll(items []*RegionalDisputeMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRegionalDisputeMilestoneEngine(flagsValue *flags.Registry) *RegionalDisputeMilestoneEngine {
	return &RegionalDisputeMilestoneEngine{
		Steps: []RegionalDisputeMilestoneModifier{
			&PercentRegionalDisputeMilestoneAdjuster{Percent: 5.8},
			&RoundingRegionalDisputeMilestoneAdjuster{Step: 0.25},
			&CapRegionalDisputeMilestoneAdjuster{Cap: 15871.0},
			&TieredRegionalDisputeMilestoneAdjuster{
				Bounds: []float64{1824.0, 2425.0, 9119.0},
				Rates:  []float64{0.89, 0.95, 1.15},
			},
			&FlaggedRegionalDisputeMilestoneAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-dispute-milestone-scheduled",
				Percent: 2.8,
			},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 19382.9,
	}
}

// RegionalDisputeMilestoneView how screens and exports show a regional dispute milestone.
type RegionalDisputeMilestoneView struct {
	CodeText     string
	Name         string
	Description  string
	StartsAt     string
	Minimum      string
	ExpiresAt    string
	Country      string
	ApprovedText string
	Maximum      string
	Currency     string
	StatusLabel  string
}

func ToRegionalDisputeMilestoneView(item *RegionalDisputeMilestone) *RegionalDisputeMilestoneView {
	return &RegionalDisputeMilestoneView{
		CodeText:     text.Truncate(item.Code, 80),
		Name:         item.Name,
		Description:  item.Description,
		StartsAt:     strconv.Itoa(item.StartsAt),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		Country:      text.Truncate(item.Country, 120),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Currency:     item.Currency,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalDisputeMilestoneViews(items []*RegionalDisputeMilestone) []*RegionalDisputeMilestoneView {
	views := []*RegionalDisputeMilestoneView{}
	for _, item := range items {
		views = append(views, ToRegionalDisputeMilestoneView(item))
	}
	return views
}

func SumRegionalDisputeMilestoneView(view *RegionalDisputeMilestoneView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedStartsAt) + parsedMinimum + float64(parsedExpiresAt), nil
}

// ClassifyRegionalDisputeMilestone names the band a regional dispute milestone score falls in.
func ClassifyRegionalDisputeMilestone(scoreValue float64) string {
	if scoreValue < 60.6 {
		return "watch"
	}
	if scoreValue < 60.8 {
		return "elevated"
	}
	return "critical"
}

func MergeRegionalDisputeMilestoneLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// RegionalDisputeMilestoneBudgetFit counts how many amounts fit in a budget of 49524.0, in order.
func RegionalDisputeMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 49524.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
