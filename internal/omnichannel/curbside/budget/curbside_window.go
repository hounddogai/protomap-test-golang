package budget

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CurbsideWindowStatus where a curbside window is in its life cycle.
type CurbsideWindowStatus string

const (
	CurbsideWindowStatusOpen     CurbsideWindowStatus = "open"
	CurbsideWindowStatusInReview CurbsideWindowStatus = "in_review"
	CurbsideWindowStatusResolved CurbsideWindowStatus = "resolved"
	CurbsideWindowStatusReopened CurbsideWindowStatus = "reopened"
	CurbsideWindowStatusArchived CurbsideWindowStatus = "archived"
)

// CurbsideWindow is the record of a curbside window and its current status.
type CurbsideWindow struct {
	Code       string
	Name       string
	Checksum   string
	MarginRate float64
	Attempts   int
	ExpiresAt  int
	FloorValue float64
	Status     CurbsideWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideWindow) IsTerminal() bool {
	switch c.Status {
	case CurbsideWindowStatusArchived:
		return true
	}
	return false
}

func (c *CurbsideWindow) CanMoveTo(next CurbsideWindowStatus) bool {
	switch c.Status {
	case CurbsideWindowStatusOpen:
		return next == CurbsideWindowStatusArchived
	case CurbsideWindowStatusInReview:
		return next == CurbsideWindowStatusArchived
	case CurbsideWindowStatusResolved:
		return next == CurbsideWindowStatusReopened
	case CurbsideWindowStatusReopened:
		return next == CurbsideWindowStatusArchived
	}
	return false
}

func (c *CurbsideWindow) MoveTo(next CurbsideWindowStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside window %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *CurbsideWindow) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *CurbsideWindow) AdjustedExposure() float64 {
	return math.Round((c.MarginRate+float64(c.ExpiresAt))*100) / 100
}

func (c *CurbsideWindow) Copy() *CurbsideWindow {
	return &CurbsideWindow{
		Code:       c.Code,
		Name:       c.Name,
		Checksum:   c.Checksum,
		MarginRate: c.MarginRate,
		Attempts:   c.Attempts,
		ExpiresAt:  c.ExpiresAt,
		FloorValue: c.FloorValue,
		Status:     c.Status,
	}
}

func (c *CurbsideWindow) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCurbsideWindow starts a curbside window in status open.
func NewCurbsideWindow(code string, name string) *CurbsideWindow {
	return &CurbsideWindow{
		Code:       code,
		Name:       name,
		Checksum:   "",
		MarginRate: 0.0,
		Attempts:   0,
		ExpiresAt:  0,
		FloorValue: 0.0,
		Status:     CurbsideWindowStatusOpen,
	}
}

// CurbsideWindowRule is a rule a curbside window must pass. Check returns its problems, or none.
type CurbsideWindowRule interface {
	Check(item *CurbsideWindow) []string
}

type CurbsideWindowCodeLengthRule struct {
	MaxLength int
}

var _ CurbsideWindowRule = (*CurbsideWindowCodeLengthRule)(nil)

func (c *CurbsideWindowCodeLengthRule) Check(item *CurbsideWindow) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideWindowExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ CurbsideWindowRule = (*CurbsideWindowExpiresAtRangeRule)(nil)

func (c *CurbsideWindowExpiresAtRangeRule) Check(item *CurbsideWindow) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, c.Max))
	}
	return problems
}

type CurbsideWindowMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ CurbsideWindowRule = (*CurbsideWindowMarginRateRangeRule)(nil)

func (c *CurbsideWindowMarginRateRangeRule) Check(item *CurbsideWindow) []string {
	value := item.MarginRate
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, c.Max))
	}
	return problems
}

type CurbsideWindowNameLengthRule struct {
	MaxLength int
}

var _ CurbsideWindowRule = (*CurbsideWindowNameLengthRule)(nil)

func (c *CurbsideWindowNameLengthRule) Check(item *CurbsideWindow) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideWindowFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ CurbsideWindowRule = (*CurbsideWindowFloorValueRangeRule)(nil)

func (c *CurbsideWindowFloorValueRangeRule) Check(item *CurbsideWindow) []string {
	value := item.FloorValue
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, c.Max))
	}
	return problems
}

// CurbsideWindowValidator runs every rule of a curbside window.
type CurbsideWindowValidator struct {
	Rules []CurbsideWindowRule
}

