package estimate

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledDelistingProfileStatus where a scheduled delisting profile is in its life cycle.
type ScheduledDelistingProfileStatus string

const (
	ScheduledDelistingProfileStatusDraft     ScheduledDelistingProfileStatus = "draft"
	ScheduledDelistingProfileStatusPending   ScheduledDelistingProfileStatus = "pending"
	ScheduledDelistingProfileStatusActive    ScheduledDelistingProfileStatus = "active"
	ScheduledDelistingProfileStatusSuspended ScheduledDelistingProfileStatus = "suspended"
	ScheduledDelistingProfileStatusClosed    ScheduledDelistingProfileStatus = "closed"
)

// ScheduledDelistingProfile is the record of a scheduled delisting profile and its current status.
type ScheduledDelistingProfile struct {
	Code            string
	Label           string
	ShelfCode       string
	PromoCode       string
	ListPrice       float64
	Version         int
	ExpiresAt       int
	BatchSize       int
	MarginRate      float64
	DurationMinutes int
	Status          ScheduledDelistingProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledDelistingProfile) IsTerminal() bool {
	switch s.Status {
	case ScheduledDelistingProfileStatusClosed:
		return true
	}
	return false
}

func (s *ScheduledDelistingProfile) CanMoveTo(next ScheduledDelistingProfileStatus) bool {
	switch s.Status {
	case ScheduledDelistingProfileStatusDraft:
		return next == ScheduledDelistingProfileStatusActive
	case ScheduledDelistingProfileStatusPending:
		return next == ScheduledDelistingProfileStatusSuspended || next == ScheduledDelistingProfileStatusClosed
	case ScheduledDelistingProfileStatusActive:
		return next == ScheduledDelistingProfileStatusSuspended || next == ScheduledDelistingProfileStatusClosed
	case ScheduledDelistingProfileStatusSuspended:
		return next == ScheduledDelistingProfileStatusClosed
	}
	return false
}

func (s *ScheduledDelistingProfile) MoveTo(next ScheduledDelistingProfileStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled delisting profile %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	s.Version += 1
	return nil
}

func (s *ScheduledDelistingProfile) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *ScheduledDelistingProfile) NetExposure() float64 {
	return math.Round(float64(s.Version)*s.ListPrice*100) / 100
}

func (s *ScheduledDelistingProfile) Copy() *ScheduledDelistingProfile {
	return &ScheduledDelistingProfile{
		Code:            s.Code,
		Label:           s.Label,
		ShelfCode:       s.ShelfCode,
		PromoCode:       s.PromoCode,
		ListPrice:       s.ListPrice,
		Version:         s.Version,
		ExpiresAt:       s.ExpiresAt,
		BatchSize:       s.BatchSize,
		MarginRate:      s.MarginRate,
		DurationMinutes: s.DurationMinutes,
		Status:          s.Status,
	}
}

func (s *ScheduledDelistingProfile) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScheduledDelistingProfile starts a scheduled delisting profile in status draft.
func NewScheduledDelistingProfile(code string, label string) *ScheduledDelistingProfile {
	return &ScheduledDelistingProfile{
		Code:            code,
		Label:           label,
		ShelfCode:       "",
		PromoCode:       "",
		ListPrice:       0.0,
		Version:         0,
		ExpiresAt:       0,
		BatchSize:       0,
		MarginRate:      0.0,
		DurationMinutes: 0,
		Status:          ScheduledDelistingProfileStatusDraft,
	}
}

// ScheduledDelistingProfileRule is a rule a scheduled delisting profile must pass. Check returns its
// problems, or none.
type ScheduledDelistingProfileRule interface {
	Check(item *ScheduledDelistingProfile) []string
}

type ScheduledDelistingProfileListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledDelistingProfileRule = (*ScheduledDelistingProfileListPriceRangeRule)(nil)

