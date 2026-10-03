package forecast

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

// SeasonalAccrualThresholdStatus where a seasonal accrual threshold is in its life cycle.
type SeasonalAccrualThresholdStatus string

const (
	SeasonalAccrualThresholdStatusOpen     SeasonalAccrualThresholdStatus = "open"
	SeasonalAccrualThresholdStatusInReview SeasonalAccrualThresholdStatus = "in_review"
	SeasonalAccrualThresholdStatusResolved SeasonalAccrualThresholdStatus = "resolved"
	SeasonalAccrualThresholdStatusReopened SeasonalAccrualThresholdStatus = "reopened"
	SeasonalAccrualThresholdStatusArchived SeasonalAccrualThresholdStatus = "archived"
)

// SeasonalAccrualThreshold is a seasonal accrual threshold as the accrual team keeps it.
type SeasonalAccrualThreshold struct {
	Code       string
	Name       string
	Ratio      float64
	FloorValue float64
	Currency   string
	Brand      string
	Discount   float64
	Retries    int
	Status     SeasonalAccrualThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalAccrualThreshold) IsTerminal() bool {
	switch s.Status {
	case SeasonalAccrualThresholdStatusArchived:
		return true
	}
	return false
}

func (s *SeasonalAccrualThreshold) CanMoveTo(next SeasonalAccrualThresholdStatus) bool {
	switch s.Status {
	case SeasonalAccrualThresholdStatusOpen:
		return next == SeasonalAccrualThresholdStatusArchived
	case SeasonalAccrualThresholdStatusInReview:
		switch next {
		case SeasonalAccrualThresholdStatusResolved, SeasonalAccrualThresholdStatusArchived:
			return true
		}
		return false
	case SeasonalAccrualThresholdStatusResolved:
		return next == SeasonalAccrualThresholdStatusReopened || next == SeasonalAccrualThresholdStatusArchived
	case SeasonalAccrualThresholdStatusReopened:
		switch next {
		case SeasonalAccrualThresholdStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalAccrualThreshold) MoveTo(next SeasonalAccrualThresholdStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal accrual threshold %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalAccrualThreshold) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Name)
}

func (s *SeasonalAccrualThreshold) WeightedExposure() float64 {
	return math.Round(float64(s.Retries)*s.FloorValue*100) / 100
}

func (s *SeasonalAccrualThreshold) Copy() *SeasonalAccrualThreshold {
	return &SeasonalAccrualThreshold{
		Code:       s.Code,
		Name:       s.Name,
		Ratio:      s.Ratio,
		FloorValue: s.FloorValue,
		Currency:   s.Currency,
		Brand:      s.Brand,
		Discount:   s.Discount,
		Retries:    s.Retries,
		Status:     s.Status,
	}
}

func (s *SeasonalAccrualThreshold) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSeasonalAccrualThreshold starts a seasonal accrual threshold in status open.
func NewSeasonalAccrualThreshold(code string, name string) *SeasonalAccrualThreshold {
	return &SeasonalAccrualThreshold{
		Code:       code,
		Name:       name,
		Ratio:      0.0,
		FloorValue: 0.0,
		Currency:   "",
		Brand:      "",
		Discount:   0.0,
		Retries:    0,
		Status:     SeasonalAccrualThresholdStatusOpen,
	}
}

// SeasonalAccrualThresholdRule is a rule a seasonal accrual threshold must pass. Check returns its problems,
// or none.
type SeasonalAccrualThresholdRule interface {
	Check(item *SeasonalAccrualThreshold) []string
}

type SeasonalAccrualThresholdNameLengthRule struct {
	MaxLength int
}

var _ SeasonalAccrualThresholdRule = (*SeasonalAccrualThresholdNameLengthRule)(nil)

func (s *SeasonalAccrualThresholdNameLengthRule) Check(item *SeasonalAccrualThreshold) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalAccrualThresholdCodePrefixRule struct {
	Prefix string
}

var _ SeasonalAccrualThresholdRule = (*SeasonalAccrualThresholdCodePrefixRule)(nil)

