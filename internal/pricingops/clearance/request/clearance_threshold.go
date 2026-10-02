package request

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceThresholdStatus where a clearance threshold is in its life cycle.
type ClearanceThresholdStatus string

const (
	ClearanceThresholdStatusDraft     ClearanceThresholdStatus = "draft"
	ClearanceThresholdStatusPending   ClearanceThresholdStatus = "pending"
	ClearanceThresholdStatusActive    ClearanceThresholdStatus = "active"
	ClearanceThresholdStatusSuspended ClearanceThresholdStatus = "suspended"
	ClearanceThresholdStatusClosed    ClearanceThresholdStatus = "closed"
)

// ClearanceThreshold is a clearance threshold. Its code is unique within a tenant.
type ClearanceThreshold struct {
	Code       string
	Title      string
	Archived   bool
	Minimum    float64
	ExpiresAt  int
	BasketSize int
	Checksum   string
	Tags       []string
	Country    string
	Status     ClearanceThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceThreshold) IsTerminal() bool {
	switch c.Status {
	case ClearanceThresholdStatusClosed:
		return true
	}
	return false
}

func (c *ClearanceThreshold) CanMoveTo(next ClearanceThresholdStatus) bool {
	switch c.Status {
	case ClearanceThresholdStatusDraft:
		switch next {
		case ClearanceThresholdStatusSuspended:
			return true
		}
		return false
	case ClearanceThresholdStatusPending:
		return next == ClearanceThresholdStatusActive
	case ClearanceThresholdStatusActive:
		switch next {
		case ClearanceThresholdStatusSuspended, ClearanceThresholdStatusClosed:
			return true
		}
		return false
	case ClearanceThresholdStatusSuspended:
		return next == ClearanceThresholdStatusClosed
	}
	return false
}

func (c *ClearanceThreshold) MoveTo(next ClearanceThresholdStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance threshold %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *ClearanceThreshold) Label() string {
	return fmt.Sprintf("%v %v", "clearance threshold", c.Code)
}

func (c *ClearanceThreshold) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *ClearanceThreshold) NetTotal() float64 {
	return math.Round(float64(c.BasketSize)*c.Minimum*100) / 100
}

func (c *ClearanceThreshold) Copy() *ClearanceThreshold {
	return &ClearanceThreshold{
		Code:       c.Code,
		Title:      c.Title,
		Archived:   c.Archived,
		Minimum:    c.Minimum,
		ExpiresAt:  c.ExpiresAt,
		BasketSize: c.BasketSize,
		Checksum:   c.Checksum,
		Tags:       c.Tags,
		Country:    c.Country,
		Status:     c.Status,
	}
}

func (c *ClearanceThreshold) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewClearanceThreshold starts a clearance threshold in status draft.
func NewClearanceThreshold(code string, title string) *ClearanceThreshold {
	return &ClearanceThreshold{
		Code:       code,
		Title:      title,
		Archived:   false,
		Minimum:    0.0,
		ExpiresAt:  0,
		BasketSize: 0,
		Checksum:   "",
		Tags:       []string{},
		Country:    "",
		Status:     ClearanceThresholdStatusDraft,
	}
}

// ClearanceThresholdRule is a rule a clearance threshold must pass. Check returns its problems, or none.
type ClearanceThresholdRule interface {
	Check(item *ClearanceThreshold) []string
}

type ClearanceThresholdBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ ClearanceThresholdRule = (*ClearanceThresholdBasketSizeRangeRule)(nil)