func (c *CurbsideWindowValidator) Validate(item *CurbsideWindow) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CurbsideWindowValidator) RequireValid(item *CurbsideWindow) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideWindowValidator) ValidateAll(items []*CurbsideWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideWindowValidator() *CurbsideWindowValidator {
	return &CurbsideWindowValidator{
		Rules: []CurbsideWindowRule{
			&CurbsideWindowCodeLengthRule{MaxLength: 64},
			&CurbsideWindowExpiresAtRangeRule{Min: 32, Max: 86400},
			&CurbsideWindowMarginRateRangeRule{Min: 8.7, Max: 180.5},
			&CurbsideWindowNameLengthRule{MaxLength: 255},
			&CurbsideWindowFloorValueRangeRule{Min: 6.3, Max: 500.1},
		},
	}
}

// CurbsideWindowFactor is one step of the curbside window calculation.
type CurbsideWindowFactor interface {
	Describe() string
	Adjust(item *CurbsideWindow, value float64) float64
}

type CapCurbsideWindowAdjuster struct {
	Cap float64
}

var _ CurbsideWindowFactor = (*CapCurbsideWindowAdjuster)(nil)

func (c *CapCurbsideWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCurbsideWindowAdjuster) Adjust(item *CurbsideWindow, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedCurbsideWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CurbsideWindowFactor = (*FlaggedCurbsideWindowAdjuster)(nil)

func (f *FlaggedCurbsideWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCurbsideWindowAdjuster) Adjust(item *CurbsideWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingCurbsideWindowAdjuster struct {
	Step float64
}

var _ CurbsideWindowFactor = (*RoundingCurbsideWindowAdjuster)(nil)

func (r *RoundingCurbsideWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCurbsideWindowAdjuster) Adjust(item *CurbsideWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumCurbsideWindowAdjuster struct {
	Minimum float64
}

var _ CurbsideWindowFactor = (*MinimumCurbsideWindowAdjuster)(nil)

func (m *MinimumCurbsideWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCurbsideWindowAdjuster) Adjust(item *CurbsideWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CurbsideWindowEngine runs the curbside window steps in order and keeps a trace of each.
type CurbsideWindowEngine struct {
	Steps   []CurbsideWindowFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CurbsideWindowEngine) Compute(item *CurbsideWindow) float64 {
	current := item.AdjustedExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CurbsideWindowEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CurbsideWindowEngine) EvaluateAll(items []*CurbsideWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCurbsideWindowEngine(flagsValue *flags.Registry) *CurbsideWindowEngine {
	return &CurbsideWindowEngine{
		Steps: []CurbsideWindowFactor{
			&CapCurbsideWindowAdjuster{Cap: 34393.0},
			&FlaggedCurbsideWindowAdjuster{Flags: flagsValue, Flag: "curbside-window-default", Percent: 4.8},
			&RoundingCurbsideWindowAdjuster{Step: 0.05},
			&MinimumCurbsideWindowAdjuster{Minimum: 22.2},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 93247.7,
	}
}

// CurbsideWindowView how screens and exports show a curbside window.
type CurbsideWindowView struct {
	Code           string
	Name           string
	ChecksumText   string
	MarginRateText string
	AttemptsText   string
	ExpiresAt      string
	FloorValueText string
	StatusLabel    string
}

func ToCurbsideWindowView(item *CurbsideWindow) *CurbsideWindowView {
	return &CurbsideWindowView{
		Code:           text.Truncate(item.Code, 64),
		Name:           item.Name,
		ChecksumText:   item.Checksum,
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		AttemptsText:   strconv.Itoa(item.Attempts),
		ExpiresAt:      strconv.Itoa(item.ExpiresAt),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideWindowViews(items []*CurbsideWindow) []*CurbsideWindowView {
	views := []*CurbsideWindowView{}
	for _, item := range items {
		views = append(views, ToCurbsideWindowView(item))
	}
	return views
}

func SumCurbsideWindowView(view *CurbsideWindowView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return parsedMarginRate + float64(parsedAttempts) + float64(parsedExpiresAt), nil
}

// ClassifyCurbsideWindow names the band a curbside window score falls in.
func ClassifyCurbsideWindow(score float64) string {
	if score < 27.9 {
		return "medium"
	}
	if score < 53.9 {
		return "elevated"
	}
	return "high"
}

// CurbsideWindowBudgetFit counts how many amounts fit in a budget of 2479.0, in order.
func CurbsideWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 2479.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
