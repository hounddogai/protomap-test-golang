// Package digest holds the clearance digest records of pricingops's clearance work, and the rules, stores,
// and calculations around them.
package digest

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

// ClearanceDigestStatus where a clearance digest is in its life cycle.
type ClearanceDigestStatus string

const (
	ClearanceDigestStatusOpen     ClearanceDigestStatus = "open"
	ClearanceDigestStatusInReview ClearanceDigestStatus = "in_review"
	ClearanceDigestStatusResolved ClearanceDigestStatus = "resolved"
	ClearanceDigestStatusReopened ClearanceDigestStatus = "reopened"
	ClearanceDigestStatusArchived ClearanceDigestStatus = "archived"
)

// ClearanceDigest is one clearance digest, with what the planners need to act on it.
type ClearanceDigest struct {
	Code      string
	Title     string
	ShelfCode string
	Attempts  int
	Channel   string
	Currency  string
	Budget    float64
	TaxCode   string
	Name      string
	Status    ClearanceDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceDigest) IsTerminal() bool {
	switch c.Status {
	case ClearanceDigestStatusArchived:
		return true
	}
	return false
}

func (c *ClearanceDigest) CanMoveTo(next ClearanceDigestStatus) bool {
	switch c.Status {
	case ClearanceDigestStatusOpen:
		return next == ClearanceDigestStatusResolved || next == ClearanceDigestStatusArchived
	case ClearanceDigestStatusInReview:
		switch next {
		case ClearanceDigestStatusResolved:
			return true
		}
		return false
	case ClearanceDigestStatusResolved:
		return next == ClearanceDigestStatusReopened || next == ClearanceDigestStatusArchived
	case ClearanceDigestStatusReopened:
		return next == ClearanceDigestStatusArchived
	}
	return false
}

func (c *ClearanceDigest) MoveTo(next ClearanceDigestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance digest %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceDigest) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *ClearanceDigest) ProjectedLoad() float64 {
	return math.Round(float64(c.Attempts)*c.Budget*100) / 100
}

func (c *ClearanceDigest) Copy() *ClearanceDigest {
	return &ClearanceDigest{
		Code:      c.Code,
		Title:     c.Title,
		ShelfCode: c.ShelfCode,
		Attempts:  c.Attempts,
		Channel:   c.Channel,
		Currency:  c.Currency,
		Budget:    c.Budget,
		TaxCode:   c.TaxCode,
		Name:      c.Name,
		Status:    c.Status,
	}
}

func (c *ClearanceDigest) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewClearanceDigest starts a clearance digest in status open.
func NewClearanceDigest(code string, title string) *ClearanceDigest {
	return &ClearanceDigest{
		Code:      code,
		Title:     title,
		ShelfCode: "",
		Attempts:  0,
		Channel:   "",
		Currency:  "",
		Budget:    0.0,
		TaxCode:   "",
		Name:      "",
		Status:    ClearanceDigestStatusOpen,
	}
}

// ClearanceDigestRule is a rule a clearance digest must pass. Check returns its problems, or none.
type ClearanceDigestRule interface {
	Check(item *ClearanceDigest) []string
}

type ClearanceDigestCodePrefixRule struct {
	Prefix string
}

var _ ClearanceDigestRule = (*ClearanceDigestCodePrefixRule)(nil)

