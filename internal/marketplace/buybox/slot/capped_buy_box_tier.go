package slot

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

// CappedBuyBoxTierStatus where a capped buy box tier is in its life cycle.
type CappedBuyBoxTierStatus string

const (
	CappedBuyBoxTierStatusIdle     CappedBuyBoxTierStatus = "idle"
	CappedBuyBoxTierStatusWarming  CappedBuyBoxTierStatus = "warming"
	CappedBuyBoxTierStatusReady    CappedBuyBoxTierStatus = "ready"
	CappedBuyBoxTierStatusDraining CappedBuyBoxTierStatus = "draining"
	CappedBuyBoxTierStatusStopped  CappedBuyBoxTierStatus = "stopped"
)

// CappedBuyBoxTier is the record of a capped buy box tier and its current status.
type CappedBuyBoxTier struct {
	Code     string
	Name     string
	Archived bool
	Region   string
	Capacity int
	Maximum  float64
	Pinned   bool
	Margin   float64
	Locale   string
	Active   bool
	Status   CappedBuyBoxTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedBuyBoxTier) IsTerminal() bool {
	switch c.Status {
	case CappedBuyBoxTierStatusStopped:
		return true
	}
	return false
}

func (c *CappedBuyBoxTier) CanMoveTo(next CappedBuyBoxTierStatus) bool {
	switch c.Status {
	case CappedBuyBoxTierStatusIdle:
		switch next {
		case CappedBuyBoxTierStatusReady, CappedBuyBoxTierStatusStopped:
			return true
		}
		return false
	case CappedBuyBoxTierStatusWarming:
		return next == CappedBuyBoxTierStatusDraining || next == CappedBuyBoxTierStatusStopped
	case CappedBuyBoxTierStatusReady:
		switch next {
		case CappedBuyBoxTierStatusDraining:
			return true
		}
		return false
	case CappedBuyBoxTierStatusDraining:
		switch next {
		case CappedBuyBoxTierStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (c *CappedBuyBoxTier) MoveTo(next CappedBuyBoxTierStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped buy box tier %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedBuyBoxTier) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *CappedBuyBoxTier) WeightedLoad() float64 {
	return math.Round(c.Margin*float64(c.Capacity)*100) / 100
}

func (c *CappedBuyBoxTier) Copy() *CappedBuyBoxTier {
	return &CappedBuyBoxTier{
		Code:     c.Code,
		Name:     c.Name,
		Archived: c.Archived,
		Region:   c.Region,
		Capacity: c.Capacity,
		Maximum:  c.Maximum,
		Pinned:   c.Pinned,
		Margin:   c.Margin,
		Locale:   c.Locale,
		Active:   c.Active,
		Status:   c.Status,
	}
}

func (c *CappedBuyBoxTier) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewCappedBuyBoxTier starts a capped buy box tier in status idle.
func NewCappedBuyBoxTier(code string, name string) *CappedBuyBoxTier {
	return &CappedBuyBoxTier{
		Code:     code,
		Name:     name,
		Archived: false,
		Region:   "",
		Capacity: 0,
		Maximum:  0.0,
		Pinned:   false,
		Margin:   0.0,
		Locale:   "",
		Active:   false,
		Status:   CappedBuyBoxTierStatusIdle,
	}
}

// CappedBuyBoxTierRule is a rule a capped buy box tier must pass. Check returns its problems, or none.
type CappedBuyBoxTierRule interface {
	Check(item *CappedBuyBoxTier) []string
}

type CappedBuyBoxTierNameLengthRule struct {
	MaxLength int
}

var _ CappedBuyBoxTierRule = (*CappedBuyBoxTierNameLengthRule)(nil)

func (c *CappedBuyBoxTierNameLengthRule) Check(item *CappedBuyBoxTier) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedBuyBoxTierLocaleLengthRule struct {
	MaxLength int
}

var _ CappedBuyBoxTierRule = (*CappedBuyBoxTierLocaleLengthRule)(nil)

func (c *CappedBuyBoxTierLocaleLengthRule) Check(item *CappedBuyBoxTier) []string {
	size := len(item.Locale)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedBuyBoxTierMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ CappedBuyBoxTierRule = (*CappedBuyBoxTierMaximumRangeRule)(nil)

func (c *CappedBuyBoxTierMaximumRangeRule) Check(item *CappedBuyBoxTier) []string {
	value := item.Maximum
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedBuyBoxTierCapacityRangeRule struct {
	Min int
	Max int
}

var _ CappedBuyBoxTierRule = (*CappedBuyBoxTierCapacityRangeRule)(nil)

func (c *CappedBuyBoxTierCapacityRangeRule) Check(item *CappedBuyBoxTier) []string {
	value := item.Capacity
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, c.Max))
	}
	return problems
}

// CappedBuyBoxTierValidator runs every rule of a capped buy box tier.
type CappedBuyBoxTierValidator struct {
	Rules []CappedBuyBoxTierRule
}

func (c *CappedBuyBoxTierValidator) Validate(item *CappedBuyBoxTier) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedBuyBoxTierValidator) RequireValid(item *CappedBuyBoxTier) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedBuyBoxTierValidator) ValidateAll(items []*CappedBuyBoxTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedBuyBoxTierValidator() *CappedBuyBoxTierValidator {
	return &CappedBuyBoxTierValidator{
		Rules: []CappedBuyBoxTierRule{
			&CappedBuyBoxTierNameLengthRule{MaxLength: 120},
			&CappedBuyBoxTierLocaleLengthRule{MaxLength: 16},
			&CappedBuyBoxTierMaximumRangeRule{Min: 3.2, Max: 1241.7},
			&CappedBuyBoxTierCapacityRangeRule{Min: 80, Max: 255},
		},
	}
}

// CappedBuyBoxTierStore keeps capped buy box tiers by code.
type CappedBuyBoxTierStore interface {
	Find(code string) (*CappedBuyBoxTier, bool)
	Save(item *CappedBuyBoxTier)
	Remove(code string) bool
	List() []*CappedBuyBoxTier
}

// MemoryCappedBuyBoxTierStore keeps records in memory, in the order they were first saved.
type MemoryCappedBuyBoxTierStore struct {
	Items map[string]*CappedBuyBoxTier
	Order []string
}

var _ CappedBuyBoxTierStore = (*MemoryCappedBuyBoxTierStore)(nil)

func (m *MemoryCappedBuyBoxTierStore) Find(code string) (*CappedBuyBoxTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedBuyBoxTierStore) Save(item *CappedBuyBoxTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedBuyBoxTierStore) Remove(code string) bool {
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

func (m *MemoryCappedBuyBoxTierStore) List() []*CappedBuyBoxTier {
	out := []*CappedBuyBoxTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedBuyBoxTierStore() CappedBuyBoxTierStore {
	return &MemoryCappedBuyBoxTierStore{Items: map[string]*CappedBuyBoxTier{}, Order: []string{}}
}

// CachedCappedBuyBoxTierStore serves reads from a short-lived cache in front of another store.
type CachedCappedBuyBoxTierStore struct {
	Inner  CappedBuyBoxTierStore
	Cache  *cache.TTLCache[*CappedBuyBoxTier]
	Hits   int
	Misses int
}

var _ CappedBuyBoxTierStore = (*CachedCappedBuyBoxTierStore)(nil)

func (c *CachedCappedBuyBoxTierStore) Find(code string) (*CappedBuyBoxTier, bool) {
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

func (c *CachedCappedBuyBoxTierStore) Save(item *CappedBuyBoxTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedBuyBoxTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedBuyBoxTierStore) List() []*CappedBuyBoxTier {
	return c.Inner.List()
}

func NewCachedCappedBuyBoxTierStore(inner CappedBuyBoxTierStore, ttl int, clockValue clock.Clock) CappedBuyBoxTierStore {
	return &CachedCappedBuyBoxTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedBuyBoxTier](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedBuyBoxTierQuery selects capped buy box tiers. Empty fields match all.
type CappedBuyBoxTierQuery struct {
	Region      string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (c *CappedBuyBoxTierQuery) Matches(item *CappedBuyBoxTier) bool {
	if c.Region != "" && text.Normalize(item.Region) != text.Normalize(c.Region) {
		return false
	}
	if item.Capacity < c.MinCapacity {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedBuyBoxTierQuery) Apply(items []*CappedBuyBoxTier) []*CappedBuyBoxTier {
	matched := collections.Filter(items, func(candidate *CappedBuyBoxTier) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedBuyBoxTiers(store CappedBuyBoxTierStore, query *CappedBuyBoxTierQuery) []*CappedBuyBoxTier {
	return query.Apply(store.List())
}

// CappedBuyBoxTierModifier is one step of the capped buy box tier calculation.
type CappedBuyBoxTierModifier interface {
	Describe() string
	Adjust(item *CappedBuyBoxTier, value float64) float64
}

type PercentCappedBuyBoxTierAdjuster struct {
	Percent float64
}

var _ CappedBuyBoxTierModifier = (*PercentCappedBuyBoxTierAdjuster)(nil)

func (p *PercentCappedBuyBoxTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCappedBuyBoxTierAdjuster) Adjust(item *CappedBuyBoxTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedCappedBuyBoxTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedBuyBoxTierModifier = (*FlaggedCappedBuyBoxTierAdjuster)(nil)

func (f *FlaggedCappedBuyBoxTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedBuyBoxTierAdjuster) Adjust(item *CappedBuyBoxTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RegionCappedBuyBoxTierAdjuster struct {
	Factors map[string]float64
}

var _ CappedBuyBoxTierModifier = (*RegionCappedBuyBoxTierAdjuster)(nil)

func (r *RegionCappedBuyBoxTierAdjuster) Describe() string {
	return "by region"
}

func (r *RegionCappedBuyBoxTierAdjuster) Adjust(item *CappedBuyBoxTier, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CappedBuyBoxTierCapacityOffsetAdjuster struct {
	Weight float64
}

var _ CappedBuyBoxTierModifier = (*CappedBuyBoxTierCapacityOffsetAdjuster)(nil)

func (c *CappedBuyBoxTierCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", c.Weight)
}

func (c *CappedBuyBoxTierCapacityOffsetAdjuster) Adjust(item *CappedBuyBoxTier, value float64) float64 {
	return value + float64(item.Capacity)*c.Weight
}

// CappedBuyBoxTierEngine runs the capped buy box tier steps in order and keeps a trace of each.
type CappedBuyBoxTierEngine struct {
	Steps   []CappedBuyBoxTierModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedBuyBoxTierEngine) Price(item *CappedBuyBoxTier) float64 {
	current := item.WeightedLoad()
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

func (c *CappedBuyBoxTierEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedBuyBoxTierEngine) EvaluateAll(items []*CappedBuyBoxTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCappedBuyBoxTierEngine(flagsValue *flags.Registry) *CappedBuyBoxTierEngine {
	return &CappedBuyBoxTierEngine{
		Steps: []CappedBuyBoxTierModifier{
			&PercentCappedBuyBoxTierAdjuster{Percent: -11.6},
			&FlaggedCappedBuyBoxTierAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-buy-box-tier-capped",
				Percent: 5.4,
			},
			&RegionCappedBuyBoxTierAdjuster{Factors: map[string]float64{"online": 1.39}},
			&CappedBuyBoxTierCapacityOffsetAdjuster{Weight: 1.26},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 65584.4,
	}
}

// CappedBuyBoxTierView how screens and exports show a capped buy box tier.
type CappedBuyBoxTierView struct {
	CodeText     string
	NameText     string
	Archived     string
	Region       string
	CapacityText string
	Maximum      string
	PinnedText   string
	Margin       string
	LocaleText   string
	Active       string
	StatusLabel  string
}

func ToCappedBuyBoxTierView(item *CappedBuyBoxTier) *CappedBuyBoxTierView {
	return &CappedBuyBoxTierView{
		CodeText:     item.Code,
		NameText:     item.Name,
		Archived:     fmt.Sprintf("%v", item.Archived),
		Region:       item.Region,
		CapacityText: strconv.Itoa(item.Capacity),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		PinnedText:   fmt.Sprintf("%v", item.Pinned),
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		LocaleText:   item.Locale,
		Active:       fmt.Sprintf("%v", item.Active),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCappedBuyBoxTierViews(items []*CappedBuyBoxTier) []*CappedBuyBoxTierView {
	views := []*CappedBuyBoxTierView{}
	for _, item := range items {
		views = append(views, ToCappedBuyBoxTierView(item))
	}
	return views
}

func SumCappedBuyBoxTierView(view *CappedBuyBoxTierView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return float64(parsedCapacity) + parsedMaximum + parsedMargin, nil
}

// CappedBuyBoxTierReport totals of capped buy box tiers by region.
type CappedBuyBoxTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedBuyBoxTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedBuyBoxTierReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"region", "count", "total", "share"})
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

func BuildCappedBuyBoxTierReport(title string, items []*CappedBuyBoxTier, clockValue clock.Clock) *CappedBuyBoxTierReport {
	groups := collections.GroupBy(items, func(entry *CappedBuyBoxTier) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CappedBuyBoxTier) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &CappedBuyBoxTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeCappedBuyBoxTier runs the default retry policy against a probe that succeeds late.
func ProbeCappedBuyBoxTier() int {
	policy := retry.DefaultPolicy("capped-buy-box-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CappedBuyBoxTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.21
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyCappedBuyBoxTier names the band a capped buy box tier score falls in.
func ClassifyCappedBuyBoxTier(score float64) string {
	if score < 8.5 {
		return "watch"
	}
	if score < 56.8 {
		return "critical"
	}
	if score < 79.9 {
		return "medium"
	}
	if score < 82.7 {
		return "elevated"
	}
	return "low"
}

func CappedBuyBoxTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