func (s *SeasonalAccrualThresholdCodePrefixRule) Check(item *SeasonalAccrualThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SeasonalAccrualThresholdRetriesRangeRule struct {
	Min int
	Max int
}

var _ SeasonalAccrualThresholdRule = (*SeasonalAccrualThresholdRetriesRangeRule)(nil)

func (s *SeasonalAccrualThresholdRetriesRangeRule) Check(item *SeasonalAccrualThreshold) []string {
	value := item.Retries
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SeasonalAccrualThresholdValidator runs every rule of a seasonal accrual threshold.
type SeasonalAccrualThresholdValidator struct {
	Rules []SeasonalAccrualThresholdRule
}

func (s *SeasonalAccrualThresholdValidator) Validate(item *SeasonalAccrualThreshold) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SeasonalAccrualThresholdValidator) RequireValid(item *SeasonalAccrualThreshold) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalAccrualThresholdValidator) ValidateAll(items []*SeasonalAccrualThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalAccrualThresholdValidator() *SeasonalAccrualThresholdValidator {
	return &SeasonalAccrualThresholdValidator{
		Rules: []SeasonalAccrualThresholdRule{
			&SeasonalAccrualThresholdNameLengthRule{MaxLength: 255},
			&SeasonalAccrualThresholdCodePrefixRule{Prefix: "REF"},
			&SeasonalAccrualThresholdRetriesRangeRule{Min: 1000, Max: 1000},
		},
	}
}

// SeasonalAccrualThresholdStore keeps seasonal accrual thresholds by code.
type SeasonalAccrualThresholdStore interface {
	Find(code string) (*SeasonalAccrualThreshold, bool)
	Save(item *SeasonalAccrualThreshold)
	Remove(code string) bool
	List() []*SeasonalAccrualThreshold
}

// MemorySeasonalAccrualThresholdStore keeps records in memory, in the order they were first saved.
type MemorySeasonalAccrualThresholdStore struct {
	Items map[string]*SeasonalAccrualThreshold
	Order []string
}

var _ SeasonalAccrualThresholdStore = (*MemorySeasonalAccrualThresholdStore)(nil)

func (m *MemorySeasonalAccrualThresholdStore) Find(code string) (*SeasonalAccrualThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalAccrualThresholdStore) Save(item *SeasonalAccrualThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalAccrualThresholdStore) Remove(code string) bool {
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

func (m *MemorySeasonalAccrualThresholdStore) List() []*SeasonalAccrualThreshold {
	out := []*SeasonalAccrualThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalAccrualThresholdStore() SeasonalAccrualThresholdStore {
	return &MemorySeasonalAccrualThresholdStore{
		Items: map[string]*SeasonalAccrualThreshold{},
		Order: []string{},
	}
}

// CachedSeasonalAccrualThresholdStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalAccrualThresholdStore struct {
	Inner  SeasonalAccrualThresholdStore
	Cache  *cache.TTLCache[*SeasonalAccrualThreshold]
	Hits   int
	Misses int
}

var _ SeasonalAccrualThresholdStore = (*CachedSeasonalAccrualThresholdStore)(nil)

func (c *CachedSeasonalAccrualThresholdStore) Find(code string) (*SeasonalAccrualThreshold, bool) {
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

func (c *CachedSeasonalAccrualThresholdStore) Save(item *SeasonalAccrualThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalAccrualThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalAccrualThresholdStore) List() []*SeasonalAccrualThreshold {
	return c.Inner.List()
}

func NewCachedSeasonalAccrualThresholdStore(inner SeasonalAccrualThresholdStore, ttl int, clockValue clock.Clock) SeasonalAccrualThresholdStore {
	return &CachedSeasonalAccrualThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalAccrualThreshold](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalAccrualThresholdQuery selects seasonal accrual thresholds. Empty fields match all.
type SeasonalAccrualThresholdQuery struct {
	Name        string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (s *SeasonalAccrualThresholdQuery) Matches(item *SeasonalAccrualThreshold) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Discount < s.MinDiscount {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalAccrualThresholdQuery) Apply(items []*SeasonalAccrualThreshold) []*SeasonalAccrualThreshold {
	matched := collections.Filter(items, func(candidate *SeasonalAccrualThreshold) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalAccrualThresholds(store SeasonalAccrualThresholdStore, query *SeasonalAccrualThresholdQuery) []*SeasonalAccrualThreshold {
	return query.Apply(store.List())
}

// SeasonalAccrualThresholdModifier is one step of the seasonal accrual threshold calculation.
type SeasonalAccrualThresholdModifier interface {
	Describe() string
	Adjust(item *SeasonalAccrualThreshold, value float64) float64
}

type CapSeasonalAccrualThresholdAdjuster struct {
	Cap float64
}

var _ SeasonalAccrualThresholdModifier = (*CapSeasonalAccrualThresholdAdjuster)(nil)

func (c *CapSeasonalAccrualThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSeasonalAccrualThresholdAdjuster) Adjust(item *SeasonalAccrualThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type TieredSeasonalAccrualThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SeasonalAccrualThresholdModifier = (*TieredSeasonalAccrualThresholdAdjuster)(nil)

func (tsata *TieredSeasonalAccrualThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsata.Bounds))
}

func (tsata *TieredSeasonalAccrualThresholdAdjuster) Adjust(item *SeasonalAccrualThreshold, value float64) float64 {
	for index := range len(tsata.Bounds) {
		if value <= tsata.Bounds[index] && index < len(tsata.Rates) {
			return value * tsata.Rates[index]
		}
	}
	return value
}

type FlaggedSeasonalAccrualThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalAccrualThresholdModifier = (*FlaggedSeasonalAccrualThresholdAdjuster)(nil)

func (f *FlaggedSeasonalAccrualThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalAccrualThresholdAdjuster) Adjust(item *SeasonalAccrualThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// SeasonalAccrualThresholdEngine runs the seasonal accrual threshold steps in order and keeps a trace of
// each.
type SeasonalAccrualThresholdEngine struct {
	Steps   []SeasonalAccrualThresholdModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalAccrualThresholdEngine) Compute(item *SeasonalAccrualThreshold) float64 {
	current := item.WeightedExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SeasonalAccrualThresholdEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalAccrualThresholdEngine) EvaluateAll(items []*SeasonalAccrualThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSeasonalAccrualThresholdEngine(flagsValue *flags.Registry) *SeasonalAccrualThresholdEngine {
	return &SeasonalAccrualThresholdEngine{
		Steps: []SeasonalAccrualThresholdModifier{
			&CapSeasonalAccrualThresholdAdjuster{Cap: 8075.0},
			&TieredSeasonalAccrualThresholdAdjuster{
				Bounds: []float64{3203.0, 7369.0},
				Rates:  []float64{1.11, 1.15},
			},
			&FlaggedSeasonalAccrualThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-accrual-threshold-regional",
				Percent: -3.0,
			},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 21479.8,
	}
}

// SeasonalAccrualThresholdView how screens and exports show a seasonal accrual threshold.
type SeasonalAccrualThresholdView struct {
	Code        string
	Name        string
	RatioText   string
	FloorValue  string
	Currency    string
	Brand       string
	Discount    string
	Retries     string
	StatusLabel string
}

func ToSeasonalAccrualThresholdView(item *SeasonalAccrualThreshold) *SeasonalAccrualThresholdView {
	return &SeasonalAccrualThresholdView{
		Code:        text.Truncate(item.Code, 120),
		Name:        item.Name,
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Currency:    item.Currency,
		Brand:       text.Truncate(item.Brand, 40),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Retries:     strconv.Itoa(item.Retries),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalAccrualThresholdViews(items []*SeasonalAccrualThreshold) []*SeasonalAccrualThresholdView {
	views := []*SeasonalAccrualThresholdView{}
	for _, item := range items {
		views = append(views, ToSeasonalAccrualThresholdView(item))
	}
	return views
}

func SumSeasonalAccrualThresholdView(view *SeasonalAccrualThresholdView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedRatio + parsedFloorValue + parsedDiscount, nil
}

// SeasonalAccrualThresholdReport totals of seasonal accrual thresholds by name.
type SeasonalAccrualThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalAccrualThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalAccrualThresholdReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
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

func BuildSeasonalAccrualThresholdReport(title string, items []*SeasonalAccrualThreshold, clockValue clock.Clock) *SeasonalAccrualThresholdReport {
	groups := collections.GroupBy(items, func(entry *SeasonalAccrualThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SeasonalAccrualThreshold) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &SeasonalAccrualThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SeasonalAccrualThresholdBudgetFit counts how many amounts fit in a budget of 64532.0, in order.
func SeasonalAccrualThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 64532.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeSeasonalAccrualThreshold runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalAccrualThreshold() int {
	policy := retry.DefaultPolicy("seasonal-accrual-threshold")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
