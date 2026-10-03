package overrideitem

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingQualityTierStatus where a listing quality tier is in its life cycle.
type ListingQualityTierStatus string

const (
	ListingQualityTierStatusOpen     ListingQualityTierStatus = "open"
	ListingQualityTierStatusInReview ListingQualityTierStatus = "in_review"
	ListingQualityTierStatusResolved ListingQualityTierStatus = "resolved"
	ListingQualityTierStatusReopened ListingQualityTierStatus = "reopened"
	ListingQualityTierStatusArchived ListingQualityTierStatus = "archived"
)

// ListingQualityTier is a listing quality tier as the listing quality team keeps it.
type ListingQualityTier struct {
	Code       string
	Label      string
	Category   string
	Reviewer   string
	Attempts   int
	Revision   int
	MarginRate float64
	Locale     string
	OwnerID    string
	Status     ListingQualityTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityTier) IsTerminal() bool {
	switch l.Status {
	case ListingQualityTierStatusArchived:
		return true
	}
	return false
}

func (l *ListingQualityTier) CanMoveTo(next ListingQualityTierStatus) bool {
	switch l.Status {
	case ListingQualityTierStatusOpen:
		return next == ListingQualityTierStatusReopened || next == ListingQualityTierStatusArchived
	case ListingQualityTierStatusInReview:
		switch next {
		case ListingQualityTierStatusResolved, ListingQualityTierStatusArchived:
			return true
		}
		return false
	case ListingQualityTierStatusResolved:
		return next == ListingQualityTierStatusReopened
	case ListingQualityTierStatusReopened:
		switch next {
		case ListingQualityTierStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualityTier) MoveTo(next ListingQualityTierStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality tier %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Revision += 1
	return nil
}

func (l *ListingQualityTier) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Label)
}

func (l *ListingQualityTier) ProjectedVolume() float64 {
	return math.Round((float64(l.Revision)+float64(l.Attempts))*100) / 100
}

func (l *ListingQualityTier) Copy() *ListingQualityTier {
	return &ListingQualityTier{
		Code:       l.Code,
		Label:      l.Label,
		Category:   l.Category,
		Reviewer:   l.Reviewer,
		Attempts:   l.Attempts,
		Revision:   l.Revision,
		MarginRate: l.MarginRate,
		Locale:     l.Locale,
		OwnerID:    l.OwnerID,
		Status:     l.Status,
	}
}

func (l *ListingQualityTier) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewListingQualityTier starts a listing quality tier in status open.
func NewListingQualityTier(code string, label string) *ListingQualityTier {
	return &ListingQualityTier{
		Code:       code,
		Label:      label,
		Category:   "",
		Reviewer:   "",
		Attempts:   0,
		Revision:   0,
		MarginRate: 0.0,
		Locale:     "",
		OwnerID:    "",
		Status:     ListingQualityTierStatusOpen,
	}
}

// ListingQualityTierRule is a rule a listing quality tier must pass. Check returns its problems, or none.
type ListingQualityTierRule interface {
	Check(item *ListingQualityTier) []string
}

type ListingQualityTierRequiredCategoryRule struct {
	Message string
}

var _ ListingQualityTierRule = (*ListingQualityTierRequiredCategoryRule)(nil)

func (l *ListingQualityTierRequiredCategoryRule) Check(item *ListingQualityTier) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityTierReviewerLengthRule struct {
	MaxLength int
}

var _ ListingQualityTierRule = (*ListingQualityTierReviewerLengthRule)(nil)

