package recorditem

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingCompetitorQuoteSegmentStatus where a pending competitor quote segment is in its life cycle.
type PendingCompetitorQuoteSegmentStatus string

const (
	PendingCompetitorQuoteSegmentStatusIdle     PendingCompetitorQuoteSegmentStatus = "idle"
	PendingCompetitorQuoteSegmentStatusWarming  PendingCompetitorQuoteSegmentStatus = "warming"
	PendingCompetitorQuoteSegmentStatusReady    PendingCompetitorQuoteSegmentStatus = "ready"
	PendingCompetitorQuoteSegmentStatusDraining PendingCompetitorQuoteSegmentStatus = "draining"
	PendingCompetitorQuoteSegmentStatusStopped  PendingCompetitorQuoteSegmentStatus = "stopped"
)

// PendingCompetitorQuoteSegment is one pending competitor quote segment, with what the planners need to act
// on it.
type PendingCompetitorQuoteSegment struct {
	Code      string
	Title     string
	Tags      []string
	Maximum   float64
	PromoCode string
	Limit     int
	Status    PendingCompetitorQuoteSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingCompetitorQuoteSegment) IsTerminal() bool {
	switch p.Status {
	case PendingCompetitorQuoteSegmentStatusStopped:
		return true
	}
	return false
}

func (p *PendingCompetitorQuoteSegment) CanMoveTo(next PendingCompetitorQuoteSegmentStatus) bool {
	switch p.Status {
	case PendingCompetitorQuoteSegmentStatusIdle:
		switch next {
		case PendingCompetitorQuoteSegmentStatusWarming, PendingCompetitorQuoteSegmentStatusDraining:
			return true
		}
		return false
	case PendingCompetitorQuoteSegmentStatusWarming:
		return next == PendingCompetitorQuoteSegmentStatusReady || next == PendingCompetitorQuoteSegmentStatusDraining
	case PendingCompetitorQuoteSegmentStatusReady:
		return next == PendingCompetitorQuoteSegmentStatusDraining
	case PendingCompetitorQuoteSegmentStatusDraining:
		return next == PendingCompetitorQuoteSegmentStatusStopped
	}
	return false
}

func (p *PendingCompetitorQuoteSegment) MoveTo(next PendingCompetitorQuoteSegmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending competitor quote segment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingCompetitorQuoteSegment) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Title)
}

func (p *PendingCompetitorQuoteSegment) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PendingCompetitorQuoteSegment) WeightedLoad() float64 {
	return math.Round(float64(p.Limit)*p.Maximum*100) / 100
}

func (p *PendingCompetitorQuoteSegment) Copy() *PendingCompetitorQuoteSegment {
	return &PendingCompetitorQuoteSegment{
		Code:      p.Code,
		Title:     p.Title,
		Tags:      p.Tags,
		Maximum:   p.Maximum,
		PromoCode: p.PromoCode,
		Limit:     p.Limit,
		Status:    p.Status,
	}
}

func (p *PendingCompetitorQuoteSegment) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPendingCompetitorQuoteSegment starts a pending competitor quote segment in status idle.
func NewPendingCompetitorQuoteSegment(code string, title string) *PendingCompetitorQuoteSegment {
	return &PendingCompetitorQuoteSegment{
		Code:      code,
		Title:     title,
		Tags:      []string{},
		Maximum:   0.0,
		PromoCode: "",
		Limit:     0,
		Status:    PendingCompetitorQuoteSegmentStatusIdle,
	}
}

// PendingCompetitorQuoteSegmentRule is a rule a pending competitor quote segment must pass. Check returns its
// problems, or none.
type PendingCompetitorQuoteSegmentRule interface {
	Check(item *PendingCompetitorQuoteSegment) []string
}

type PendingCompetitorQuoteSegmentLimitRangeRule struct {
	Min int
	Max int
}

var _ PendingCompetitorQuoteSegmentRule = (*PendingCompetitorQuoteSegmentLimitRangeRule)(nil)

