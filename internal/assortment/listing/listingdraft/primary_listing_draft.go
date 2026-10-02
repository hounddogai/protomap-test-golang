// Package listingdraft holds the primary listing draft records of assortment's listing work, and the rules,
// stores, and calculations around them.
package listingdraft

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryListingDraftStatus where a primary listing draft is in its life cycle.
type PrimaryListingDraftStatus string

const (
	PrimaryListingDraftStatusPlanned    PrimaryListingDraftStatus = "planned"
	PrimaryListingDraftStatusScheduled  PrimaryListingDraftStatus = "scheduled"
	PrimaryListingDraftStatusInProgress PrimaryListingDraftStatus = "in_progress"
	PrimaryListingDraftStatusCompleted  PrimaryListingDraftStatus = "completed"
	PrimaryListingDraftStatusCancelled  PrimaryListingDraftStatus = "cancelled"
)

// PrimaryListingDraft is one primary listing draft, with what the planners need to act on it.
type PrimaryListingDraft struct {
	Code       string
	Name       string
	ShelfCode  string
	OwnerID    string
	Attributes map[string]string
	VendorID   string
	Ratio      float64
	Priority   int
	Score      float64
	Locale     string
	Status     PrimaryListingDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryListingDraft) IsTerminal() bool {
	switch p.Status {
	case PrimaryListingDraftStatusCancelled:
		return true
	}
	return false
}

func (p *PrimaryListingDraft) CanMoveTo(next PrimaryListingDraftStatus) bool {
	switch p.Status {
	case PrimaryListingDraftStatusPlanned:
		return next == PrimaryListingDraftStatusScheduled || next == PrimaryListingDraftStatusCompleted
	case PrimaryListingDraftStatusScheduled:
		switch next {
		case PrimaryListingDraftStatusInProgress, PrimaryListingDraftStatusCompleted:
			return true
		}
		return false
	case PrimaryListingDraftStatusInProgress:
		switch next {
		case PrimaryListingDraftStatusCompleted, PrimaryListingDraftStatusCancelled:
			return true
		}
		return false
	case PrimaryListingDraftStatusCompleted:
		return next == PrimaryListingDraftStatusCancelled
	}
	return false
}

func (p *PrimaryListingDraft) MoveTo(next PrimaryListingDraftStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary listing draft %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryListingDraft) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PrimaryListingDraft) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PrimaryListingDraft) AdjustedExposure() float64 {
	return math.Round(float64(p.Priority)*p.Score*100) / 100
}

func (p *PrimaryListingDraft) Copy() *PrimaryListingDraft {
	return &PrimaryListingDraft{
		Code:       p.Code,
		Name:       p.Name,
		ShelfCode:  p.ShelfCode,
		OwnerID:    p.OwnerID,
		Attributes: p.Attributes,
		VendorID:   p.VendorID,
		Ratio:      p.Ratio,
		Priority:   p.Priority,
		Score:      p.Score,
		Locale:     p.Locale,
		Status:     p.Status,
	}
}

func (p *PrimaryListingDraft) GroupKey() string {
	return text.Normalize(p.Locale)
}

// NewPrimaryListingDraft starts a primary listing draft in status planned.
func NewPrimaryListingDraft(code string, name string) *PrimaryListingDraft {
	return &PrimaryListingDraft{
		Code:       code,
		Name:       name,
		ShelfCode:  "",
		OwnerID:    "",
		Attributes: map[string]string{},
		VendorID:   "",
		Ratio:      0.0,
		Priority:   0,
		Score:      0.0,
		Locale:     "",
		Status:     PrimaryListingDraftStatusPlanned,
	}
}

// PrimaryListingDraftRule is a rule a primary listing draft must pass. Check returns its problems, or none.
type PrimaryListingDraftRule interface {
	Check(item *PrimaryListingDraft) []string
}

type PrimaryListingDraftNameLengthRule struct {
	MaxLength int
}

var _ PrimaryListingDraftRule = (*PrimaryListingDraftNameLengthRule)(nil)

func (p *PrimaryListingDraftNameLengthRule) Check(item *PrimaryListingDraft) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryListingDraftRequiredShelfCodeRule struct {
	Message string
}

var _ PrimaryListingDraftRule = (*PrimaryListingDraftRequiredShelfCodeRule)(nil)

func (p *PrimaryListingDraftRequiredShelfCodeRule) Check(item *PrimaryListingDraft) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryListingDraftOwnerIDLengthRule struct {
	MaxLength int
}

var _ PrimaryListingDraftRule = (*PrimaryListingDraftOwnerIDLengthRule)(nil)

