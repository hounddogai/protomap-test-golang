package adjustment

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryBuyBoxReviewStatus where a primary buy box review is in its life cycle.
type PrimaryBuyBoxReviewStatus string

const (
	PrimaryBuyBoxReviewStatusPlanned    PrimaryBuyBoxReviewStatus = "planned"
	PrimaryBuyBoxReviewStatusScheduled  PrimaryBuyBoxReviewStatus = "scheduled"
	PrimaryBuyBoxReviewStatusInProgress PrimaryBuyBoxReviewStatus = "in_progress"
	PrimaryBuyBoxReviewStatusCompleted  PrimaryBuyBoxReviewStatus = "completed"
	PrimaryBuyBoxReviewStatusCancelled  PrimaryBuyBoxReviewStatus = "cancelled"
)

// PrimaryBuyBoxReview is a primary buy box review as the buy box team keeps it.
type PrimaryBuyBoxReview struct {
	Code            string
	Label           string
	StoreID         string
	Source          string
	Locale          string
	ListPrice       float64
	DurationMinutes int
	Pinned          bool
	TaxCode         string
	Maximum         float64
	Status          PrimaryBuyBoxReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryBuyBoxReview) IsTerminal() bool {
	switch p.Status {
	case PrimaryBuyBoxReviewStatusCancelled:
		return true
	}
	return false
}

func (p *PrimaryBuyBoxReview) CanMoveTo(next PrimaryBuyBoxReviewStatus) bool {
	switch p.Status {
	case PrimaryBuyBoxReviewStatusPlanned:
		return next == PrimaryBuyBoxReviewStatusInProgress || next == PrimaryBuyBoxReviewStatusCompleted
	case PrimaryBuyBoxReviewStatusScheduled:
		switch next {
		case PrimaryBuyBoxReviewStatusCompleted, PrimaryBuyBoxReviewStatusCancelled:
			return true
		}
		return false
	case PrimaryBuyBoxReviewStatusInProgress:
		switch next {
		case PrimaryBuyBoxReviewStatusCompleted, PrimaryBuyBoxReviewStatusCancelled:
			return true
		}
		return false
	case PrimaryBuyBoxReviewStatusCompleted:
		return next == PrimaryBuyBoxReviewStatusCancelled
	}
	return false
}

func (p *PrimaryBuyBoxReview) MoveTo(next PrimaryBuyBoxReviewStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary buy box review %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryBuyBoxReview) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "primary buy box review", p.Code)
}

func (p *PrimaryBuyBoxReview) WeightedLoad() float64 {
	return math.Round((float64(p.DurationMinutes)-p.ListPrice)*100) / 100
}

func (p *PrimaryBuyBoxReview) Copy() *PrimaryBuyBoxReview {
	return &PrimaryBuyBoxReview{
		Code:            p.Code,
		Label:           p.Label,
		StoreID:         p.StoreID,
		Source:          p.Source,
		Locale:          p.Locale,
		ListPrice:       p.ListPrice,
		DurationMinutes: p.DurationMinutes,
		Pinned:          p.Pinned,
		TaxCode:         p.TaxCode,
		Maximum:         p.Maximum,
		Status:          p.Status,
	}
}

func (p *PrimaryBuyBoxReview) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPrimaryBuyBoxReview starts a primary buy box review in status planned.
func NewPrimaryBuyBoxReview(code string, label string) *PrimaryBuyBoxReview {
	return &PrimaryBuyBoxReview{
		Code:            code,
		Label:           label,
		StoreID:         "",
		Source:          "",
		Locale:          "",
		ListPrice:       0.0,
		DurationMinutes: 0,
		Pinned:          false,
		TaxCode:         "",
		Maximum:         0.0,
		Status:          PrimaryBuyBoxReviewStatusPlanned,
	}
}

// PrimaryBuyBoxReviewRule is a rule a primary buy box review must pass. Check returns its problems, or none.
type PrimaryBuyBoxReviewRule interface {
	Check(item *PrimaryBuyBoxReview) []string
}

type PrimaryBuyBoxReviewDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ PrimaryBuyBoxReviewRule = (*PrimaryBuyBoxReviewDurationMinutesRangeRule)(nil)

