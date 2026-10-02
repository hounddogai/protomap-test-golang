package ledger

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

// OnboardingDigestStatus where a onboarding digest is in its life cycle.
type OnboardingDigestStatus string

const (
	OnboardingDigestStatusPlanned    OnboardingDigestStatus = "planned"
	OnboardingDigestStatusScheduled  OnboardingDigestStatus = "scheduled"
	OnboardingDigestStatusInProgress OnboardingDigestStatus = "in_progress"
	OnboardingDigestStatusCompleted  OnboardingDigestStatus = "completed"
	OnboardingDigestStatusCancelled  OnboardingDigestStatus = "cancelled"
)

// OnboardingDigest is the record of a onboarding digest and its current status.
type OnboardingDigest struct {
	Code         string
	Title        string
	Channel      string
	Priority     int
	ReorderPoint int
	LeadTimeDays int
	Quantity     int
	Phone        string
	CreatedAt    int
	Pinned       bool
	Capacity     int
	Status       OnboardingDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingDigest) IsTerminal() bool {
	switch o.Status {
	case OnboardingDigestStatusCancelled:
		return true
	}
	return false
}

func (o *OnboardingDigest) CanMoveTo(next OnboardingDigestStatus) bool {
	switch o.Status {
	case OnboardingDigestStatusPlanned:
		return next == OnboardingDigestStatusScheduled || next == OnboardingDigestStatusCompleted
	case OnboardingDigestStatusScheduled:
		switch next {
		case OnboardingDigestStatusCompleted:
			return true
		}
		return false
	case OnboardingDigestStatusInProgress:
		return next == OnboardingDigestStatusCancelled
	case OnboardingDigestStatusCompleted:
		return next == OnboardingDigestStatusCancelled
	}
	return false
}

func (o *OnboardingDigest) MoveTo(next OnboardingDigestStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding digest %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.CreatedAt = int(time.Now().Unix())
	return nil
}

func (o *OnboardingDigest) Label() string {
	return fmt.Sprintf("%v %v", "onboarding digest", o.Code)
}

func (o *OnboardingDigest) NetValue() float64 {
	return math.Round((float64(o.Priority)+float64(o.ReorderPoint))*100) / 100
}

func (o *OnboardingDigest) Copy() *OnboardingDigest {
	return &OnboardingDigest{
		Code:         o.Code,
		Title:        o.Title,
		Channel:      o.Channel,
		Priority:     o.Priority,
		ReorderPoint: o.ReorderPoint,
		LeadTimeDays: o.LeadTimeDays,
		Quantity:     o.Quantity,
		Phone:        o.Phone,
		CreatedAt:    o.CreatedAt,
		Pinned:       o.Pinned,
		Capacity:     o.Capacity,
		Status:       o.Status,
	}
}

func (o *OnboardingDigest) GroupKey() string {
	return text.Normalize(o.Channel)
}

// NewOnboardingDigest starts a onboarding digest in status planned.
func NewOnboardingDigest(code string, title string) *OnboardingDigest {
	return &OnboardingDigest{
		Code:         code,
		Title:        title,
		Channel:      "",
		Priority:     0,
		ReorderPoint: 0,
		LeadTimeDays: 0,
		Quantity:     0,
		Phone:        "",
		CreatedAt:    0,
		Pinned:       false,
		Capacity:     0,
		Status:       OnboardingDigestStatusPlanned,
	}
}

// OnboardingDigestRule is a rule a onboarding digest must pass. Check returns its problems, or none.
type OnboardingDigestRule interface {
	Check(item *OnboardingDigest) []string
}

type OnboardingDigestRequiredTitleRule struct {
	Message string
}

var _ OnboardingDigestRule = (*OnboardingDigestRequiredTitleRule)(nil)

