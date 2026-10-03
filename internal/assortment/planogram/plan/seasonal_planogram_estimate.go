package plan

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalPlanogramEstimateStatus where a seasonal planogram estimate is in its life cycle.
type SeasonalPlanogramEstimateStatus string

const (
	SeasonalPlanogramEstimateStatusOpen     SeasonalPlanogramEstimateStatus = "open"
	SeasonalPlanogramEstimateStatusInReview SeasonalPlanogramEstimateStatus = "in_review"
	SeasonalPlanogramEstimateStatusResolved SeasonalPlanogramEstimateStatus = "resolved"
	SeasonalPlanogramEstimateStatusReopened SeasonalPlanogramEstimateStatus = "reopened"
	SeasonalPlanogramEstimateStatusArchived SeasonalPlanogramEstimateStatus = "archived"
)

// SeasonalPlanogramEstimate is one seasonal planogram estimate, with what the planners need to act on it.
type SeasonalPlanogramEstimate struct {
	Code      string
	Name      string
	Label     string
	Quantity  int
	Score     float64
	Brand     string
	Region    string
	ListPrice float64
	Status    SeasonalPlanogramEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalPlanogramEstimate) IsTerminal() bool {
	switch s.Status {
	case SeasonalPlanogramEstimateStatusArchived:
		return true
	}
	return false
}

func (s *SeasonalPlanogramEstimate) CanMoveTo(next SeasonalPlanogramEstimateStatus) bool {
	switch s.Status {
	case SeasonalPlanogramEstimateStatusOpen:
		switch next {
		case SeasonalPlanogramEstimateStatusArchived:
			return true
		}
		return false
	case SeasonalPlanogramEstimateStatusInReview:
		switch next {
		case SeasonalPlanogramEstimateStatusReopened:
			return true
		}
		return false
	case SeasonalPlanogramEstimateStatusResolved:
		return next == SeasonalPlanogramEstimateStatusReopened || next == SeasonalPlanogramEstimateStatusArchived
	case SeasonalPlanogramEstimateStatusReopened:
		return next == SeasonalPlanogramEstimateStatusArchived
	}
	return false
}

func (s *SeasonalPlanogramEstimate) MoveTo(next SeasonalPlanogramEstimateStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal planogram estimate %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalPlanogramEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *SeasonalPlanogramEstimate) EffectiveTotal() float64 {
	return math.Round(s.Score*s.ListPrice*100) / 100
}

func (s *SeasonalPlanogramEstimate) Copy() *SeasonalPlanogramEstimate {
	return &SeasonalPlanogramEstimate{
		Code:      s.Code,
		Name:      s.Name,
		Label:     s.Label,
		Quantity:  s.Quantity,
		Score:     s.Score,
		Brand:     s.Brand,
		Region:    s.Region,
		ListPrice: s.ListPrice,
		Status:    s.Status,
	}
}

func (s *SeasonalPlanogramEstimate) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewSeasonalPlanogramEstimate starts a seasonal planogram estimate in status open.
func NewSeasonalPlanogramEstimate(code string, name string) *SeasonalPlanogramEstimate {
	return &SeasonalPlanogramEstimate{
		Code:      code,
		Name:      name,
		Label:     "",
		Quantity:  0,
		Score:     0.0,
		Brand:     "",
		Region:    "",
		ListPrice: 0.0,
		Status:    SeasonalPlanogramEstimateStatusOpen,
	}
}

// SeasonalPlanogramEstimateRule is a rule a seasonal planogram estimate must pass. Check returns its
// problems, or none.
type SeasonalPlanogramEstimateRule interface {
	Check(item *SeasonalPlanogramEstimate) []string
}

type SeasonalPlanogramEstimateNameLengthRule struct {
	MaxLength int
}

var _ SeasonalPlanogramEstimateRule = (*SeasonalPlanogramEstimateNameLengthRule)(nil)

func (s *SeasonalPlanogramEstimateNameLengthRule) Check(item *SeasonalPlanogramEstimate) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalPlanogramEstimateRequiredNameRule struct {
	Message string
}

var _ SeasonalPlanogramEstimateRule = (*SeasonalPlanogramEstimateRequiredNameRule)(nil)

func (s *SeasonalPlanogramEstimateRequiredNameRule) Check(item *SeasonalPlanogramEstimate) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalPlanogramEstimateScoreRangeRule struct {
	Min float64
	Max float64
}

var _ SeasonalPlanogramEstimateRule = (*SeasonalPlanogramEstimateScoreRangeRule)(nil)