func (p *PrimaryBuyBoxReviewDurationMinutesRangeRule) Check(item *PrimaryBuyBoxReview) []string {
	value := item.DurationMinutes
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryBuyBoxReviewSourceLengthRule struct {
	MaxLength int
}

var _ PrimaryBuyBoxReviewRule = (*PrimaryBuyBoxReviewSourceLengthRule)(nil)

func (p *PrimaryBuyBoxReviewSourceLengthRule) Check(item *PrimaryBuyBoxReview) []string {
	size := len(item.Source)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryBuyBoxReviewLabelLengthRule struct {
	MaxLength int
}

var _ PrimaryBuyBoxReviewRule = (*PrimaryBuyBoxReviewLabelLengthRule)(nil)

func (p *PrimaryBuyBoxReviewLabelLengthRule) Check(item *PrimaryBuyBoxReview) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryBuyBoxReviewListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryBuyBoxReviewRule = (*PrimaryBuyBoxReviewListPriceRangeRule)(nil)

func (p *PrimaryBuyBoxReviewListPriceRangeRule) Check(item *PrimaryBuyBoxReview) []string {
	value := item.ListPrice
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, p.Max))
	}
	return problems
}

// PrimaryBuyBoxReviewValidator runs every rule of a primary buy box review.
type PrimaryBuyBoxReviewValidator struct {
	Rules []PrimaryBuyBoxReviewRule
}

func (p *PrimaryBuyBoxReviewValidator) Validate(item *PrimaryBuyBoxReview) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryBuyBoxReviewValidator) RequireValid(item *PrimaryBuyBoxReview) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryBuyBoxReviewValidator) ValidateAll(items []*PrimaryBuyBoxReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryBuyBoxReviewValidator() *PrimaryBuyBoxReviewValidator {
	return &PrimaryBuyBoxReviewValidator{
		Rules: []PrimaryBuyBoxReviewRule{
			&PrimaryBuyBoxReviewDurationMinutesRangeRule{Min: 32, Max: 255},
			&PrimaryBuyBoxReviewSourceLengthRule{MaxLength: 86400},
			&PrimaryBuyBoxReviewLabelLengthRule{MaxLength: 120},
			&PrimaryBuyBoxReviewListPriceRangeRule{Min: 2.4, Max: 1052.1},
		},
	}
}

// PrimaryBuyBoxReviewView how screens and exports show a primary buy box review.
type PrimaryBuyBoxReviewView struct {
	Code            string
	Label           string
	StoreID         string
	SourceText      string
	Locale          string
	ListPrice       string
	DurationMinutes string
	PinnedText      string
	TaxCode         string
	Maximum         string
	StatusLabel     string
}

func ToPrimaryBuyBoxReviewView(item *PrimaryBuyBoxReview) *PrimaryBuyBoxReviewView {
	return &PrimaryBuyBoxReviewView{
		Code:            text.Truncate(item.Code, 40),
		Label:           item.Label,
		StoreID:         text.Truncate(item.StoreID, 80),
		SourceText:      item.Source,
		Locale:          item.Locale,
		ListPrice:       strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		PinnedText:      fmt.Sprintf("%v", item.Pinned),
		TaxCode:         item.TaxCode,
		Maximum:         strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryBuyBoxReviewViews(items []*PrimaryBuyBoxReview) []*PrimaryBuyBoxReviewView {
	views := []*PrimaryBuyBoxReviewView{}
	for _, item := range items {
		views = append(views, ToPrimaryBuyBoxReviewView(item))
	}
	return views
}

func SumPrimaryBuyBoxReviewView(view *PrimaryBuyBoxReviewView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedListPrice + float64(parsedDurationMinutes) + parsedMaximum, nil
}

func PrimaryBuyBoxReviewBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyPrimaryBuyBoxReview names the band a primary buy box review score falls in.
func ClassifyPrimaryBuyBoxReview(score float64) string {
	if score < 44.6 {
		return "low"
	}
	if score < 46.2 {
		return "watch"
	}
	if score < 65.9 {
		return "elevated"
	}
	return "critical"
}