func (s *ScheduledDelistingProfileListPriceRangeRule) Check(item *ScheduledDelistingProfile) []string {
	value := item.ListPrice
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScheduledDelistingProfileRequiredLabelRule struct {
	Message string
}

var _ ScheduledDelistingProfileRule = (*ScheduledDelistingProfileRequiredLabelRule)(nil)

func (s *ScheduledDelistingProfileRequiredLabelRule) Check(item *ScheduledDelistingProfile) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledDelistingProfilePromoCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledDelistingProfileRule = (*ScheduledDelistingProfilePromoCodeLengthRule)(nil)

func (s *ScheduledDelistingProfilePromoCodeLengthRule) Check(item *ScheduledDelistingProfile) []string {
	size := len(item.PromoCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledDelistingProfileRequiredShelfCodeRule struct {
	Message string
}

var _ ScheduledDelistingProfileRule = (*ScheduledDelistingProfileRequiredShelfCodeRule)(nil)

func (s *ScheduledDelistingProfileRequiredShelfCodeRule) Check(item *ScheduledDelistingProfile) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledDelistingProfileShelfCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledDelistingProfileRule = (*ScheduledDelistingProfileShelfCodeLengthRule)(nil)

func (s *ScheduledDelistingProfileShelfCodeLengthRule) Check(item *ScheduledDelistingProfile) []string {
	size := len(item.ShelfCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScheduledDelistingProfileValidator runs every rule of a scheduled delisting profile.
type ScheduledDelistingProfileValidator struct {
	Rules []ScheduledDelistingProfileRule
}

func (s *ScheduledDelistingProfileValidator) Validate(item *ScheduledDelistingProfile) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledDelistingProfileValidator) RequireValid(item *ScheduledDelistingProfile) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledDelistingProfileValidator) ValidateAll(items []*ScheduledDelistingProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledDelistingProfileValidator() *ScheduledDelistingProfileValidator {
	return &ScheduledDelistingProfileValidator{
		Rules: []ScheduledDelistingProfileRule{
			&ScheduledDelistingProfileListPriceRangeRule{Min: 8.7, Max: 1144.1},
			&ScheduledDelistingProfileRequiredLabelRule{Message: "scheduled delisting profile needs a value"},
			&ScheduledDelistingProfilePromoCodeLengthRule{MaxLength: 16},
			&ScheduledDelistingProfileRequiredShelfCodeRule{
				Message: "scheduled delisting profile needs an entry",
			},
			&ScheduledDelistingProfileShelfCodeLengthRule{MaxLength: 3600},
		},
	}
}

// ScheduledDelistingProfileFactor is one step of the scheduled delisting profile calculation.
type ScheduledDelistingProfileFactor interface {
	Describe() string
	Adjust(item *ScheduledDelistingProfile, value float64) float64
}

type LabelScheduledDelistingProfileAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledDelistingProfileFactor = (*LabelScheduledDelistingProfileAdjuster)(nil)

func (l *LabelScheduledDelistingProfileAdjuster) Describe() string {
	return "by label"
}

func (l *LabelScheduledDelistingProfileAdjuster) Adjust(item *ScheduledDelistingProfile, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapScheduledDelistingProfileAdjuster struct {
	Cap float64
}

var _ ScheduledDelistingProfileFactor = (*CapScheduledDelistingProfileAdjuster)(nil)

func (c *CapScheduledDelistingProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledDelistingProfileAdjuster) Adjust(item *ScheduledDelistingProfile, value float64) float64 {
	return min(value, c.Cap)
}

type TieredScheduledDelistingProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledDelistingProfileFactor = (*TieredScheduledDelistingProfileAdjuster)(nil)

func (tsdpa *TieredScheduledDelistingProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsdpa.Bounds))
}

func (tsdpa *TieredScheduledDelistingProfileAdjuster) Adjust(item *ScheduledDelistingProfile, value float64) float64 {
	for index := range len(tsdpa.Bounds) {
		if value <= tsdpa.Bounds[index] && index < len(tsdpa.Rates) {
			return value * tsdpa.Rates[index]
		}
	}
	return value
}

// ScheduledDelistingProfileEngine runs the scheduled delisting profile steps in order and keeps a trace of
// each.
type ScheduledDelistingProfileEngine struct {
	Steps   []ScheduledDelistingProfileFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledDelistingProfileEngine) Run(item *ScheduledDelistingProfile) float64 {
	current := item.NetExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledDelistingProfileEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledDelistingProfileEngine) EvaluateAll(items []*ScheduledDelistingProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultScheduledDelistingProfileEngine() *ScheduledDelistingProfileEngine {
	return &ScheduledDelistingProfileEngine{
		Steps: []ScheduledDelistingProfileFactor{
			&LabelScheduledDelistingProfileAdjuster{Factors: map[string]float64{"north": 1.08}},
			&CapScheduledDelistingProfileAdjuster{Cap: 40925.0},
			&TieredScheduledDelistingProfileAdjuster{
				Bounds: []float64{239.0, 357.0, 1660.0},
				Rates:  []float64{1.03, 1.19, 0.89},
			},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 9059.1,
	}
}

// ScheduledDelistingProfileView how screens and exports show a scheduled delisting profile.
type ScheduledDelistingProfileView struct {
	Code            string
	Label           string
	ShelfCode       string
	PromoCodeText   string
	ListPriceText   string
	VersionText     string
	ExpiresAt       string
	BatchSize       string
	MarginRate      string
	DurationMinutes string
	StatusLabel     string
}

func ToScheduledDelistingProfileView(item *ScheduledDelistingProfile) *ScheduledDelistingProfileView {
	return &ScheduledDelistingProfileView{
		Code:            item.Code,
		Label:           item.Label,
		ShelfCode:       item.ShelfCode,
		PromoCodeText:   item.PromoCode,
		ListPriceText:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		VersionText:     strconv.Itoa(item.Version),
		ExpiresAt:       strconv.Itoa(item.ExpiresAt),
		BatchSize:       strconv.Itoa(item.BatchSize),
		MarginRate:      strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledDelistingProfileViews(items []*ScheduledDelistingProfile) []*ScheduledDelistingProfileView {
	views := []*ScheduledDelistingProfileView{}
	for _, item := range items {
		views = append(views, ToScheduledDelistingProfileView(item))
	}
	return views
}

func SumScheduledDelistingProfileView(view *ScheduledDelistingProfileView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return parsedListPrice + float64(parsedVersion) + float64(parsedExpiresAt), nil
}

func ScheduledDelistingProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.43
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ScheduledDelistingProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func ScheduledDelistingProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
