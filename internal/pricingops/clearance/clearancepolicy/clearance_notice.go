package clearancepolicy

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceNoticeStatus where a clearance notice is in its life cycle.
type ClearanceNoticeStatus string

const (
	ClearanceNoticeStatusOpen     ClearanceNoticeStatus = "open"
	ClearanceNoticeStatusInReview ClearanceNoticeStatus = "in_review"
	ClearanceNoticeStatusResolved ClearanceNoticeStatus = "resolved"
	ClearanceNoticeStatusReopened ClearanceNoticeStatus = "reopened"
	ClearanceNoticeStatusArchived ClearanceNoticeStatus = "archived"
)

// ClearanceNotice is a clearance notice as the clearance team keeps it.
type ClearanceNotice struct {
	Code       string
	Name       string
	FloorValue float64
	Budget     float64
	UpdatedAt  int
	Channel    string
	Attempts   int
	Country    string
	Status     ClearanceNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceNotice) IsTerminal() bool {
	switch c.Status {
	case ClearanceNoticeStatusArchived:
		return true
	}
	return false
}

func (c *ClearanceNotice) CanMoveTo(next ClearanceNoticeStatus) bool {
	switch c.Status {
	case ClearanceNoticeStatusOpen:
		return next == ClearanceNoticeStatusResolved
	case ClearanceNoticeStatusInReview:
		switch next {
		case ClearanceNoticeStatusReopened:
			return true
		}
		return false
	case ClearanceNoticeStatusResolved:
		return next == ClearanceNoticeStatusReopened || next == ClearanceNoticeStatusArchived
	case ClearanceNoticeStatusReopened:
		return next == ClearanceNoticeStatusArchived
	}
	return false
}

func (c *ClearanceNotice) MoveTo(next ClearanceNoticeStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance notice %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *ClearanceNotice) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Name)
}

func (c *ClearanceNotice) AdjustedTotal() float64 {
	return math.Round((c.FloorValue-float64(c.UpdatedAt))*100) / 100
}

func (c *ClearanceNotice) Copy() *ClearanceNotice {
	return &ClearanceNotice{
		Code:       c.Code,
		Name:       c.Name,
		FloorValue: c.FloorValue,
		Budget:     c.Budget,
		UpdatedAt:  c.UpdatedAt,
		Channel:    c.Channel,
		Attempts:   c.Attempts,
		Country:    c.Country,
		Status:     c.Status,
	}
}

func (c *ClearanceNotice) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewClearanceNotice starts a clearance notice in status open.
func NewClearanceNotice(code string, name string) *ClearanceNotice {
	return &ClearanceNotice{
		Code:       code,
		Name:       name,
		FloorValue: 0.0,
		Budget:     0.0,
		UpdatedAt:  0,
		Channel:    "",
		Attempts:   0,
		Country:    "",
		Status:     ClearanceNoticeStatusOpen,
	}
}

// ClearanceNoticeRule is a rule a clearance notice must pass. Check returns its problems, or none.
type ClearanceNoticeRule interface {
	Check(item *ClearanceNotice) []string
}

type ClearanceNoticeNameLengthRule struct {
	MaxLength int
}

var _ ClearanceNoticeRule = (*ClearanceNoticeNameLengthRule)(nil)

func (c *ClearanceNoticeNameLengthRule) Check(item *ClearanceNotice) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceNoticeRequiredNameRule struct {
	Message string
}

var _ ClearanceNoticeRule = (*ClearanceNoticeRequiredNameRule)(nil)

func (c *ClearanceNoticeRequiredNameRule) Check(item *ClearanceNotice) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceNoticeUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ ClearanceNoticeRule = (*ClearanceNoticeUpdatedAtRangeRule)(nil)