func (c *ClearanceDigestCodePrefixRule) Check(item *ClearanceDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ClearanceDigestShelfCodeLengthRule struct {
	MaxLength int
}

var _ ClearanceDigestRule = (*ClearanceDigestShelfCodeLengthRule)(nil)

func (c *ClearanceDigestShelfCodeLengthRule) Check(item *ClearanceDigest) []string {
	size := len(item.ShelfCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceDigestCodeLengthRule struct {
	MaxLength int
}

var _ ClearanceDigestRule = (*ClearanceDigestCodeLengthRule)(nil)

func (c *ClearanceDigestCodeLengthRule) Check(item *ClearanceDigest) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceDigestRequiredChannelRule struct {
	Message string
}

var _ ClearanceDigestRule = (*ClearanceDigestRequiredChannelRule)(nil)

func (c *ClearanceDigestRequiredChannelRule) Check(item *ClearanceDigest) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceDigestRequiredTitleRule struct {
	Message string
}

var _ ClearanceDigestRule = (*ClearanceDigestRequiredTitleRule)(nil)

func (c *ClearanceDigestRequiredTitleRule) Check(item *ClearanceDigest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceDigestRequiredCodeRule struct {
	Message string
}

var _ ClearanceDigestRule = (*ClearanceDigestRequiredCodeRule)(nil)

func (c *ClearanceDigestRequiredCodeRule) Check(item *ClearanceDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ClearanceDigestValidator runs every rule of a clearance digest.
type ClearanceDigestValidator struct {
	Rules []ClearanceDigestRule
}

func (c *ClearanceDigestValidator) Validate(item *ClearanceDigest) []string {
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

func (c *ClearanceDigestValidator) RequireValid(item *ClearanceDigest) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceDigestValidator) ValidateAll(items []*ClearanceDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceDigestValidator() *ClearanceDigestValidator {
	return &ClearanceDigestValidator{
		Rules: []ClearanceDigestRule{
			&ClearanceDigestCodePrefixRule{Prefix: "X"},
			&ClearanceDigestShelfCodeLengthRule{MaxLength: 80},
			&ClearanceDigestCodeLengthRule{MaxLength: 120},
			&ClearanceDigestRequiredChannelRule{Message: "clearance digest needs an entry"},
			&ClearanceDigestRequiredTitleRule{Message: "clearance digest needs this field"},
			&ClearanceDigestRequiredCodeRule{Message: "clearance digest needs a value"},
		},
	}
}

// ClearanceDigestAdjuster is one step of the clearance digest calculation.
type ClearanceDigestAdjuster interface {
	Describe() string
	Adjust(item *ClearanceDigest, value float64) float64
}

type ClearanceDigestAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ ClearanceDigestAdjuster = (*ClearanceDigestAttemptsOffsetAdjuster)(nil)

func (c *ClearanceDigestAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", c.Weight)
}

func (c *ClearanceDigestAttemptsOffsetAdjuster) Adjust(item *ClearanceDigest, value float64) float64 {
	return value + float64(item.Attempts)*c.Weight
}

type FlaggedClearanceDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClearanceDigestAdjuster = (*FlaggedClearanceDigestAdjuster)(nil)

func (f *FlaggedClearanceDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClearanceDigestAdjuster) Adjust(item *ClearanceDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentClearanceDigestAdjuster struct {
	Percent float64
}

var _ ClearanceDigestAdjuster = (*PercentClearanceDigestAdjuster)(nil)

func (p *PercentClearanceDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClearanceDigestAdjuster) Adjust(item *ClearanceDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumClearanceDigestAdjuster struct {
	Minimum float64
}

var _ ClearanceDigestAdjuster = (*MinimumClearanceDigestAdjuster)(nil)

func (m *MinimumClearanceDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClearanceDigestAdjuster) Adjust(item *ClearanceDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ClearanceDigestEngine runs the clearance digest steps in order and keeps a trace of each.
type ClearanceDigestEngine struct {
	Steps   []ClearanceDigestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceDigestEngine) Run(item *ClearanceDigest) float64 {
	current := item.ProjectedLoad()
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

func (c *ClearanceDigestEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceDigestEngine) EvaluateAll(items []*ClearanceDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultClearanceDigestEngine(flagsValue *flags.Registry) *ClearanceDigestEngine {
	return &ClearanceDigestEngine{
		Steps: []ClearanceDigestAdjuster{
			&ClearanceDigestAttemptsOffsetAdjuster{Weight: 1.72},
			&FlaggedClearanceDigestAdjuster{Flags: flagsValue, Flag: "clearance-digest-regional", Percent: 1.5},
			&PercentClearanceDigestAdjuster{Percent: 9.2},
			&MinimumClearanceDigestAdjuster{Minimum: 46.4},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 32032.7,
	}
}

// ClearanceDigestView how screens and exports show a clearance digest.
type ClearanceDigestView struct {
	Code         string
	Title        string
	ShelfCode    string
	Attempts     string
	Channel      string
	CurrencyText string
	BudgetText   string
	TaxCode      string
	Name         string
	StatusLabel  string
}

func ToClearanceDigestView(item *ClearanceDigest) *ClearanceDigestView {
	return &ClearanceDigestView{
		Code:         item.Code,
		Title:        item.Title,
		ShelfCode:    item.ShelfCode,
		Attempts:     strconv.Itoa(item.Attempts),
		Channel:      item.Channel,
		CurrencyText: item.Currency,
		BudgetText:   strconv.FormatFloat(item.Budget, 'f', 2, 64),
		TaxCode:      text.Truncate(item.TaxCode, 80),
		Name:         text.Truncate(item.Name, 120),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceDigestViews(items []*ClearanceDigest) []*ClearanceDigestView {
	views := []*ClearanceDigestView{}
	for _, item := range items {
		views = append(views, ToClearanceDigestView(item))
	}
	return views
}

func SumClearanceDigestView(view *ClearanceDigestView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedAttempts) + parsedBudget, nil
}

// ClearanceDigestReport totals of clearance digests by channel.
type ClearanceDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceDigestReport) Render() string {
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

func BuildClearanceDigestReport(title string, items []*ClearanceDigest, clockValue clock.Clock) *ClearanceDigestReport {
	groups := collections.GroupBy(items, func(entry *ClearanceDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClearanceDigest) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &ClearanceDigestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClearanceDigestBudgetFit counts how many amounts fit in a budget of 17991.0, in order.
func ClearanceDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 17991.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyClearanceDigest names the band a clearance digest score falls in.
func ClassifyClearanceDigest(score float64) string {
	if score < 53.6 {
		return "elevated"
	}
	if score < 64.8 {
		return "ok"
	}
	if score < 94.4 {
		return "critical"
	}
	return "medium"
}

func ClearanceDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ClearanceDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