func (p *PrimaryListingDraftOwnerIDLengthRule) Check(item *PrimaryListingDraft) []string {
	size := len(item.OwnerID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryListingDraftPriorityRangeRule struct {
	Min int
	Max int
}

var _ PrimaryListingDraftRule = (*PrimaryListingDraftPriorityRangeRule)(nil)

func (p *PrimaryListingDraftPriorityRangeRule) Check(item *PrimaryListingDraft) []string {
	value := item.Priority
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryListingDraftScoreRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryListingDraftRule = (*PrimaryListingDraftScoreRangeRule)(nil)

func (p *PrimaryListingDraftScoreRangeRule) Check(item *PrimaryListingDraft) []string {
	value := item.Score
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PrimaryListingDraftValidator runs every rule of a primary listing draft.
type PrimaryListingDraftValidator struct {
	Rules []PrimaryListingDraftRule
}

func (p *PrimaryListingDraftValidator) Validate(item *PrimaryListingDraft) []string {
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

func (p *PrimaryListingDraftValidator) RequireValid(item *PrimaryListingDraft) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryListingDraftValidator) ValidateAll(items []*PrimaryListingDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryListingDraftValidator() *PrimaryListingDraftValidator {
	return &PrimaryListingDraftValidator{
		Rules: []PrimaryListingDraftRule{
			&PrimaryListingDraftNameLengthRule{MaxLength: 16},
			&PrimaryListingDraftRequiredShelfCodeRule{Message: "primary listing draft needs this field"},
			&PrimaryListingDraftOwnerIDLengthRule{MaxLength: 120},
			&PrimaryListingDraftPriorityRangeRule{Min: 64, Max: 86400},
			&PrimaryListingDraftScoreRangeRule{Min: 1.1, Max: 237.9},
		},
	}
}

// PrimaryListingDraftFactor is one step of the primary listing draft calculation.
type PrimaryListingDraftFactor interface {
	Describe() string
	Adjust(item *PrimaryListingDraft, value float64) float64
}

type RoundingPrimaryListingDraftAdjuster struct {
	Step float64
}

var _ PrimaryListingDraftFactor = (*RoundingPrimaryListingDraftAdjuster)(nil)

func (r *RoundingPrimaryListingDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryListingDraftAdjuster) Adjust(item *PrimaryListingDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedPrimaryListingDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryListingDraftFactor = (*FlaggedPrimaryListingDraftAdjuster)(nil)

func (f *FlaggedPrimaryListingDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryListingDraftAdjuster) Adjust(item *PrimaryListingDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentPrimaryListingDraftAdjuster struct {
	Percent float64
}

var _ PrimaryListingDraftFactor = (*PercentPrimaryListingDraftAdjuster)(nil)

func (p *PercentPrimaryListingDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryListingDraftAdjuster) Adjust(item *PrimaryListingDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type PrimaryListingDraftScoreOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryListingDraftFactor = (*PrimaryListingDraftScoreOffsetAdjuster)(nil)

func (p *PrimaryListingDraftScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", p.Weight)
}

func (p *PrimaryListingDraftScoreOffsetAdjuster) Adjust(item *PrimaryListingDraft, value float64) float64 {
	return value + item.Score*p.Weight
}

type CapPrimaryListingDraftAdjuster struct {
	Cap float64
}

var _ PrimaryListingDraftFactor = (*CapPrimaryListingDraftAdjuster)(nil)

func (c *CapPrimaryListingDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryListingDraftAdjuster) Adjust(item *PrimaryListingDraft, value float64) float64 {
	return min(value, c.Cap)
}

type LocalePrimaryListingDraftAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryListingDraftFactor = (*LocalePrimaryListingDraftAdjuster)(nil)

func (l *LocalePrimaryListingDraftAdjuster) Describe() string {
	return "by locale"
}

func (l *LocalePrimaryListingDraftAdjuster) Adjust(item *PrimaryListingDraft, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PrimaryListingDraftEngine runs the primary listing draft steps in order and keeps a trace of each.
type PrimaryListingDraftEngine struct {
	Steps   []PrimaryListingDraftFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryListingDraftEngine) Price(item *PrimaryListingDraft) float64 {
	current := item.AdjustedExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryListingDraftEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryListingDraftEngine) EvaluateAll(items []*PrimaryListingDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPrimaryListingDraftEngine(flagsValue *flags.Registry) *PrimaryListingDraftEngine {
	return &PrimaryListingDraftEngine{
		Steps: []PrimaryListingDraftFactor{
			&RoundingPrimaryListingDraftAdjuster{Step: 0.25},
			&FlaggedPrimaryListingDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-listing-draft-global",
				Percent: -0.9,
			},
			&PercentPrimaryListingDraftAdjuster{Percent: 0.1},
			&PrimaryListingDraftScoreOffsetAdjuster{Weight: 0.33},
			&CapPrimaryListingDraftAdjuster{Cap: 44004.0},
			&LocalePrimaryListingDraftAdjuster{
				Factors: map[string]float64{"north": 1.2, "south": 0.8, "east": 1.38},
			},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 66196.8,
	}
}

// PrimaryListingDraftView how screens and exports show a primary listing draft.
type PrimaryListingDraftView struct {
	Code          string
	NameText      string
	ShelfCodeText string
	OwnerID       string
	VendorID      string
	Ratio         string
	Priority      string
	Score         string
	LocaleText    string
	StatusLabel   string
}

func ToPrimaryListingDraftView(item *PrimaryListingDraft) *PrimaryListingDraftView {
	return &PrimaryListingDraftView{
		Code:          item.Code,
		NameText:      item.Name,
		ShelfCodeText: item.ShelfCode,
		OwnerID:       item.OwnerID,
		VendorID:      item.VendorID,
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Priority:      strconv.Itoa(item.Priority),
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		LocaleText:    item.Locale,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryListingDraftViews(items []*PrimaryListingDraft) []*PrimaryListingDraftView {
	views := []*PrimaryListingDraftView{}
	for _, item := range items {
		views = append(views, ToPrimaryListingDraftView(item))
	}
	return views
}

func SumPrimaryListingDraftView(view *PrimaryListingDraftView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedRatio + float64(parsedPriority) + parsedScore, nil
}

// ProbePrimaryListingDraft runs the default retry policy against a probe that succeeds late.
func ProbePrimaryListingDraft() int {
	policy := retry.DefaultPolicy("primary-listing-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyPrimaryListingDraft names the band a primary listing draft score falls in.
func ClassifyPrimaryListingDraft(score float64) string {
	if score < 24.2 {
		return "ok"
	}
	if score < 60.3 {
		return "medium"
	}
	return "low"
}

func PrimaryListingDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