func (c *ClearanceNoticeUpdatedAtRangeRule) Check(item *ClearanceNotice) []string {
	value := item.UpdatedAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClearanceNoticeCountryLengthRule struct {
	MaxLength int
}

var _ ClearanceNoticeRule = (*ClearanceNoticeCountryLengthRule)(nil)

func (c *ClearanceNoticeCountryLengthRule) Check(item *ClearanceNotice) []string {
	size := len(item.Country)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClearanceNoticeValidator runs every rule of a clearance notice.
type ClearanceNoticeValidator struct {
	Rules []ClearanceNoticeRule
}

func (c *ClearanceNoticeValidator) Validate(item *ClearanceNotice) []string {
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

func (c *ClearanceNoticeValidator) RequireValid(item *ClearanceNotice) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceNoticeValidator) ValidateAll(items []*ClearanceNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceNoticeValidator() *ClearanceNoticeValidator {
	return &ClearanceNoticeValidator{
		Rules: []ClearanceNoticeRule{
			&ClearanceNoticeNameLengthRule{MaxLength: 80},
			&ClearanceNoticeRequiredNameRule{Message: "clearance notice needs a value"},
			&ClearanceNoticeUpdatedAtRangeRule{Min: 32, Max: 255},
			&ClearanceNoticeCountryLengthRule{MaxLength: 80},
		},
	}
}

// ClearanceNoticeAdjuster is one step of the clearance notice calculation.
type ClearanceNoticeAdjuster interface {
	Describe() string
	Adjust(item *ClearanceNotice, value float64) float64
}

type TieredClearanceNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClearanceNoticeAdjuster = (*TieredClearanceNoticeAdjuster)(nil)

func (tcna *TieredClearanceNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcna.Bounds))
}

func (tcna *TieredClearanceNoticeAdjuster) Adjust(item *ClearanceNotice, value float64) float64 {
	for index := range len(tcna.Bounds) {
		if value <= tcna.Bounds[index] && index < len(tcna.Rates) {
			return value * tcna.Rates[index]
		}
	}
	return value
}

type CapClearanceNoticeAdjuster struct {
	Cap float64
}

var _ ClearanceNoticeAdjuster = (*CapClearanceNoticeAdjuster)(nil)

func (c *CapClearanceNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClearanceNoticeAdjuster) Adjust(item *ClearanceNotice, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumClearanceNoticeAdjuster struct {
	Minimum float64
}

var _ ClearanceNoticeAdjuster = (*MinimumClearanceNoticeAdjuster)(nil)

func (m *MinimumClearanceNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClearanceNoticeAdjuster) Adjust(item *ClearanceNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ChannelClearanceNoticeAdjuster struct {
	Factors map[string]float64
}

var _ ClearanceNoticeAdjuster = (*ChannelClearanceNoticeAdjuster)(nil)

func (c *ChannelClearanceNoticeAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelClearanceNoticeAdjuster) Adjust(item *ClearanceNotice, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ClearanceNoticeEngine runs the clearance notice steps in order and keeps a trace of each.
type ClearanceNoticeEngine struct {
	Steps   []ClearanceNoticeAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceNoticeEngine) Price(item *ClearanceNotice) float64 {
	current := item.AdjustedTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClearanceNoticeEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceNoticeEngine) EvaluateAll(items []*ClearanceNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultClearanceNoticeEngine() *ClearanceNoticeEngine {
	return &ClearanceNoticeEngine{
		Steps: []ClearanceNoticeAdjuster{
			&TieredClearanceNoticeAdjuster{Bounds: []float64{3124.0, 7903.0}, Rates: []float64{1.11, 0.89}},
			&CapClearanceNoticeAdjuster{Cap: 32965.0},
			&MinimumClearanceNoticeAdjuster{Minimum: 5.6},
			&ChannelClearanceNoticeAdjuster{Factors: map[string]float64{"south": 0.87}},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 77986.3,
	}
}

// ClearanceNoticeView how screens and exports show a clearance notice.
type ClearanceNoticeView struct {
	Code          string
	Name          string
	FloorValue    string
	Budget        string
	UpdatedAtText string
	ChannelText   string
	Attempts      string
	Country       string
	StatusLabel   string
}

func ToClearanceNoticeView(item *ClearanceNotice) *ClearanceNoticeView {
	return &ClearanceNoticeView{
		Code:          item.Code,
		Name:          text.Truncate(item.Name, 64),
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		ChannelText:   text.Truncate(item.Channel, 40),
		Attempts:      strconv.Itoa(item.Attempts),
		Country:       item.Country,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceNoticeViews(items []*ClearanceNotice) []*ClearanceNoticeView {
	views := []*ClearanceNoticeView{}
	for _, item := range items {
		views = append(views, ToClearanceNoticeView(item))
	}
	return views
}

func SumClearanceNoticeView(view *ClearanceNoticeView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedFloorValue + parsedBudget + float64(parsedUpdatedAt), nil
}

// ClearanceNoticeReport totals of clearance notices by channel.
type ClearanceNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceNoticeReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"channel", "count", "total", "share"})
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

func BuildClearanceNoticeReport(title string, items []*ClearanceNotice, clockValue clock.Clock) *ClearanceNoticeReport {
	groups := collections.GroupBy(items, func(entry *ClearanceNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClearanceNotice) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ClearanceNoticeReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyClearanceNotice names the band a clearance notice score falls in.
func ClassifyClearanceNotice(score float64) string {
	if score < 23.2 {
		return "high"
	}
	if score < 32.1 {
		return "medium"
	}
	if score < 44.0 {
		return "ok"
	}
	if score < 88.6 {
		return "watch"
	}
	return "low"
}

// ClearanceNoticeBudgetFit counts how many amounts fit in a budget of 60873.0, in order.
func ClearanceNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60873.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ClearanceNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func ClearanceNoticeSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
