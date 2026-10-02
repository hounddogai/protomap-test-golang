// Package profile holds the catalog feed profile records of vendorhub's catalog feed work, and the rules,
// stores, and calculations around them.
package profile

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedProfileStatus where a catalog feed profile is in its life cycle.
type CatalogFeedProfileStatus string

const (
	CatalogFeedProfileStatusRequested CatalogFeedProfileStatus = "requested"
	CatalogFeedProfileStatusGranted   CatalogFeedProfileStatus = "granted"
	CatalogFeedProfileStatusRevoked   CatalogFeedProfileStatus = "revoked"
	CatalogFeedProfileStatusExpired   CatalogFeedProfileStatus = "expired"
)

// CatalogFeedProfile is one catalog feed profile, with what the planners need to act on it.
type CatalogFeedProfile struct {
	Code       string
	Label      string
	WindowDays int
	Discount   float64
	BatchSize  int
	Approved   bool
	Score      float64
	PromoCode  string
	StartsAt   int
	Weight     float64
	Status     CatalogFeedProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedProfile) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedProfileStatusExpired:
		return true
	}
	return false
}

func (c *CatalogFeedProfile) CanMoveTo(next CatalogFeedProfileStatus) bool {
	switch c.Status {
	case CatalogFeedProfileStatusRequested:
		return next == CatalogFeedProfileStatusGranted || next == CatalogFeedProfileStatusExpired
	case CatalogFeedProfileStatusGranted:
		switch next {
		case CatalogFeedProfileStatusExpired:
			return true
		}
		return false
	case CatalogFeedProfileStatusRevoked:
		return next == CatalogFeedProfileStatusExpired
	}
	return false
}

func (c *CatalogFeedProfile) MoveTo(next CatalogFeedProfileStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed profile %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *CatalogFeedProfile) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "catalog feed profile", c.Code)
}

func (c *CatalogFeedProfile) NetExposure() float64 {
	return math.Round((c.Discount-float64(c.WindowDays))*100) / 100
}

func (c *CatalogFeedProfile) Copy() *CatalogFeedProfile {
	return &CatalogFeedProfile{
		Code:       c.Code,
		Label:      c.Label,
		WindowDays: c.WindowDays,
		Discount:   c.Discount,
		BatchSize:  c.BatchSize,
		Approved:   c.Approved,
		Score:      c.Score,
		PromoCode:  c.PromoCode,
		StartsAt:   c.StartsAt,
		Weight:     c.Weight,
		Status:     c.Status,
	}
}

func (c *CatalogFeedProfile) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCatalogFeedProfile starts a catalog feed profile in status requested.
func NewCatalogFeedProfile(code string, label string) *CatalogFeedProfile {
	return &CatalogFeedProfile{
		Code:       code,
		Label:      label,
		WindowDays: 0,
		Discount:   0.0,
		BatchSize:  0,
		Approved:   false,
		Score:      0.0,
		PromoCode:  "",
		StartsAt:   0,
		Weight:     0.0,
		Status:     CatalogFeedProfileStatusRequested,
	}
}

// CatalogFeedProfileRule is a rule a catalog feed profile must pass. Check returns its problems, or none.
type CatalogFeedProfileRule interface {
	Check(item *CatalogFeedProfile) []string
}

type CatalogFeedProfileBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ CatalogFeedProfileRule = (*CatalogFeedProfileBatchSizeRangeRule)(nil)

func (c *CatalogFeedProfileBatchSizeRangeRule) Check(item *CatalogFeedProfile) []string {
	value := item.BatchSize
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, c.Max))
	}
	return problems
}

type CatalogFeedProfileCodeLengthRule struct {
	MaxLength int
}

var _ CatalogFeedProfileRule = (*CatalogFeedProfileCodeLengthRule)(nil)

func (c *CatalogFeedProfileCodeLengthRule) Check(item *CatalogFeedProfile) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedProfileCodePrefixRule struct {
	Prefix string
}

var _ CatalogFeedProfileRule = (*CatalogFeedProfileCodePrefixRule)(nil)

func (c *CatalogFeedProfileCodePrefixRule) Check(item *CatalogFeedProfile) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CatalogFeedProfileRequiredCodeRule struct {
	Message string
}

var _ CatalogFeedProfileRule = (*CatalogFeedProfileRequiredCodeRule)(nil)

func (c *CatalogFeedProfileRequiredCodeRule) Check(item *CatalogFeedProfile) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedProfileLabelLengthRule struct {
	MaxLength int
}

var _ CatalogFeedProfileRule = (*CatalogFeedProfileLabelLengthRule)(nil)

func (c *CatalogFeedProfileLabelLengthRule) Check(item *CatalogFeedProfile) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedProfileRequiredPromoCodeRule struct {
	Message string
}

var _ CatalogFeedProfileRule = (*CatalogFeedProfileRequiredPromoCodeRule)(nil)

func (c *CatalogFeedProfileRequiredPromoCodeRule) Check(item *CatalogFeedProfile) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CatalogFeedProfileValidator runs every rule of a catalog feed profile.
type CatalogFeedProfileValidator struct {
	Rules []CatalogFeedProfileRule
}

