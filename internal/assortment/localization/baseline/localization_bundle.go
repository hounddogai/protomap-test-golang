package baseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationBundleStatus where a localization bundle is in its life cycle.
type LocalizationBundleStatus string

const (
	LocalizationBundleStatusCreated   LocalizationBundleStatus = "created"
	LocalizationBundleStatusValidated LocalizationBundleStatus = "validated"
	LocalizationBundleStatusPublished LocalizationBundleStatus = "published"
	LocalizationBundleStatusRetired   LocalizationBundleStatus = "retired"
)

// LocalizationBundle is one localization bundle, with what the planners need to act on it.
type LocalizationBundle struct {
	Code      string
	Label     string
	Ratio     float64
	ListPrice float64
	Revision  int
	Capacity  int
	Rate      float64
	Status    LocalizationBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationBundle) IsTerminal() bool {
	switch l.Status {
	case LocalizationBundleStatusRetired:
		return true
	}
	return false
}

func (l *LocalizationBundle) CanMoveTo(next LocalizationBundleStatus) bool {
	switch l.Status {
	case LocalizationBundleStatusCreated:
		return next == LocalizationBundleStatusRetired
	case LocalizationBundleStatusValidated:
		switch next {
		case LocalizationBundleStatusRetired:
			return true
		}
		return false
	case LocalizationBundleStatusPublished:
		return next == LocalizationBundleStatusRetired
	}
	return false
}

func (l *LocalizationBundle) MoveTo(next LocalizationBundleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization bundle %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Revision += 1
	return nil
}

func (l *LocalizationBundle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "localization bundle", l.Code)
}

func (l *LocalizationBundle) ProjectedLoad() float64 {
	return math.Round(l.Rate*float64(l.Capacity)*100) / 100
}

func (l *LocalizationBundle) Copy() *LocalizationBundle {
	return &LocalizationBundle{
		Code:      l.Code,
		Label:     l.Label,
		Ratio:     l.Ratio,
		ListPrice: l.ListPrice,
		Revision:  l.Revision,
		Capacity:  l.Capacity,
		Rate:      l.Rate,
		Status:    l.Status,
	}
}

func (l *LocalizationBundle) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLocalizationBundle starts a localization bundle in status created.
func NewLocalizationBundle(code string, label string) *LocalizationBundle {
	return &LocalizationBundle{
		Code:      code,
		Label:     label,
		Ratio:     0.0,
		ListPrice: 0.0,
		Revision:  0,
		Capacity:  0,
		Rate:      0.0,
		Status:    LocalizationBundleStatusCreated,
	}
}

// LocalizationBundleRule is a rule a localization bundle must pass. Check returns its problems, or none.
type LocalizationBundleRule interface {
	Check(item *LocalizationBundle) []string
}

type LocalizationBundleLabelLengthRule struct {
	MaxLength int
}

var _ LocalizationBundleRule = (*LocalizationBundleLabelLengthRule)(nil)

func (l *LocalizationBundleLabelLengthRule) Check(item *LocalizationBundle) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationBundleCapacityRangeRule struct {
	Min int
	Max int
}

var _ LocalizationBundleRule = (*LocalizationBundleCapacityRangeRule)(nil)

func (l *LocalizationBundleCapacityRangeRule) Check(item *LocalizationBundle) []string {
	value := item.Capacity
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, l.Max))
	}
	return problems
}

type LocalizationBundleRequiredCodeRule struct {
	Message string
}

var _ LocalizationBundleRule = (*LocalizationBundleRequiredCodeRule)(nil)

func (l *LocalizationBundleRequiredCodeRule) Check(item *LocalizationBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationBundleCodeLengthRule struct {
	MaxLength int
}

var _ LocalizationBundleRule = (*LocalizationBundleCodeLengthRule)(nil)

func (l *LocalizationBundleCodeLengthRule) Check(item *LocalizationBundle) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LocalizationBundleValidator runs every rule of a localization bundle.
type LocalizationBundleValidator struct {
	Rules []LocalizationBundleRule
}

func (l *LocalizationBundleValidator) Validate(item *LocalizationBundle) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LocalizationBundleValidator) RequireValid(item *LocalizationBundle) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationBundleValidator) ValidateAll(items []*LocalizationBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationBundleValidator() *LocalizationBundleValidator {
	return &LocalizationBundleValidator{
		Rules: []LocalizationBundleRule{
			&LocalizationBundleLabelLengthRule{MaxLength: 120},
			&LocalizationBundleCapacityRangeRule{Min: 32, Max: 80},
			&LocalizationBundleRequiredCodeRule{Message: "localization bundle needs this field"},
			&LocalizationBundleCodeLengthRule{MaxLength: 1000},
		},
	}
}

// LocalizationBundleStore keeps localization bundles by code.
type LocalizationBundleStore interface {
	Find(code string) (*LocalizationBundle, bool)
	Save(item *LocalizationBundle)
	Remove(code string) bool
	List() []*LocalizationBundle
}

// MemoryLocalizationBundleStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationBundleStore struct {
	Items map[string]*LocalizationBundle
	Order []string
}