func (o *OnboardingDigestRequiredTitleRule) Check(item *OnboardingDigest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingDigestPriorityRangeRule struct {
	Min int
	Max int
}

var _ OnboardingDigestRule = (*OnboardingDigestPriorityRangeRule)(nil)

func (o *OnboardingDigestPriorityRangeRule) Check(item *OnboardingDigest) []string {
	value := item.Priority
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, o.Max))
	}
	return problems
}

type OnboardingDigestPinnedGuardRule struct {
	Limit int
}

var _ OnboardingDigestRule = (*OnboardingDigestPinnedGuardRule)(nil)

func (o *OnboardingDigestPinnedGuardRule) Check(item *OnboardingDigest) []string {
	if item.Pinned && item.Priority > o.Limit {
		return []string{fmt.Sprintf("priority %v exceeds %v while pinned", item.Priority, o.Limit)}
	}
	return []string{}
}

type OnboardingDigestRequiredChannelRule struct {
	Message string
}

var _ OnboardingDigestRule = (*OnboardingDigestRequiredChannelRule)(nil)

func (o *OnboardingDigestRequiredChannelRule) Check(item *OnboardingDigest) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingDigestTitleLengthRule struct {
	MaxLength int
}

var _ OnboardingDigestRule = (*OnboardingDigestTitleLengthRule)(nil)

func (o *OnboardingDigestTitleLengthRule) Check(item *OnboardingDigest) []string {
	size := len(item.Title)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingDigestRequiredCodeRule struct {
	Message string
}

var _ OnboardingDigestRule = (*OnboardingDigestRequiredCodeRule)(nil)

func (o *OnboardingDigestRequiredCodeRule) Check(item *OnboardingDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OnboardingDigestValidator runs every rule of a onboarding digest.
type OnboardingDigestValidator struct {
	Rules []OnboardingDigestRule
}

func (o *OnboardingDigestValidator) Validate(item *OnboardingDigest) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OnboardingDigestValidator) RequireValid(item *OnboardingDigest) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingDigestValidator) ValidateAll(items []*OnboardingDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingDigestValidator() *OnboardingDigestValidator {
	return &OnboardingDigestValidator{
		Rules: []OnboardingDigestRule{
			&OnboardingDigestRequiredTitleRule{Message: "onboarding digest needs an entry"},
			&OnboardingDigestPriorityRangeRule{Min: 32, Max: 255},
			&OnboardingDigestPinnedGuardRule{Limit: 80},
			&OnboardingDigestRequiredChannelRule{Message: "onboarding digest needs a value"},
			&OnboardingDigestTitleLengthRule{MaxLength: 255},
			&OnboardingDigestRequiredCodeRule{Message: "onboarding digest needs an entry"},
		},
	}
}

// OnboardingDigestStep is one step of the onboarding digest calculation.
type OnboardingDigestStep interface {
	Describe() string
	Adjust(item *OnboardingDigest, value float64) float64
}

type TieredOnboardingDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OnboardingDigestStep = (*TieredOnboardingDigestAdjuster)(nil)

func (toda *TieredOnboardingDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(toda.Bounds))
}

func (toda *TieredOnboardingDigestAdjuster) Adjust(item *OnboardingDigest, value float64) float64 {
	for index := range len(toda.Bounds) {
		if value <= toda.Bounds[index] && index < len(toda.Rates) {
			return value * toda.Rates[index]
		}
	}
	return value
}

type PercentOnboardingDigestAdjuster struct {
	Percent float64
}

var _ OnboardingDigestStep = (*PercentOnboardingDigestAdjuster)(nil)