func (c *ClearanceThresholdBasketSizeRangeRule) Check(item *ClearanceThreshold) []string {
	value := item.BasketSize
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClearanceThresholdArchivedGuardRule struct {
	Limit float64
}

var _ ClearanceThresholdRule = (*ClearanceThresholdArchivedGuardRule)(nil)

func (c *ClearanceThresholdArchivedGuardRule) Check(item *ClearanceThreshold) []string {
	if item.Archived && item.Minimum > c.Limit {
		return []string{fmt.Sprintf("minimum %v exceeds %v while archived", item.Minimum, c.Limit)}
	}
	return []string{}
}

type ClearanceThresholdCodeLengthRule struct {
	MaxLength int
}

var _ ClearanceThresholdRule = (*ClearanceThresholdCodeLengthRule)(nil)

func (c *ClearanceThresholdCodeLengthRule) Check(item *ClearanceThreshold) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceThresholdRequiredCountryRule struct {
	Message string
}

var _ ClearanceThresholdRule = (*ClearanceThresholdRequiredCountryRule)(nil)

func (c *ClearanceThresholdRequiredCountryRule) Check(item *ClearanceThreshold) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceThresholdRequiredChecksumRule struct {
	Message string
}

var _ ClearanceThresholdRule = (*ClearanceThresholdRequiredChecksumRule)(nil)

func (c *ClearanceThresholdRequiredChecksumRule) Check(item *ClearanceThreshold) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ClearanceThresholdValidator runs every rule of a clearance threshold.
type ClearanceThresholdValidator struct {
	Rules []ClearanceThresholdRule
}

func (c *ClearanceThresholdValidator) Validate(item *ClearanceThreshold) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClearanceThresholdValidator) RequireValid(item *ClearanceThreshold) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceThresholdValidator) ValidateAll(items []*ClearanceThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceThresholdValidator() *ClearanceThresholdValidator {
	return &ClearanceThresholdValidator{
		Rules: []ClearanceThresholdRule{
			&ClearanceThresholdBasketSizeRangeRule{Min: 120, Max: 255},
			&ClearanceThresholdArchivedGuardRule{Limit: 0.4},
			&ClearanceThresholdCodeLengthRule{MaxLength: 3600},
			&ClearanceThresholdRequiredCountryRule{Message: "clearance threshold needs this field"},
			&ClearanceThresholdRequiredChecksumRule{Message: "clearance threshold needs this field"},
		},
	}
}

// ClearanceThresholdModifier is one step of the clearance threshold calculation.
type ClearanceThresholdModifier interface {
	Describe() string
	Adjust(item *ClearanceThreshold, value float64) float64
}

type PercentClearanceThresholdAdjuster struct {
	Percent float64
}

var _ ClearanceThresholdModifier = (*PercentClearanceThresholdAdjuster)(nil)

func (p *PercentClearanceThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClearanceThresholdAdjuster) Adjust(item *ClearanceThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingClearanceThresholdAdjuster struct {
	Step float64
}

var _ ClearanceThresholdModifier = (*RoundingClearanceThresholdAdjuster)(nil)

func (r *RoundingClearanceThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClearanceThresholdAdjuster) Adjust(item *ClearanceThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredClearanceThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClearanceThresholdModifier = (*TieredClearanceThresholdAdjuster)(nil)

func (tcta *TieredClearanceThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcta.Bounds))
}

func (tcta *TieredClearanceThresholdAdjuster) Adjust(item *ClearanceThreshold, value float64) float64 {
	for index := range len(tcta.Bounds) {
		if value <= tcta.Bounds[index] && index < len(tcta.Rates) {
			return value * tcta.Rates[index]
		}
	}
	return value
}

type ClearanceThresholdBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ ClearanceThresholdModifier = (*ClearanceThresholdBasketSizeOffsetAdjuster)(nil)

func (c *ClearanceThresholdBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", c.Weight)
}

func (c *ClearanceThresholdBasketSizeOffsetAdjuster) Adjust(item *ClearanceThreshold, value float64) float64 {
	return value + float64(item.BasketSize)*c.Weight
}

// ClearanceThresholdEngine runs the clearance threshold steps in order and keeps a trace of each.
type ClearanceThresholdEngine struct {
	Steps   []ClearanceThresholdModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceThresholdEngine) Run(item *ClearanceThreshold) float64 {
	current := item.NetTotal()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ClearanceThresholdEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceThresholdEngine) EvaluateAll(items []*ClearanceThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultClearanceThresholdEngine() *ClearanceThresholdEngine {
	return &ClearanceThresholdEngine{
		Steps: []ClearanceThresholdModifier{
			&PercentClearanceThresholdAdjuster{Percent: -15.9},
			&RoundingClearanceThresholdAdjuster{Step: 0.05},
			&TieredClearanceThresholdAdjuster{
				Bounds: []float64{1256.0, 1448.0, 1820.0, 7988.0},
				Rates:  []float64{1.01, 0.94, 1.0, 1.11},
			},
			&ClearanceThresholdBasketSizeOffsetAdjuster{Weight: 1.26},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 72969.8,
	}
}

// ClearanceThresholdView how screens and exports show a clearance threshold.
type ClearanceThresholdView struct {
	CodeText    string
	Title       string
	Archived    string
	Minimum     string
	ExpiresAt   string
	BasketSize  string
	Checksum    string
	Country     string
	StatusLabel string
}

func ToClearanceThresholdView(item *ClearanceThreshold) *ClearanceThresholdView {
	return &ClearanceThresholdView{
		CodeText:    item.Code,
		Title:       text.Truncate(item.Title, 64),
		Archived:    fmt.Sprintf("%v", item.Archived),
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		BasketSize:  strconv.Itoa(item.BasketSize),
		Checksum:    item.Checksum,
		Country:     item.Country,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceThresholdViews(items []*ClearanceThreshold) []*ClearanceThresholdView {
	views := []*ClearanceThresholdView{}
	for _, item := range items {
		views = append(views, ToClearanceThresholdView(item))
	}
	return views
}

func SumClearanceThresholdView(view *ClearanceThresholdView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedMinimum + float64(parsedExpiresAt) + float64(parsedBasketSize), nil
}

func ClearanceThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeClearanceThreshold runs the default retry policy against a probe that succeeds late.
func ProbeClearanceThreshold() int {
	policy := retry.DefaultPolicy("clearance-threshold")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClearanceThresholdBudgetFit counts how many amounts fit in a budget of 43934.0, in order.
func ClearanceThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 43934.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeClearanceThresholdCode puts a clearance threshold code in its canonical CT- form.
func NormalizeClearanceThresholdCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CT-") {
		return clean
	}
	return fmt.Sprintf("CT-%v", strings.ReplaceAll(clean, " ", "-"))
}
