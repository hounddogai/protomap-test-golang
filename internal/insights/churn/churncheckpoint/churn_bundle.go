package churncheckpoint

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

// ChurnBundleStatus where a churn bundle is in its life cycle.
type ChurnBundleStatus string

const (
	ChurnBundleStatusRequested ChurnBundleStatus = "requested"
	ChurnBundleStatusGranted   ChurnBundleStatus = "granted"
	ChurnBundleStatusRevoked   ChurnBundleStatus = "revoked"
	ChurnBundleStatusExpired   ChurnBundleStatus = "expired"
)

// ChurnBundle is one churn bundle, with what the planners need to act on it.
type ChurnBundle struct {
	Code         string
	Title        string
	Description  string
	DiscountRate float64
	Category     string
	Status       ChurnBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnBundle) IsTerminal() bool {
	switch c.Status {
	case ChurnBundleStatusExpired:
		return true
	}
	return false
}

func (c *ChurnBundle) CanMoveTo(next ChurnBundleStatus) bool {
	switch c.Status {
	case ChurnBundleStatusRequested:
		switch next {
		case ChurnBundleStatusGranted:
			return true
		}
		return false
	case ChurnBundleStatusGranted:
		switch next {
		case ChurnBundleStatusRevoked, ChurnBundleStatusExpired:
			return true
		}
		return false
	case ChurnBundleStatusRevoked:
		switch next {
		case ChurnBundleStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *ChurnBundle) MoveTo(next ChurnBundleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn bundle %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChurnBundle) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *ChurnBundle) MeasuredValue() float64 {
	return c.DiscountRate
}

func (c *ChurnBundle) Copy() *ChurnBundle {
	return &ChurnBundle{
		Code:         c.Code,
		Title:        c.Title,
		Description:  c.Description,
		DiscountRate: c.DiscountRate,
		Category:     c.Category,
		Status:       c.Status,
	}
}

func (c *ChurnBundle) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewChurnBundle starts a churn bundle in status requested.
func NewChurnBundle(code string, title string) *ChurnBundle {
	return &ChurnBundle{
		Code:         code,
		Title:        title,
		Description:  "",
		DiscountRate: 0.0,
		Category:     "",
		Status:       ChurnBundleStatusRequested,
	}
}

// ChurnBundleRule is a rule a churn bundle must pass. Check returns its problems, or none.
type ChurnBundleRule interface {
	Check(item *ChurnBundle) []string
}

type ChurnBundleCodeLengthRule struct {
	MaxLength int
}

var _ ChurnBundleRule = (*ChurnBundleCodeLengthRule)(nil)

func (c *ChurnBundleCodeLengthRule) Check(item *ChurnBundle) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnBundleRequiredCodeRule struct {
	Message string
}

var _ ChurnBundleRule = (*ChurnBundleRequiredCodeRule)(nil)

func (c *ChurnBundleRequiredCodeRule) Check(item *ChurnBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnBundleDescriptionLengthRule struct {
	MaxLength int
}

var _ ChurnBundleRule = (*ChurnBundleDescriptionLengthRule)(nil)

func (c *ChurnBundleDescriptionLengthRule) Check(item *ChurnBundle) []string {
	size := len(item.Description)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnBundleRequiredTitleRule struct {
	Message string
}

var _ ChurnBundleRule = (*ChurnBundleRequiredTitleRule)(nil)

func (c *ChurnBundleRequiredTitleRule) Check(item *ChurnBundle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChurnBundleValidator runs every rule of a churn bundle.
type ChurnBundleValidator struct {
	Rules []ChurnBundleRule
}

func (c *ChurnBundleValidator) Validate(item *ChurnBundle) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChurnBundleValidator) RequireValid(item *ChurnBundle) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnBundleValidator) ValidateAll(items []*ChurnBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnBundleValidator() *ChurnBundleValidator {
	return &ChurnBundleValidator{
		Rules: []ChurnBundleRule{
			&ChurnBundleCodeLengthRule{MaxLength: 1000},
			&ChurnBundleRequiredCodeRule{Message: "churn bundle needs an entry"},
			&ChurnBundleDescriptionLengthRule{MaxLength: 255},
			&ChurnBundleRequiredTitleRule{Message: "churn bundle needs an entry"},
		},
	}
}

// ChurnBundleStore keeps churn bundles by code.
type ChurnBundleStore interface {
	Find(code string) (*ChurnBundle, bool)
	Save(item *ChurnBundle)
	Remove(code string) bool
	List() []*ChurnBundle
}

// MemoryChurnBundleStore keeps records in memory, in the order they were first saved.
type MemoryChurnBundleStore struct {
	Items map[string]*ChurnBundle
	Order []string
}

var _ ChurnBundleStore = (*MemoryChurnBundleStore)(nil)

func (m *MemoryChurnBundleStore) Find(code string) (*ChurnBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnBundleStore) Save(item *ChurnBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnBundleStore) Remove(code string) bool {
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

func (m *MemoryChurnBundleStore) List() []*ChurnBundle {
	out := []*ChurnBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnBundleStore() ChurnBundleStore {
	return &MemoryChurnBundleStore{Items: map[string]*ChurnBundle{}, Order: []string{}}
}

// CachedChurnBundleStore serves reads from a short-lived cache in front of another store.
type CachedChurnBundleStore struct {
	Inner  ChurnBundleStore
	Cache  *cache.TTLCache[*ChurnBundle]
	Hits   int
	Misses int
}

var _ ChurnBundleStore = (*CachedChurnBundleStore)(nil)

func (c *CachedChurnBundleStore) Find(code string) (*ChurnBundle, bool) {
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

func (c *CachedChurnBundleStore) Save(item *ChurnBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnBundleStore) List() []*ChurnBundle {
	return c.Inner.List()
}

func NewCachedChurnBundleStore(inner ChurnBundleStore, ttl int, clockValue clock.Clock) ChurnBundleStore {
	return &CachedChurnBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnBundleQuery selects churn bundles. Empty fields match all.
type ChurnBundleQuery struct {
	Category        string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (c *ChurnBundleQuery) Matches(item *ChurnBundle) bool {
	if c.Category != "" && text.Normalize(item.Category) != text.Normalize(c.Category) {
		return false
	}
	if item.DiscountRate < c.MinDiscountRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnBundleQuery) Apply(items []*ChurnBundle) []*ChurnBundle {
	matched := collections.Filter(items, func(candidate *ChurnBundle) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnBundles(store ChurnBundleStore, query *ChurnBundleQuery) []*ChurnBundle {
	return query.Apply(store.List())
}

// ChurnBundleModifier is one step of the churn bundle calculation.
type ChurnBundleModifier interface {
	Describe() string
	Adjust(item *ChurnBundle, value float64) float64
}

type MinimumChurnBundleAdjuster struct {
	Minimum float64
}

var _ ChurnBundleModifier = (*MinimumChurnBundleAdjuster)(nil)

func (m *MinimumChurnBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChurnBundleAdjuster) Adjust(item *ChurnBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CategoryChurnBundleAdjuster struct {
	Factors map[string]float64
}

var _ ChurnBundleModifier = (*CategoryChurnBundleAdjuster)(nil)

func (c *CategoryChurnBundleAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryChurnBundleAdjuster) Adjust(item *ChurnBundle, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedChurnBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChurnBundleModifier = (*FlaggedChurnBundleAdjuster)(nil)

func (f *FlaggedChurnBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChurnBundleAdjuster) Adjust(item *ChurnBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentChurnBundleAdjuster struct {
	Percent float64
}

var _ ChurnBundleModifier = (*PercentChurnBundleAdjuster)(nil)

func (p *PercentChurnBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChurnBundleAdjuster) Adjust(item *ChurnBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredChurnBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChurnBundleModifier = (*TieredChurnBundleAdjuster)(nil)

func (tcba *TieredChurnBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcba.Bounds))
}

func (tcba *TieredChurnBundleAdjuster) Adjust(item *ChurnBundle, value float64) float64 {
	for index := range len(tcba.Bounds) {
		if value <= tcba.Bounds[index] && index < len(tcba.Rates) {
			return value * tcba.Rates[index]
		}
	}
	return value
}

// ChurnBundleEngine runs the churn bundle steps in order and keeps a trace of each.
type ChurnBundleEngine struct {
	Steps   []ChurnBundleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnBundleEngine) Evaluate(item *ChurnBundle) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChurnBundleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnBundleEngine) EvaluateAll(items []*ChurnBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultChurnBundleEngine(flagsValue *flags.Registry) *ChurnBundleEngine {
	return &ChurnBundleEngine{
		Steps: []ChurnBundleModifier{
			&MinimumChurnBundleAdjuster{Minimum: 5.5},
			&CategoryChurnBundleAdjuster{Factors: map[string]float64{"south": 0.85, "east": 0.97}},
			&FlaggedChurnBundleAdjuster{Flags: flagsValue, Flag: "churn-bundle-strict", Percent: -6.1},
			&PercentChurnBundleAdjuster{Percent: -10.7},
			&TieredChurnBundleAdjuster{Bounds: []float64{7595.0, 9625.0}, Rates: []float64{0.82, 0.96}},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 34693.0,
	}
}

// ChurnBundleReport totals of churn bundles by category.
type ChurnBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChurnBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChurnBundleReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"category", "count", "total", "share"})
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

func BuildChurnBundleReport(title string, items []*ChurnBundle, clockValue clock.Clock) *ChurnBundleReport {
	groups := collections.GroupBy(items, func(entry *ChurnBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ChurnBundle) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ChurnBundleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeChurnBundle runs the default retry policy against a probe that succeeds late.
func ProbeChurnBundle() int {
	policy := retry.DefaultPolicy("churn-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ChurnBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.9
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ChurnBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
