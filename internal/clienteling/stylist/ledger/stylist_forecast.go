package ledger

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistForecastStatus where a stylist forecast is in its life cycle.
type StylistForecastStatus string

const (
	StylistForecastStatusCreated   StylistForecastStatus = "created"
	StylistForecastStatusValidated StylistForecastStatus = "validated"
	StylistForecastStatusPublished StylistForecastStatus = "published"
	StylistForecastStatusRetired   StylistForecastStatus = "retired"
)

// StylistForecast is one stylist forecast, with what the planners need to act on it.
type StylistForecast struct {
	Code       string
	Title      string
	Visible    bool
	MarginRate float64
	Amount     float64
	VendorID   string
	Capacity   int
	Category   string
	Status     StylistForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistForecast) IsTerminal() bool {
	switch s.Status {
	case StylistForecastStatusRetired:
		return true
	}
	return false
}

func (s *StylistForecast) CanMoveTo(next StylistForecastStatus) bool {
	switch s.Status {
	case StylistForecastStatusCreated:
		switch next {
		case StylistForecastStatusRetired:
			return true
		}
		return false
	case StylistForecastStatusValidated:
		return next == StylistForecastStatusPublished
	case StylistForecastStatusPublished:
		return next == StylistForecastStatusRetired
	}
	return false
}

func (s *StylistForecast) MoveTo(next StylistForecastStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist forecast %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistForecast) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *StylistForecast) WeightedTotal() float64 {
	return math.Round(s.MarginRate*float64(s.Capacity)*100) / 100
}

func (s *StylistForecast) Copy() *StylistForecast {
	return &StylistForecast{
		Code:       s.Code,
		Title:      s.Title,
		Visible:    s.Visible,
		MarginRate: s.MarginRate,
		Amount:     s.Amount,
		VendorID:   s.VendorID,
		Capacity:   s.Capacity,
		Category:   s.Category,
		Status:     s.Status,
	}
}

func (s *StylistForecast) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewStylistForecast starts a stylist forecast in status created.
func NewStylistForecast(code string, title string) *StylistForecast {
	return &StylistForecast{
		Code:       code,
		Title:      title,
		Visible:    false,
		MarginRate: 0.0,
		Amount:     0.0,
		VendorID:   "",
		Capacity:   0,
		Category:   "",
		Status:     StylistForecastStatusCreated,
	}
}

// StylistForecastRule is a rule a stylist forecast must pass. Check returns its problems, or none.
type StylistForecastRule interface {
	Check(item *StylistForecast) []string
}

type StylistForecastTitleLengthRule struct {
	MaxLength int
}

var _ StylistForecastRule = (*StylistForecastTitleLengthRule)(nil)

func (s *StylistForecastTitleLengthRule) Check(item *StylistForecast) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistForecastVisibleGuardRule struct {
	Limit float64
}

var _ StylistForecastRule = (*StylistForecastVisibleGuardRule)(nil)

func (s *StylistForecastVisibleGuardRule) Check(item *StylistForecast) []string {
	if item.Visible && item.MarginRate > s.Limit {
		return []string{fmt.Sprintf("margin rate %v exceeds %v while visible", item.MarginRate, s.Limit)}
	}
	return []string{}
}

type StylistForecastRequiredTitleRule struct {
	Message string
}

var _ StylistForecastRule = (*StylistForecastRequiredTitleRule)(nil)

func (s *StylistForecastRequiredTitleRule) Check(item *StylistForecast) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistForecastCodePrefixRule struct {
	Prefix string
}

var _ StylistForecastRule = (*StylistForecastCodePrefixRule)(nil)