func (p *PendingCompetitorQuoteSegmentLimitRangeRule) Check(item *PendingCompetitorQuoteSegment) []string {
	value := item.Limit
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingCompetitorQuoteSegmentRequiredPromoCodeRule struct {
	Message string
}

var _ PendingCompetitorQuoteSegmentRule = (*PendingCompetitorQuoteSegmentRequiredPromoCodeRule)(nil)

func (p *PendingCompetitorQuoteSegmentRequiredPromoCodeRule) Check(item *PendingCompetitorQuoteSegment) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingCompetitorQuoteSegmentRequiredTitleRule struct {
	Message string
}

var _ PendingCompetitorQuoteSegmentRule = (*PendingCompetitorQuoteSegmentRequiredTitleRule)(nil)

func (p *PendingCompetitorQuoteSegmentRequiredTitleRule) Check(item *PendingCompetitorQuoteSegment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingCompetitorQuoteSegmentRequiredCodeRule struct {
	Message string
}

var _ PendingCompetitorQuoteSegmentRule = (*PendingCompetitorQuoteSegmentRequiredCodeRule)(nil)

func (p *PendingCompetitorQuoteSegmentRequiredCodeRule) Check(item *PendingCompetitorQuoteSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingCompetitorQuoteSegmentTitleLengthRule struct {
	MaxLength int
}

var _ PendingCompetitorQuoteSegmentRule = (*PendingCompetitorQuoteSegmentTitleLengthRule)(nil)

func (p *PendingCompetitorQuoteSegmentTitleLengthRule) Check(item *PendingCompetitorQuoteSegment) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PendingCompetitorQuoteSegmentValidator runs every rule of a pending competitor quote segment.
type PendingCompetitorQuoteSegmentValidator struct {
	Rules []PendingCompetitorQuoteSegmentRule
}

func (p *PendingCompetitorQuoteSegmentValidator) Validate(item *PendingCompetitorQuoteSegment) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingCompetitorQuoteSegmentValidator) RequireValid(item *PendingCompetitorQuoteSegment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingCompetitorQuoteSegmentValidator) ValidateAll(items []*PendingCompetitorQuoteSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingCompetitorQuoteSegmentValidator() *PendingCompetitorQuoteSegmentValidator {
	return &PendingCompetitorQuoteSegmentValidator{
		Rules: []PendingCompetitorQuoteSegmentRule{
			&PendingCompetitorQuoteSegmentLimitRangeRule{Min: 16, Max: 32},
			&PendingCompetitorQuoteSegmentRequiredPromoCodeRule{
				Message: "pending competitor quote segment needs an entry",
			},
			&PendingCompetitorQuoteSegmentRequiredTitleRule{
				Message: "pending competitor quote segment needs a value",
			},
			&PendingCompetitorQuoteSegmentRequiredCodeRule{
				Message: "pending competitor quote segment needs this field",
			},
			&PendingCompetitorQuoteSegmentTitleLengthRule{MaxLength: 80},
		},
	}
}

// PendingCompetitorQuoteSegmentView how screens and exports show a pending competitor quote segment.
type PendingCompetitorQuoteSegmentView struct {
	Code        string
	Title       string
	Maximum     string
	PromoCode   string
	LimitText   string
	StatusLabel string
}

func ToPendingCompetitorQuoteSegmentView(item *PendingCompetitorQuoteSegment) *PendingCompetitorQuoteSegmentView {
	return &PendingCompetitorQuoteSegmentView{
		Code:        item.Code,
		Title:       item.Title,
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		PromoCode:   item.PromoCode,
		LimitText:   strconv.Itoa(item.Limit),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPendingCompetitorQuoteSegmentViews(items []*PendingCompetitorQuoteSegment) []*PendingCompetitorQuoteSegmentView {
	views := []*PendingCompetitorQuoteSegmentView{}
	for _, item := range items {
		views = append(views, ToPendingCompetitorQuoteSegmentView(item))
	}
	return views
}

func SumPendingCompetitorQuoteSegmentView(view *PendingCompetitorQuoteSegmentView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedMaximum + float64(parsedLimit), nil
}

func MergePendingCompetitorQuoteSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PendingCompetitorQuoteSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// PendingCompetitorQuoteSegmentBudgetFit counts how many amounts fit in a budget of 19217.0, in order.
func PendingCompetitorQuoteSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 19217.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PendingCompetitorQuoteSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