var _ LocalizationBundleStore = (*MemoryLocalizationBundleStore)(nil)

func (m *MemoryLocalizationBundleStore) Find(code string) (*LocalizationBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationBundleStore) Save(item *LocalizationBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationBundleStore) Remove(code string) bool {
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

func (m *MemoryLocalizationBundleStore) List() []*LocalizationBundle {
	out := []*LocalizationBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationBundleStore() LocalizationBundleStore {
	return &MemoryLocalizationBundleStore{Items: map[string]*LocalizationBundle{}, Order: []string{}}
}

// CachedLocalizationBundleStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationBundleStore struct {
	Inner  LocalizationBundleStore
	Cache  *cache.TTLCache[*LocalizationBundle]
	Hits   int
	Misses int
}

var _ LocalizationBundleStore = (*CachedLocalizationBundleStore)(nil)

func (c *CachedLocalizationBundleStore) Find(code string) (*LocalizationBundle, bool) {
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

func (c *CachedLocalizationBundleStore) Save(item *LocalizationBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationBundleStore) List() []*LocalizationBundle {
	return c.Inner.List()
}

func NewCachedLocalizationBundleStore(inner LocalizationBundleStore, ttl int, clockValue clock.Clock) LocalizationBundleStore {
	return &CachedLocalizationBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationBundleQuery selects localization bundles. Empty fields match all.
type LocalizationBundleQuery struct {
	Label    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (l *LocalizationBundleQuery) Matches(item *LocalizationBundle) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.Rate < l.MinRate {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationBundleQuery) Apply(items []*LocalizationBundle) []*LocalizationBundle {
	matched := collections.Filter(items, func(candidate *LocalizationBundle) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationBundles(store LocalizationBundleStore, query *LocalizationBundleQuery) []*LocalizationBundle {
	return query.Apply(store.List())
}

// LocalizationBundleStep is one step of the localization bundle calculation.
type LocalizationBundleStep interface {
	Describe() string
	Adjust(item *LocalizationBundle, value float64) float64
}

type LocalizationBundleRatioOffsetAdjuster struct {
	Weight float64
}

var _ LocalizationBundleStep = (*LocalizationBundleRatioOffsetAdjuster)(nil)

func (l *LocalizationBundleRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", l.Weight)
}

func (l *LocalizationBundleRatioOffsetAdjuster) Adjust(item *LocalizationBundle, value float64) float64 {
	return value + item.Ratio*l.Weight
}

type FlaggedLocalizationBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LocalizationBundleStep = (*FlaggedLocalizationBundleAdjuster)(nil)

func (f *FlaggedLocalizationBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLocalizationBundleAdjuster) Adjust(item *LocalizationBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumLocalizationBundleAdjuster struct {
	Minimum float64
}

var _ LocalizationBundleStep = (*MinimumLocalizationBundleAdjuster)(nil)

func (m *MinimumLocalizationBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLocalizationBundleAdjuster) Adjust(item *LocalizationBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelLocalizationBundleAdjuster struct {
	Factors map[string]float64
}

var _ LocalizationBundleStep = (*LabelLocalizationBundleAdjuster)(nil)

func (l *LabelLocalizationBundleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelLocalizationBundleAdjuster) Adjust(item *LocalizationBundle, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// LocalizationBundleEngine runs the localization bundle steps in order and keeps a trace of each.
type LocalizationBundleEngine struct {
	Steps   []LocalizationBundleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LocalizationBundleEngine) Evaluate(item *LocalizationBundle) float64 {
	current := item.ProjectedLoad()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LocalizationBundleEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LocalizationBundleEngine) EvaluateAll(items []*LocalizationBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLocalizationBundleEngine(flagsValue *flags.Registry) *LocalizationBundleEngine {
	return &LocalizationBundleEngine{
		Steps: []LocalizationBundleStep{
			&LocalizationBundleRatioOffsetAdjuster{Weight: 1.05},
			&FlaggedLocalizationBundleAdjuster{
				Flags:   flagsValue,
				Flag:    "localization-bundle-tiered",
				Percent: 4.2,
			},
			&MinimumLocalizationBundleAdjuster{Minimum: 35.7},
			&LabelLocalizationBundleAdjuster{
				Factors: map[string]float64{"south": 0.87, "central": 1.13, "retail": 1.07},
			},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 32059.2,
	}
}

// LocalizationBundleReport totals of localization bundles by label.
type LocalizationBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LocalizationBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LocalizationBundleReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLocalizationBundleReport(title string, items []*LocalizationBundle, clockValue clock.Clock) *LocalizationBundleReport {
	groups := collections.GroupBy(items, func(entry *LocalizationBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LocalizationBundle) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &LocalizationBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func LocalizationBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.58
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// LocalizationBundleBudgetFit counts how many amounts fit in a budget of 86195.0, in order.
func LocalizationBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 86195.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeLocalizationBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