func (s *SeasonalPlanogramEstimateScoreRangeRule) Check(item *SeasonalPlanogramEstimate) []string {
	value := item.Score
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SeasonalPlanogramEstimateRequiredBrandRule struct {
	Message string
}

var _ SeasonalPlanogramEstimateRule = (*SeasonalPlanogramEstimateRequiredBrandRule)(nil)

func (s *SeasonalPlanogramEstimateRequiredBrandRule) Check(item *SeasonalPlanogramEstimate) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalPlanogramEstimateLabelLengthRule struct {
	MaxLength int
}

var _ SeasonalPlanogramEstimateRule = (*SeasonalPlanogramEstimateLabelLengthRule)(nil)

func (s *SeasonalPlanogramEstimateLabelLengthRule) Check(item *SeasonalPlanogramEstimate) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SeasonalPlanogramEstimateValidator runs every rule of a seasonal planogram estimate.
type SeasonalPlanogramEstimateValidator struct {
	Rules []SeasonalPlanogramEstimateRule
}

func (s *SeasonalPlanogramEstimateValidator) Validate(item *SeasonalPlanogramEstimate) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SeasonalPlanogramEstimateValidator) RequireValid(item *SeasonalPlanogramEstimate) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalPlanogramEstimateValidator) ValidateAll(items []*SeasonalPlanogramEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalPlanogramEstimateValidator() *SeasonalPlanogramEstimateValidator {
	return &SeasonalPlanogramEstimateValidator{
		Rules: []SeasonalPlanogramEstimateRule{
			&SeasonalPlanogramEstimateNameLengthRule{MaxLength: 32},
			&SeasonalPlanogramEstimateRequiredNameRule{Message: "seasonal planogram estimate needs an entry"},
			&SeasonalPlanogramEstimateScoreRangeRule{Min: 8.7, Max: 4634.5},
			&SeasonalPlanogramEstimateRequiredBrandRule{Message: "seasonal planogram estimate needs this field"},
			&SeasonalPlanogramEstimateLabelLengthRule{MaxLength: 80},
		},
	}
}

// SeasonalPlanogramEstimateStore keeps seasonal planogram estimates by code.
type SeasonalPlanogramEstimateStore interface {
	Find(code string) (*SeasonalPlanogramEstimate, bool)
	Save(item *SeasonalPlanogramEstimate)
	Remove(code string) bool
	List() []*SeasonalPlanogramEstimate
}

// MemorySeasonalPlanogramEstimateStore keeps records in memory, in the order they were first saved.
type MemorySeasonalPlanogramEstimateStore struct {
	Items map[string]*SeasonalPlanogramEstimate
	Order []string
}

var _ SeasonalPlanogramEstimateStore = (*MemorySeasonalPlanogramEstimateStore)(nil)

func (m *MemorySeasonalPlanogramEstimateStore) Find(code string) (*SeasonalPlanogramEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalPlanogramEstimateStore) Save(item *SeasonalPlanogramEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalPlanogramEstimateStore) Remove(code string) bool {
	if _, ok := m.Items[code]; !ok {
		return false
	}
	delete(m.Items, code)
	kept := []string{}
	for _, existing := range m.Order {
		if existing != code {
			kept = append(kept, existing)
		}
	}
	m.Order = kept
	return true
}

func (m *MemorySeasonalPlanogramEstimateStore) List() []*SeasonalPlanogramEstimate {
	out := []*SeasonalPlanogramEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalPlanogramEstimateStore() SeasonalPlanogramEstimateStore {
	return &MemorySeasonalPlanogramEstimateStore{
		Items: map[string]*SeasonalPlanogramEstimate{},
		Order: []string{},
	}
}

// CachedSeasonalPlanogramEstimateStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalPlanogramEstimateStore struct {
	Inner  SeasonalPlanogramEstimateStore
	Cache  *cache.TTLCache[*SeasonalPlanogramEstimate]
	Hits   int
	Misses int
}

var _ SeasonalPlanogramEstimateStore = (*CachedSeasonalPlanogramEstimateStore)(nil)

func (c *CachedSeasonalPlanogramEstimateStore) Find(code string) (*SeasonalPlanogramEstimate, bool) {
	hit, ok := c.Cache.Get(code)
	if !ok {
		c.Misses += 1
		found, ok := c.Inner.Find(code)
		if !ok {
			return nil, false
		}
		c.Cache.Put(code, found)
		return found, true
	}
	c.Hits += 1
	return hit, true
}

func (c *CachedSeasonalPlanogramEstimateStore) Save(item *SeasonalPlanogramEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalPlanogramEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalPlanogramEstimateStore) List() []*SeasonalPlanogramEstimate {
	return c.Inner.List()
}

func NewCachedSeasonalPlanogramEstimateStore(inner SeasonalPlanogramEstimateStore, ttl int, clockValue clock.Clock) SeasonalPlanogramEstimateStore {
	return &CachedSeasonalPlanogramEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalPlanogramEstimate](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalPlanogramEstimateQuery selects seasonal planogram estimates. Empty fields match all.
type SeasonalPlanogramEstimateQuery struct {
	Region       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (s *SeasonalPlanogramEstimateQuery) Matches(item *SeasonalPlanogramEstimate) bool {
	if s.Region != "" && text.Normalize(item.Region) != text.Normalize(s.Region) {
		return false
	}
	if item.ListPrice < s.MinListPrice {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalPlanogramEstimateQuery) Apply(items []*SeasonalPlanogramEstimate) []*SeasonalPlanogramEstimate {
	matched := collections.Filter(items, func(candidate *SeasonalPlanogramEstimate) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalPlanogramEstimates(store SeasonalPlanogramEstimateStore, query *SeasonalPlanogramEstimateQuery) []*SeasonalPlanogramEstimate {
	return query.Apply(store.List())
}

// SeasonalPlanogramEstimateModifier is one step of the seasonal planogram estimate calculation.
type SeasonalPlanogramEstimateModifier interface {
	Describe() string
	Adjust(item *SeasonalPlanogramEstimate, value float64) float64
}

type RegionSeasonalPlanogramEstimateAdjuster struct {
	Factors map[string]float64
}

var _ SeasonalPlanogramEstimateModifier = (*RegionSeasonalPlanogramEstimateAdjuster)(nil)

func (r *RegionSeasonalPlanogramEstimateAdjuster) Describe() string {
	return "by region"
}

func (r *RegionSeasonalPlanogramEstimateAdjuster) Adjust(item *SeasonalPlanogramEstimate, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedSeasonalPlanogramEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalPlanogramEstimateModifier = (*FlaggedSeasonalPlanogramEstimateAdjuster)(nil)

func (f *FlaggedSeasonalPlanogramEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalPlanogramEstimateAdjuster) Adjust(item *SeasonalPlanogramEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumSeasonalPlanogramEstimateAdjuster struct {
	Minimum float64
}

var _ SeasonalPlanogramEstimateModifier = (*MinimumSeasonalPlanogramEstimateAdjuster)(nil)

func (m *MinimumSeasonalPlanogramEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalPlanogramEstimateAdjuster) Adjust(item *SeasonalPlanogramEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// SeasonalPlanogramEstimateEngine runs the seasonal planogram estimate steps in order and keeps a trace of
// each.
type SeasonalPlanogramEstimateEngine struct {
	Steps   []SeasonalPlanogramEstimateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalPlanogramEstimateEngine) Price(item *SeasonalPlanogramEstimate) float64 {
	current := item.EffectiveTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SeasonalPlanogramEstimateEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalPlanogramEstimateEngine) EvaluateAll(items []*SeasonalPlanogramEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSeasonalPlanogramEstimateEngine(flagsValue *flags.Registry) *SeasonalPlanogramEstimateEngine {
	return &SeasonalPlanogramEstimateEngine{
		Steps: []SeasonalPlanogramEstimateModifier{
			&RegionSeasonalPlanogramEstimateAdjuster{Factors: map[string]float64{"east": 0.79}},
			&FlaggedSeasonalPlanogramEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-planogram-estimate-seasonal",
				Percent: 7.6,
			},
			&MinimumSeasonalPlanogramEstimateAdjuster{Minimum: 43.9},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 21397.3,
	}
}

// SeasonalPlanogramEstimateView how screens and exports show a seasonal planogram estimate.
type SeasonalPlanogramEstimateView struct {
	Code        string
	Name        string
	Label       string
	Quantity    string
	Score       string
	BrandText   string
	RegionText  string
	ListPrice   string
	StatusLabel string
}

func ToSeasonalPlanogramEstimateView(item *SeasonalPlanogramEstimate) *SeasonalPlanogramEstimateView {
	return &SeasonalPlanogramEstimateView{
		Code:        text.Truncate(item.Code, 80),
		Name:        item.Name,
		Label:       item.Label,
		Quantity:    strconv.Itoa(item.Quantity),
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		BrandText:   item.Brand,
		RegionText:  text.Truncate(item.Region, 120),
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalPlanogramEstimateViews(items []*SeasonalPlanogramEstimate) []*SeasonalPlanogramEstimateView {
	views := []*SeasonalPlanogramEstimateView{}
	for _, item := range items {
		views = append(views, ToSeasonalPlanogramEstimateView(item))
	}
	return views
}

func SumSeasonalPlanogramEstimateView(view *SeasonalPlanogramEstimateView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return float64(parsedQuantity) + parsedScore + parsedListPrice, nil
}

// SeasonalPlanogramEstimateReport totals of seasonal planogram estimates by region.
type SeasonalPlanogramEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalPlanogramEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalPlanogramEstimateReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"region", "count", "total", "share"})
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

func BuildSeasonalPlanogramEstimateReport(title string, items []*SeasonalPlanogramEstimate, clockValue clock.Clock) *SeasonalPlanogramEstimateReport {
	groups := collections.GroupBy(items, func(entry *SeasonalPlanogramEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SeasonalPlanogramEstimate) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &SeasonalPlanogramEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func SeasonalPlanogramEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeSeasonalPlanogramEstimate runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalPlanogramEstimate() int {
	policy := retry.DefaultPolicy("seasonal-planogram-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// SeasonalPlanogramEstimateBudgetFit counts how many amounts fit in a budget of 39436.0, in order.
func SeasonalPlanogramEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 39436.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeSeasonalPlanogramEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
