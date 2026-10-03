package profile

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CurbsideExceptionStatus where a curbside exception is in its life cycle.
type CurbsideExceptionStatus string

const (
	CurbsideExceptionStatusRequested CurbsideExceptionStatus = "requested"
	CurbsideExceptionStatusGranted   CurbsideExceptionStatus = "granted"
	CurbsideExceptionStatusRevoked   CurbsideExceptionStatus = "revoked"
	CurbsideExceptionStatusExpired   CurbsideExceptionStatus = "expired"
)

// CurbsideException is one curbside exception, with what the planners need to act on it.
type CurbsideException struct {
	Code         string
	Name         string
	DiscountRate float64
	Description  string
	Phone        string
	Status       CurbsideExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideException) IsTerminal() bool {
	switch c.Status {
	case CurbsideExceptionStatusExpired:
		return true
	}
	return false
}

func (c *CurbsideException) CanMoveTo(next CurbsideExceptionStatus) bool {
	switch c.Status {
	case CurbsideExceptionStatusRequested:
		return next == CurbsideExceptionStatusRevoked
	case CurbsideExceptionStatusGranted:
		return next == CurbsideExceptionStatusRevoked || next == CurbsideExceptionStatusExpired
	case CurbsideExceptionStatusRevoked:
		switch next {
		case CurbsideExceptionStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CurbsideException) MoveTo(next CurbsideExceptionStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside exception %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CurbsideException) Label() string {
	return fmt.Sprintf("%v %v", "curbside exception", c.Code)
}

func (c *CurbsideException) MeasuredValue() float64 {
	return c.DiscountRate
}

func (c *CurbsideException) Copy() *CurbsideException {
	return &CurbsideException{
		Code:         c.Code,
		Name:         c.Name,
		DiscountRate: c.DiscountRate,
		Description:  c.Description,
		Phone:        c.Phone,
		Status:       c.Status,
	}
}

func (c *CurbsideException) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCurbsideException starts a curbside exception in status requested.
func NewCurbsideException(code string, name string) *CurbsideException {
	return &CurbsideException{
		Code:         code,
		Name:         name,
		DiscountRate: 0.0,
		Description:  "",
		Phone:        "",
		Status:       CurbsideExceptionStatusRequested,
	}
}

// CurbsideExceptionRule is a rule a curbside exception must pass. Check returns its problems, or none.
type CurbsideExceptionRule interface {
	Check(item *CurbsideException) []string
}

type CurbsideExceptionRequiredCodeRule struct {
	Message string
}

var _ CurbsideExceptionRule = (*CurbsideExceptionRequiredCodeRule)(nil)

func (c *CurbsideExceptionRequiredCodeRule) Check(item *CurbsideException) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideExceptionDescriptionLengthRule struct {
	MaxLength int
}

var _ CurbsideExceptionRule = (*CurbsideExceptionDescriptionLengthRule)(nil)

func (c *CurbsideExceptionDescriptionLengthRule) Check(item *CurbsideException) []string {
	size := len(item.Description)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideExceptionAllowedCodeRule struct {
	Allowed []string
}

var _ CurbsideExceptionRule = (*CurbsideExceptionAllowedCodeRule)(nil)

func (c *CurbsideExceptionAllowedCodeRule) Check(item *CurbsideException) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is duplicated", item.Code)}
	}
	return []string{}
}

type CurbsideExceptionPhoneLengthRule struct {
	MaxLength int
}

var _ CurbsideExceptionRule = (*CurbsideExceptionPhoneLengthRule)(nil)

func (c *CurbsideExceptionPhoneLengthRule) Check(item *CurbsideException) []string {
	size := len(item.Phone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CurbsideExceptionValidator runs every rule of a curbside exception.
type CurbsideExceptionValidator struct {
	Rules []CurbsideExceptionRule
}

func (c *CurbsideExceptionValidator) Validate(item *CurbsideException) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CurbsideExceptionValidator) RequireValid(item *CurbsideException) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideExceptionValidator) ValidateAll(items []*CurbsideException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideExceptionValidator() *CurbsideExceptionValidator {
	return &CurbsideExceptionValidator{
		Rules: []CurbsideExceptionRule{
			&CurbsideExceptionRequiredCodeRule{Message: "curbside exception needs an entry"},
			&CurbsideExceptionDescriptionLengthRule{MaxLength: 120},
			&CurbsideExceptionAllowedCodeRule{Allowed: []string{"tiered", "fallback"}},
			&CurbsideExceptionPhoneLengthRule{MaxLength: 86400},
		},
	}
}

// CurbsideExceptionAdjuster is one step of the curbside exception calculation.
type CurbsideExceptionAdjuster interface {
	Describe() string
	Adjust(item *CurbsideException, value float64) float64
}

type FlaggedCurbsideExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CurbsideExceptionAdjuster = (*FlaggedCurbsideExceptionAdjuster)(nil)

func (f *FlaggedCurbsideExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCurbsideExceptionAdjuster) Adjust(item *CurbsideException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NameCurbsideExceptionAdjuster struct {
	Factors map[string]float64
}

var _ CurbsideExceptionAdjuster = (*NameCurbsideExceptionAdjuster)(nil)

func (n *NameCurbsideExceptionAdjuster) Describe() string {
	return "by name"
}

func (n *NameCurbsideExceptionAdjuster) Adjust(item *CurbsideException, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredCurbsideExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CurbsideExceptionAdjuster = (*TieredCurbsideExceptionAdjuster)(nil)

func (tcea *TieredCurbsideExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcea.Bounds))
}

func (tcea *TieredCurbsideExceptionAdjuster) Adjust(item *CurbsideException, value float64) float64 {
	for index := range len(tcea.Bounds) {
		if value <= tcea.Bounds[index] && index < len(tcea.Rates) {
			return value * tcea.Rates[index]
		}
	}
	return value
}

// CurbsideExceptionEngine runs the curbside exception steps in order and keeps a trace of each.
type CurbsideExceptionEngine struct {
	Steps   []CurbsideExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CurbsideExceptionEngine) Compute(item *CurbsideException) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CurbsideExceptionEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CurbsideExceptionEngine) EvaluateAll(items []*CurbsideException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCurbsideExceptionEngine(flagsValue *flags.Registry) *CurbsideExceptionEngine {
	return &CurbsideExceptionEngine{
		Steps: []CurbsideExceptionAdjuster{
			&FlaggedCurbsideExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "curbside-exception-rolling",
				Percent: -2.9,
			},
			&NameCurbsideExceptionAdjuster{
				Factors: map[string]float64{"online": 1.07, "central": 1.23, "retail": 1.17},
			},
			&TieredCurbsideExceptionAdjuster{
				Bounds: []float64{2850.0, 8056.0, 9574.0},
				Rates:  []float64{1.18, 1.17, 1.19},
			},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 89868.8,
	}
}

// CurbsideExceptionView how screens and exports show a curbside exception.
type CurbsideExceptionView struct {
	Code             string
	Name             string
	DiscountRateText string
	Description      string
	PhoneText        string
	StatusLabel      string
}

func ToCurbsideExceptionView(item *CurbsideException) *CurbsideExceptionView {
	return &CurbsideExceptionView{
		Code:             item.Code,
		Name:             item.Name,
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Description:      item.Description,
		PhoneText:        text.Truncate(item.Phone, 80),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideExceptionViews(items []*CurbsideException) []*CurbsideExceptionView {
	views := []*CurbsideExceptionView{}
	for _, item := range items {
		views = append(views, ToCurbsideExceptionView(item))
	}
	return views
}

func SumCurbsideExceptionView(view *CurbsideExceptionView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedDiscountRate, nil
}

// CurbsideExceptionReport totals of curbside exceptions by name.
type CurbsideExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CurbsideExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CurbsideExceptionReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCurbsideExceptionReport(title string, items []*CurbsideException, clockValue clock.Clock) *CurbsideExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &CurbsideExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CurbsideExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.89
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func CurbsideExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