func (p *PercentOnboardingDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOnboardingDigestAdjuster) Adjust(item *OnboardingDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingOnboardingDigestAdjuster struct {
	Step float64
}

var _ OnboardingDigestStep = (*RoundingOnboardingDigestAdjuster)(nil)

func (r *RoundingOnboardingDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOnboardingDigestAdjuster) Adjust(item *OnboardingDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumOnboardingDigestAdjuster struct {
	Minimum float64
}

var _ OnboardingDigestStep = (*MinimumOnboardingDigestAdjuster)(nil)

func (m *MinimumOnboardingDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingDigestAdjuster) Adjust(item *OnboardingDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ChannelOnboardingDigestAdjuster struct {
	Factors map[string]float64
}

var _ OnboardingDigestStep = (*ChannelOnboardingDigestAdjuster)(nil)

func (c *ChannelOnboardingDigestAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelOnboardingDigestAdjuster) Adjust(item *OnboardingDigest, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedOnboardingDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OnboardingDigestStep = (*FlaggedOnboardingDigestAdjuster)(nil)

func (f *FlaggedOnboardingDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOnboardingDigestAdjuster) Adjust(item *OnboardingDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// OnboardingDigestEngine runs the onboarding digest steps in order and keeps a trace of each.
type OnboardingDigestEngine struct {
	Steps   []OnboardingDigestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingDigestEngine) Price(item *OnboardingDigest) float64 {
	current := item.NetValue()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OnboardingDigestEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingDigestEngine) EvaluateAll(items []*OnboardingDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Price(item)
	}
	return results
}

func DefaultOnboardingDigestEngine(flagsValue *flags.Registry) *OnboardingDigestEngine {
	return &OnboardingDigestEngine{
		Steps: []OnboardingDigestStep{
			&TieredOnboardingDigestAdjuster{
				Bounds: []float64{3152.0, 3762.0, 5748.0},
				Rates:  []float64{1.1, 1.04, 0.94},
			},
			&PercentOnboardingDigestAdjuster{Percent: -0.7},
			&RoundingOnboardingDigestAdjuster{Step: 1.0},
			&MinimumOnboardingDigestAdjuster{Minimum: 40.0},
			&ChannelOnboardingDigestAdjuster{
				Factors: map[string]float64{"south": 0.86, "central": 1.03, "online": 1.04},
			},
			&FlaggedOnboardingDigestAdjuster{
				Flags:   flagsValue,
				Flag:    "onboarding-digest-weighted",
				Percent: -3.1,
			},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 10733.9,
	}
}

// OnboardingDigestView how screens and exports show a onboarding digest.
type OnboardingDigestView struct {
	Code             string
	Title            string
	Channel          string
	Priority         string
	ReorderPointText string
	LeadTimeDaysText string
	Quantity         string
	Phone            string
	CreatedAtText    string
	Pinned           string
	CapacityText     string
	StatusLabel      string
}

func ToOnboardingDigestView(item *OnboardingDigest) *OnboardingDigestView {
	return &OnboardingDigestView{
		Code:             item.Code,
		Title:            item.Title,
		Channel:          item.Channel,
		Priority:         strconv.Itoa(item.Priority),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Quantity:         strconv.Itoa(item.Quantity),
		Phone:            text.Truncate(item.Phone, 40),
		CreatedAtText:    strconv.Itoa(item.CreatedAt),
		Pinned:           fmt.Sprintf("%v", item.Pinned),
		CapacityText:     strconv.Itoa(item.Capacity),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingDigestViews(items []*OnboardingDigest) []*OnboardingDigestView {
	views := []*OnboardingDigestView{}
	for _, item := range items {
		views = append(views, ToOnboardingDigestView(item))
	}
	return views
}

func SumOnboardingDigestView(view *OnboardingDigestView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedPriority) + float64(parsedReorderPoint) + float64(parsedLeadTimeDays), nil
}

func OnboardingDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeOnboardingDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyOnboardingDigest names the band a onboarding digest score falls in.
func ClassifyOnboardingDigest(score float64) string {
	if score < 10.8 {
		return "low"
	}
	if score < 76.4 {
		return "minimal"
	}
	return "ok"
}

// OnboardingDigestBudgetFit counts how many amounts fit in a budget of 11483.0, in order.
func OnboardingDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 11483.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