func (c *CatalogFeedProfileValidator) Validate(item *CatalogFeedProfile) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CatalogFeedProfileValidator) RequireValid(item *CatalogFeedProfile) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedProfileValidator) ValidateAll(items []*CatalogFeedProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedProfileValidator() *CatalogFeedProfileValidator {
	return &CatalogFeedProfileValidator{
		Rules: []CatalogFeedProfileRule{
			&CatalogFeedProfileBatchSizeRangeRule{Min: 16, Max: 3600},
			&CatalogFeedProfileCodeLengthRule{MaxLength: 16},
			&CatalogFeedProfileCodePrefixRule{Prefix: "Q"},
			&CatalogFeedProfileRequiredCodeRule{Message: "catalog feed profile needs a value"},
			&CatalogFeedProfileLabelLengthRule{MaxLength: 3600},
			&CatalogFeedProfileRequiredPromoCodeRule{Message: "catalog feed profile needs an entry"},
		},
	}
}

// CatalogFeedProfileFactor is one step of the catalog feed profile calculation.
type CatalogFeedProfileFactor interface {
	Describe() string
	Adjust(item *CatalogFeedProfile, value float64) float64
}

type MinimumCatalogFeedProfileAdjuster struct {
	Minimum float64
}

var _ CatalogFeedProfileFactor = (*MinimumCatalogFeedProfileAdjuster)(nil)

func (m *MinimumCatalogFeedProfileAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCatalogFeedProfileAdjuster) Adjust(item *CatalogFeedProfile, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedCatalogFeedProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CatalogFeedProfileFactor = (*FlaggedCatalogFeedProfileAdjuster)(nil)

func (f *FlaggedCatalogFeedProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCatalogFeedProfileAdjuster) Adjust(item *CatalogFeedProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelCatalogFeedProfileAdjuster struct {
	Factors map[string]float64
}

var _ CatalogFeedProfileFactor = (*LabelCatalogFeedProfileAdjuster)(nil)

func (l *LabelCatalogFeedProfileAdjuster) Describe() string {
	return "by label"
}

func (l *LabelCatalogFeedProfileAdjuster) Adjust(item *CatalogFeedProfile, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CatalogFeedProfileEngine runs the catalog feed profile steps in order and keeps a trace of each.
type CatalogFeedProfileEngine struct {
	Steps   []CatalogFeedProfileFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedProfileEngine) Compute(item *CatalogFeedProfile) float64 {
	current := item.NetExposure()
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

func (c *CatalogFeedProfileEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedProfileEngine) EvaluateAll(items []*CatalogFeedProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCatalogFeedProfileEngine(flagsValue *flags.Registry) *CatalogFeedProfileEngine {
	return &CatalogFeedProfileEngine{
		Steps: []CatalogFeedProfileFactor{
			&MinimumCatalogFeedProfileAdjuster{Minimum: 21.3},
			&FlaggedCatalogFeedProfileAdjuster{
				Flags:   flagsValue,
				Flag:    "catalog-feed-profile-rolling",
				Percent: -1.0,
			},
			&LabelCatalogFeedProfileAdjuster{
				Factors: map[string]float64{"central": 0.78, "south": 1.29, "east": 0.7},
			},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 98431.3,
	}
}

// CatalogFeedProfileView how screens and exports show a catalog feed profile.
type CatalogFeedProfileView struct {
	CodeText     string
	Label        string
	WindowDays   string
	Discount     string
	BatchSize    string
	Approved     string
	Score        string
	PromoCode    string
	StartsAtText string
	Weight       string
	StatusLabel  string
}

func ToCatalogFeedProfileView(item *CatalogFeedProfile) *CatalogFeedProfileView {
	return &CatalogFeedProfileView{
		CodeText:     item.Code,
		Label:        item.Label,
		WindowDays:   strconv.Itoa(item.WindowDays),
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		BatchSize:    strconv.Itoa(item.BatchSize),
		Approved:     fmt.Sprintf("%v", item.Approved),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		PromoCode:    item.PromoCode,
		StartsAtText: strconv.Itoa(item.StartsAt),
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCatalogFeedProfileViews(items []*CatalogFeedProfile) []*CatalogFeedProfileView {
	views := []*CatalogFeedProfileView{}
	for _, item := range items {
		views = append(views, ToCatalogFeedProfileView(item))
	}
	return views
}

func SumCatalogFeedProfileView(view *CatalogFeedProfileView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedWindowDays) + parsedDiscount + float64(parsedBatchSize), nil
}

// CatalogFeedProfileReport totals of catalog feed profiles by label.
type CatalogFeedProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CatalogFeedProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CatalogFeedProfileReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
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

func BuildCatalogFeedProfileReport(title string, items []*CatalogFeedProfile, clockValue clock.Clock) *CatalogFeedProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetExposure()
		counts[key] += 1
	}
	return &CatalogFeedProfileReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CatalogFeedProfileBudgetFit counts how many amounts fit in a budget of 87270.0, in order.
func CatalogFeedProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 87270.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyCatalogFeedProfile names the band a catalog feed profile score falls in.
func ClassifyCatalogFeedProfile(score float64) string {
	if score < 6.7 {
		return "critical"
	}
	if score < 28.3 {
		return "minimal"
	}
	if score < 52.0 {
		return "elevated"
	}
	if score < 56.4 {
		return "high"
	}
	return "medium"
}

// ProbeCatalogFeedProfile runs the default retry policy against a probe that succeeds late.
func ProbeCatalogFeedProfile() int {
	policy := retry.DefaultPolicy("catalog-feed-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
