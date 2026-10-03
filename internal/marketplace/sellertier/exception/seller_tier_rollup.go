package exception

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierRollupStatus where a seller tier rollup is in its life cycle.
type SellerTierRollupStatus string

const (
	SellerTierRollupStatusNew     SellerTierRollupStatus = "new"
	SellerTierRollupStatusQueued  SellerTierRollupStatus = "queued"
	SellerTierRollupStatusRunning SellerTierRollupStatus = "running"
	SellerTierRollupStatusDone    SellerTierRollupStatus = "done"
	SellerTierRollupStatusFailed  SellerTierRollupStatus = "failed"
)

// SellerTierRollup is one seller tier rollup, with what the planners need to act on it.
type SellerTierRollup struct {
	Code       string
	Title      string
	Attempts   int
	Pinned     bool
	Category   string
	ListPrice  float64
	BasketSize int
	Unit       string
	ExpiresAt  int
	Status     SellerTierRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierRollup) IsTerminal() bool {
	switch s.Status {
	case SellerTierRollupStatusFailed:
		return true
	}
	return false
}

func (s *SellerTierRollup) CanMoveTo(next SellerTierRollupStatus) bool {
	switch s.Status {
	case SellerTierRollupStatusNew:
		switch next {
		case SellerTierRollupStatusRunning, SellerTierRollupStatusDone:
			return true
		}
		return false
	case SellerTierRollupStatusQueued:
		return next == SellerTierRollupStatusRunning || next == SellerTierRollupStatusFailed
	case SellerTierRollupStatusRunning:
		switch next {
		case SellerTierRollupStatusDone:
			return true
		}
		return false
	case SellerTierRollupStatusDone:
		switch next {
		case SellerTierRollupStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *SellerTierRollup) MoveTo(next SellerTierRollupStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier rollup %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *SellerTierRollup) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *SellerTierRollup) WeightedLoad() float64 {
	return math.Round((float64(s.Attempts)-s.ListPrice)*100) / 100
}

func (s *SellerTierRollup) Copy() *SellerTierRollup {
	return &SellerTierRollup{
		Code:       s.Code,
		Title:      s.Title,
		Attempts:   s.Attempts,
		Pinned:     s.Pinned,
		Category:   s.Category,
		ListPrice:  s.ListPrice,
		BasketSize: s.BasketSize,
		Unit:       s.Unit,
		ExpiresAt:  s.ExpiresAt,
		Status:     s.Status,
	}
}

func (s *SellerTierRollup) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewSellerTierRollup starts a seller tier rollup in status new.
func NewSellerTierRollup(code string, title string) *SellerTierRollup {
	return &SellerTierRollup{
		Code:       code,
		Title:      title,
		Attempts:   0,
		Pinned:     false,
		Category:   "",
		ListPrice:  0.0,
		BasketSize: 0,
		Unit:       "",
		ExpiresAt:  0,
		Status:     SellerTierRollupStatusNew,
	}
}

// SellerTierRollupRule is a rule a seller tier rollup must pass. Check returns its problems, or none.
type SellerTierRollupRule interface {
	Check(item *SellerTierRollup) []string
}

type SellerTierRollupPinnedGuardRule struct {
	Limit int
}

var _ SellerTierRollupRule = (*SellerTierRollupPinnedGuardRule)(nil)

func (s *SellerTierRollupPinnedGuardRule) Check(item *SellerTierRollup) []string {
	if item.Pinned && item.Attempts > s.Limit {
		return []string{fmt.Sprintf("attempts %v exceeds %v while pinned", item.Attempts, s.Limit)}
	}
	return []string{}
}

type SellerTierRollupRequiredUnitRule struct {
	Message string
}

var _ SellerTierRollupRule = (*SellerTierRollupRequiredUnitRule)(nil)

func (s *SellerTierRollupRequiredUnitRule) Check(item *SellerTierRollup) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierRollupCodeLengthRule struct {
	MaxLength int
}

var _ SellerTierRollupRule = (*SellerTierRollupCodeLengthRule)(nil)

func (s *SellerTierRollupCodeLengthRule) Check(item *SellerTierRollup) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierRollupBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ SellerTierRollupRule = (*SellerTierRollupBasketSizeRangeRule)(nil)

func (s *SellerTierRollupBasketSizeRangeRule) Check(item *SellerTierRollup) []string {
	value := item.BasketSize
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SellerTierRollupValidator runs every rule of a seller tier rollup.
type SellerTierRollupValidator struct {
	Rules []SellerTierRollupRule
}

func (s *SellerTierRollupValidator) Validate(item *SellerTierRollup) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SellerTierRollupValidator) RequireValid(item *SellerTierRollup) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierRollupValidator) ValidateAll(items []*SellerTierRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierRollupValidator() *SellerTierRollupValidator {
	return &SellerTierRollupValidator{
		Rules: []SellerTierRollupRule{
			&SellerTierRollupPinnedGuardRule{Limit: 1000},
			&SellerTierRollupRequiredUnitRule{Message: "seller tier rollup needs a value"},
			&SellerTierRollupCodeLengthRule{MaxLength: 120},
			&SellerTierRollupBasketSizeRangeRule{Min: 16, Max: 3600},
		},
	}
}

// SellerTierRollupModifier is one step of the seller tier rollup calculation.
type SellerTierRollupModifier interface {
	Describe() string
	Adjust(item *SellerTierRollup, value float64) float64
}

type CategorySellerTierRollupAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierRollupModifier = (*CategorySellerTierRollupAdjuster)(nil)

func (c *CategorySellerTierRollupAdjuster) Describe() string {
	return "by category"
}

func (c *CategorySellerTierRollupAdjuster) Adjust(item *SellerTierRollup, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedSellerTierRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SellerTierRollupModifier = (*FlaggedSellerTierRollupAdjuster)(nil)

func (f *FlaggedSellerTierRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSellerTierRollupAdjuster) Adjust(item *SellerTierRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentSellerTierRollupAdjuster struct {
	Percent float64
}

var _ SellerTierRollupModifier = (*PercentSellerTierRollupAdjuster)(nil)

func (p *PercentSellerTierRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierRollupAdjuster) Adjust(item *SellerTierRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapSellerTierRollupAdjuster struct {
	Cap float64
}

var _ SellerTierRollupModifier = (*CapSellerTierRollupAdjuster)(nil)

func (c *CapSellerTierRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierRollupAdjuster) Adjust(item *SellerTierRollup, value float64) float64 {
	return min(value, c.Cap)
}

type SellerTierRollupListPriceOffsetAdjuster struct {
	Weight float64
}

var _ SellerTierRollupModifier = (*SellerTierRollupListPriceOffsetAdjuster)(nil)

func (s *SellerTierRollupListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", s.Weight)
}

func (s *SellerTierRollupListPriceOffsetAdjuster) Adjust(item *SellerTierRollup, value float64) float64 {
	return value + item.ListPrice*s.Weight
}

// SellerTierRollupEngine runs the seller tier rollup steps in order and keeps a trace of each.
type SellerTierRollupEngine struct {
	Steps   []SellerTierRollupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierRollupEngine) Compute(item *SellerTierRollup) float64 {
	current := item.WeightedLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SellerTierRollupEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierRollupEngine) EvaluateAll(items []*SellerTierRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSellerTierRollupEngine(flagsValue *flags.Registry) *SellerTierRollupEngine {
	return &SellerTierRollupEngine{
		Steps: []SellerTierRollupModifier{
			&CategorySellerTierRollupAdjuster{
				Factors: map[string]float64{"south": 1.26, "central": 1.08, "west": 1.25},
			},
			&FlaggedSellerTierRollupAdjuster{
				Flags:   flagsValue,
				Flag:    "seller-tier-rollup-default",
				Percent: -1.9,
			},
			&PercentSellerTierRollupAdjuster{Percent: 17.4},
			&CapSellerTierRollupAdjuster{Cap: 16117.0},
			&SellerTierRollupListPriceOffsetAdjuster{Weight: 0.97},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 5382.3,
	}
}

// SellerTierRollupView how screens and exports show a seller tier rollup.
type SellerTierRollupView struct {
	CodeText       string
	Title          string
	Attempts       string
	Pinned         string
	Category       string
	ListPrice      string
	BasketSizeText string
	Unit           string
	ExpiresAt      string
	StatusLabel    string
}

func ToSellerTierRollupView(item *SellerTierRollup) *SellerTierRollupView {
	return &SellerTierRollupView{
		CodeText:       text.Truncate(item.Code, 64),
		Title:          text.Truncate(item.Title, 120),
		Attempts:       strconv.Itoa(item.Attempts),
		Pinned:         fmt.Sprintf("%v", item.Pinned),
		Category:       item.Category,
		ListPrice:      strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		Unit:           text.Truncate(item.Unit, 120),
		ExpiresAt:      strconv.Itoa(item.ExpiresAt),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToSellerTierRollupViews(items []*SellerTierRollup) []*SellerTierRollupView {
	views := []*SellerTierRollupView{}
	for _, item := range items {
		views = append(views, ToSellerTierRollupView(item))
	}
	return views
}

func SumSellerTierRollupView(view *SellerTierRollupView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedAttempts) + parsedListPrice + float64(parsedBasketSize), nil
}

// SellerTierRollupReport totals of seller tier rollups by category.
type SellerTierRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SellerTierRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SellerTierRollupReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSellerTierRollupReport(title string, items []*SellerTierRollup, clockValue clock.Clock) *SellerTierRollupReport {
	groups := collections.GroupBy(items, func(entry *SellerTierRollup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SellerTierRollup) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &SellerTierRollupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeSellerTierRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeSellerTierRollupCode puts a seller tier rollup code in its canonical STR- form.
func NormalizeSellerTierRollupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "STR-") {
		return clean
	}
	return fmt.Sprintf("STR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func SellerTierRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.29
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