func (s *StylistForecastCodePrefixRule) Check(item *StylistForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StylistForecastRequiredVendorIDRule struct {
	Message string
}

var _ StylistForecastRule = (*StylistForecastRequiredVendorIDRule)(nil)

func (s *StylistForecastRequiredVendorIDRule) Check(item *StylistForecast) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// StylistForecastValidator runs every rule of a stylist forecast.
type StylistForecastValidator struct {
	Rules []StylistForecastRule
}

func (s *StylistForecastValidator) Validate(item *StylistForecast) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StylistForecastValidator) RequireValid(item *StylistForecast) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistForecastValidator) ValidateAll(items []*StylistForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistForecastValidator() *StylistForecastValidator {
	return &StylistForecastValidator{
		Rules: []StylistForecastRule{
			&StylistForecastTitleLengthRule{MaxLength: 255},
			&StylistForecastVisibleGuardRule{Limit: 3.5},
			&StylistForecastRequiredTitleRule{Message: "stylist forecast needs this field"},
			&StylistForecastCodePrefixRule{Prefix: "Q"},
			&StylistForecastRequiredVendorIDRule{Message: "stylist forecast needs a value"},
		},
	}
}

// StylistForecastFactor is one step of the stylist forecast calculation.
type StylistForecastFactor interface {
	Describe() string
	Adjust(item *StylistForecast, value float64) float64
}

type StylistForecastCapacityOffsetAdjuster struct {
	Weight float64
}

var _ StylistForecastFactor = (*StylistForecastCapacityOffsetAdjuster)(nil)

func (s *StylistForecastCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", s.Weight)
}

func (s *StylistForecastCapacityOffsetAdjuster) Adjust(item *StylistForecast, value float64) float64 {
	return value + float64(item.Capacity)*s.Weight
}

type FlaggedStylistForecastAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistForecastFactor = (*FlaggedStylistForecastAdjuster)(nil)

func (f *FlaggedStylistForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistForecastAdjuster) Adjust(item *StylistForecast, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapStylistForecastAdjuster struct {
	Cap float64
}

var _ StylistForecastFactor = (*CapStylistForecastAdjuster)(nil)

func (c *CapStylistForecastAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStylistForecastAdjuster) Adjust(item *StylistForecast, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingStylistForecastAdjuster struct {
	Step float64
}

var _ StylistForecastFactor = (*RoundingStylistForecastAdjuster)(nil)

func (r *RoundingStylistForecastAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStylistForecastAdjuster) Adjust(item *StylistForecast, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CategoryStylistForecastAdjuster struct {
	Factors map[string]float64
}

var _ StylistForecastFactor = (*CategoryStylistForecastAdjuster)(nil)

func (c *CategoryStylistForecastAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryStylistForecastAdjuster) Adjust(item *StylistForecast, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// StylistForecastEngine runs the stylist forecast steps in order and keeps a trace of each.
type StylistForecastEngine struct {
	Steps   []StylistForecastFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistForecastEngine) Compute(item *StylistForecast) float64 {
	current := item.WeightedTotal()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *StylistForecastEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistForecastEngine) EvaluateAll(items []*StylistForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStylistForecastEngine(flagsValue *flags.Registry) *StylistForecastEngine {
	return &StylistForecastEngine{
		Steps: []StylistForecastFactor{
			&StylistForecastCapacityOffsetAdjuster{Weight: 1.63},
			&FlaggedStylistForecastAdjuster{Flags: flagsValue, Flag: "stylist-forecast-batched", Percent: 2.1},
			&CapStylistForecastAdjuster{Cap: 49633.0},
			&RoundingStylistForecastAdjuster{Step: 0.5},
			&CategoryStylistForecastAdjuster{Factors: map[string]float64{"north": 0.84, "west": 1.02}},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 34277.9,
	}
}

// StylistForecastView how screens and exports show a stylist forecast.
type StylistForecastView struct {
	Code         string
	Title        string
	Visible      string
	MarginRate   string
	AmountText   string
	VendorIDText string
	Capacity     string
	CategoryText string
	StatusLabel  string
}

func ToStylistForecastView(item *StylistForecast) *StylistForecastView {
	return &StylistForecastView{
		Code:         text.Truncate(item.Code, 120),
		Title:        item.Title,
		Visible:      fmt.Sprintf("%v", item.Visible),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		AmountText:   strconv.FormatFloat(item.Amount, 'f', 2, 64),
		VendorIDText: text.Truncate(item.VendorID, 80),
		Capacity:     strconv.Itoa(item.Capacity),
		CategoryText: item.Category,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStylistForecastViews(items []*StylistForecast) []*StylistForecastView {
	views := []*StylistForecastView{}
	for _, item := range items {
		views = append(views, ToStylistForecastView(item))
	}
	return views
}

func SumStylistForecastView(view *StylistForecastView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return parsedMarginRate + parsedAmount + float64(parsedCapacity), nil
}

// NormalizeStylistForecastCode puts a stylist forecast code in its canonical SF- form.
func NormalizeStylistForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SF-") {
		return clean
	}
	return fmt.Sprintf("SF-%v", strings.ReplaceAll(clean, " ", "-"))
}

func StylistForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func StylistForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