func (l *ListingQualityTierReviewerLengthRule) Check(item *ListingQualityTier) []string {
	size := len(item.Reviewer)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityTierCodeLengthRule struct {
	MaxLength int
}

var _ ListingQualityTierRule = (*ListingQualityTierCodeLengthRule)(nil)

func (l *ListingQualityTierCodeLengthRule) Check(item *ListingQualityTier) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityTierRequiredReviewerRule struct {
	Message string
}

var _ ListingQualityTierRule = (*ListingQualityTierRequiredReviewerRule)(nil)

func (l *ListingQualityTierRequiredReviewerRule) Check(item *ListingQualityTier) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityTierRequiredLabelRule struct {
	Message string
}

var _ ListingQualityTierRule = (*ListingQualityTierRequiredLabelRule)(nil)

func (l *ListingQualityTierRequiredLabelRule) Check(item *ListingQualityTier) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityTierCategoryLengthRule struct {
	MaxLength int
}

var _ ListingQualityTierRule = (*ListingQualityTierCategoryLengthRule)(nil)

func (l *ListingQualityTierCategoryLengthRule) Check(item *ListingQualityTier) []string {
	size := len(item.Category)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// ListingQualityTierValidator runs every rule of a listing quality tier.
type ListingQualityTierValidator struct {
	Rules []ListingQualityTierRule
}

func (l *ListingQualityTierValidator) Validate(item *ListingQualityTier) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualityTierValidator) RequireValid(item *ListingQualityTier) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityTierValidator) ValidateAll(items []*ListingQualityTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityTierValidator() *ListingQualityTierValidator {
	return &ListingQualityTierValidator{
		Rules: []ListingQualityTierRule{
			&ListingQualityTierRequiredCategoryRule{Message: "listing quality tier needs an entry"},
			&ListingQualityTierReviewerLengthRule{MaxLength: 3600},
			&ListingQualityTierCodeLengthRule{MaxLength: 64},
			&ListingQualityTierRequiredReviewerRule{Message: "listing quality tier needs this field"},
			&ListingQualityTierRequiredLabelRule{Message: "listing quality tier needs an entry"},
			&ListingQualityTierCategoryLengthRule{MaxLength: 16},
		},
	}
}

// ListingQualityTierAdjuster is one step of the listing quality tier calculation.
type ListingQualityTierAdjuster interface {
	Describe() string
	Adjust(item *ListingQualityTier, value float64) float64
}

type RoundingListingQualityTierAdjuster struct {
	Step float64
}

var _ ListingQualityTierAdjuster = (*RoundingListingQualityTierAdjuster)(nil)

func (r *RoundingListingQualityTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingQualityTierAdjuster) Adjust(item *ListingQualityTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedListingQualityTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingQualityTierAdjuster = (*FlaggedListingQualityTierAdjuster)(nil)

func (f *FlaggedListingQualityTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingQualityTierAdjuster) Adjust(item *ListingQualityTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ListingQualityTierRevisionOffsetAdjuster struct {
	Weight float64
}

var _ ListingQualityTierAdjuster = (*ListingQualityTierRevisionOffsetAdjuster)(nil)

func (l *ListingQualityTierRevisionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus revision times %v", l.Weight)
}

func (l *ListingQualityTierRevisionOffsetAdjuster) Adjust(item *ListingQualityTier, value float64) float64 {
	return value + float64(item.Revision)*l.Weight
}

type TieredListingQualityTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingQualityTierAdjuster = (*TieredListingQualityTierAdjuster)(nil)

func (tlqta *TieredListingQualityTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlqta.Bounds))
}

func (tlqta *TieredListingQualityTierAdjuster) Adjust(item *ListingQualityTier, value float64) float64 {
	for index := range len(tlqta.Bounds) {
		if value <= tlqta.Bounds[index] && index < len(tlqta.Rates) {
			return value * tlqta.Rates[index]
		}
	}
	return value
}

type CapListingQualityTierAdjuster struct {
	Cap float64
}

var _ ListingQualityTierAdjuster = (*CapListingQualityTierAdjuster)(nil)

func (c *CapListingQualityTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingQualityTierAdjuster) Adjust(item *ListingQualityTier, value float64) float64 {
	return min(value, c.Cap)
}

// ListingQualityTierEngine runs the listing quality tier steps in order and keeps a trace of each.
type ListingQualityTierEngine struct {
	Steps   []ListingQualityTierAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityTierEngine) Run(item *ListingQualityTier) float64 {
	current := item.ProjectedVolume()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *ListingQualityTierEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityTierEngine) EvaluateAll(items []*ListingQualityTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultListingQualityTierEngine(flagsValue *flags.Registry) *ListingQualityTierEngine {
	return &ListingQualityTierEngine{
		Steps: []ListingQualityTierAdjuster{
			&RoundingListingQualityTierAdjuster{Step: 0.1},
			&FlaggedListingQualityTierAdjuster{
				Flags:   flagsValue,
				Flag:    "listing-quality-tier-weighted",
				Percent: 8.3,
			},
			&ListingQualityTierRevisionOffsetAdjuster{Weight: 1.36},
			&TieredListingQualityTierAdjuster{
				Bounds: []float64{2648.0, 2898.0, 3227.0, 5082.0},
				Rates:  []float64{0.84, 1.09, 0.84, 0.86},
			},
			&CapListingQualityTierAdjuster{Cap: 10440.0},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 6207.5,
	}
}

// ListingQualityTierView how screens and exports show a listing quality tier.
type ListingQualityTierView struct {
	Code         string
	Label        string
	CategoryText string
	Reviewer     string
	Attempts     string
	RevisionText string
	MarginRate   string
	Locale       string
	OwnerID      string
	StatusLabel  string
}

func ToListingQualityTierView(item *ListingQualityTier) *ListingQualityTierView {
	return &ListingQualityTierView{
		Code:         text.Truncate(item.Code, 120),
		Label:        item.Label,
		CategoryText: item.Category,
		Reviewer:     item.Reviewer,
		Attempts:     strconv.Itoa(item.Attempts),
		RevisionText: strconv.Itoa(item.Revision),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Locale:       text.Truncate(item.Locale, 40),
		OwnerID:      item.OwnerID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualityTierViews(items []*ListingQualityTier) []*ListingQualityTierView {
	views := []*ListingQualityTierView{}
	for _, item := range items {
		views = append(views, ToListingQualityTierView(item))
	}
	return views
}

func SumListingQualityTierView(view *ListingQualityTierView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedRevision) + parsedMarginRate, nil
}

// ClassifyListingQualityTier names the band a listing quality tier score falls in.
func ClassifyListingQualityTier(score float64) string {
	if score < 12.7 {
		return "watch"
	}
	if score < 38.3 {
		return "critical"
	}
	return "ok"
}

func ListingQualityTierBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
