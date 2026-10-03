package agreement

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

// WeightedPreferenceBaselineStatus where a weighted preference baseline is in its life cycle.
type WeightedPreferenceBaselineStatus string

const (
	WeightedPreferenceBaselineStatusDraft     WeightedPreferenceBaselineStatus = "draft"
	WeightedPreferenceBaselineStatusPending   WeightedPreferenceBaselineStatus = "pending"
	WeightedPreferenceBaselineStatusActive    WeightedPreferenceBaselineStatus = "active"
	WeightedPreferenceBaselineStatusSuspended WeightedPreferenceBaselineStatus = "suspended"
	WeightedPreferenceBaselineStatusClosed    WeightedPreferenceBaselineStatus = "closed"
)

// WeightedPreferenceBaseline is one weighted preference baseline, with what the planners need to act on it.
type WeightedPreferenceBaseline struct {
	Code         string
	Name         string
	OwnerID      string
	Active       bool
	Ratio        float64
	Locale       string
	ContactEmail string
	FloorValue   float64
	Score        float64
	Tags         []string
	Capacity     int
	Status       WeightedPreferenceBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedPreferenceBaseline) IsTerminal() bool {
	switch w.Status {
	case WeightedPreferenceBaselineStatusClosed:
		return true
	}
	return false
}

func (w *WeightedPreferenceBaseline) CanMoveTo(next WeightedPreferenceBaselineStatus) bool {
	switch w.Status {
	case WeightedPreferenceBaselineStatusDraft:
		switch next {
		case WeightedPreferenceBaselineStatusSuspended:
			return true
		}
		return false
	case WeightedPreferenceBaselineStatusPending:
		return next == WeightedPreferenceBaselineStatusActive
	case WeightedPreferenceBaselineStatusActive:
		return next == WeightedPreferenceBaselineStatusSuspended
	case WeightedPreferenceBaselineStatusSuspended:
		return next == WeightedPreferenceBaselineStatusClosed
	}
	return false
}

func (w *WeightedPreferenceBaseline) MoveTo(next WeightedPreferenceBaselineStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted preference baseline %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedPreferenceBaseline) Label() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Name)
}

func (w *WeightedPreferenceBaseline) HasTag(tag string) bool {
	for _, candidate := range w.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (w *WeightedPreferenceBaseline) WeightedTotal() float64 {
	return math.Round((w.FloorValue-float64(w.Capacity))*100) / 100
}

func (w *WeightedPreferenceBaseline) Copy() *WeightedPreferenceBaseline {
	return &WeightedPreferenceBaseline{
		Code:         w.Code,
		Name:         w.Name,
		OwnerID:      w.OwnerID,
		Active:       w.Active,
		Ratio:        w.Ratio,
		Locale:       w.Locale,
		ContactEmail: w.ContactEmail,
		FloorValue:   w.FloorValue,
		Score:        w.Score,
		Tags:         w.Tags,
		Capacity:     w.Capacity,
		Status:       w.Status,
	}
}

func (w *WeightedPreferenceBaseline) GroupKey() string {
	return text.Normalize(w.Locale)
}

// NewWeightedPreferenceBaseline starts a weighted preference baseline in status draft.
func NewWeightedPreferenceBaseline(code string, name string) *WeightedPreferenceBaseline {
	return &WeightedPreferenceBaseline{
		Code:         code,
		Name:         name,
		OwnerID:      "",
		Active:       false,
		Ratio:        0.0,
		Locale:       "",
		ContactEmail: "",
		FloorValue:   0.0,
		Score:        0.0,
		Tags:         []string{},
		Capacity:     0,
		Status:       WeightedPreferenceBaselineStatusDraft,
	}
}

// WeightedPreferenceBaselineRule is a rule a weighted preference baseline must pass. Check returns its
// problems, or none.
type WeightedPreferenceBaselineRule interface {
	Check(item *WeightedPreferenceBaseline) []string
}

type WeightedPreferenceBaselineLocaleLengthRule struct {
	MaxLength int
}

var _ WeightedPreferenceBaselineRule = (*WeightedPreferenceBaselineLocaleLengthRule)(nil)

func (w *WeightedPreferenceBaselineLocaleLengthRule) Check(item *WeightedPreferenceBaseline) []string {
	size := len(item.Locale)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedPreferenceBaselineScoreRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedPreferenceBaselineRule = (*WeightedPreferenceBaselineScoreRangeRule)(nil)

func (w *WeightedPreferenceBaselineScoreRangeRule) Check(item *WeightedPreferenceBaseline) []string {
	value := item.Score
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedPreferenceBaselineAllowedLocaleRule struct {
	Allowed []string
}

var _ WeightedPreferenceBaselineRule = (*WeightedPreferenceBaselineAllowedLocaleRule)(nil)

func (w *WeightedPreferenceBaselineAllowedLocaleRule) Check(item *WeightedPreferenceBaseline) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Locale)) {
		return []string{fmt.Sprintf("locale %v is expired", item.Locale)}
	}
	return []string{}
}

type WeightedPreferenceBaselineCodeLengthRule struct {
	MaxLength int
}

var _ WeightedPreferenceBaselineRule = (*WeightedPreferenceBaselineCodeLengthRule)(nil)

func (w *WeightedPreferenceBaselineCodeLengthRule) Check(item *WeightedPreferenceBaseline) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedPreferenceBaselineFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedPreferenceBaselineRule = (*WeightedPreferenceBaselineFloorValueRangeRule)(nil)

func (w *WeightedPreferenceBaselineFloorValueRangeRule) Check(item *WeightedPreferenceBaseline) []string {
	value := item.FloorValue
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedPreferenceBaselineCapacityRangeRule struct {
	Min int
	Max int
}

var _ WeightedPreferenceBaselineRule = (*WeightedPreferenceBaselineCapacityRangeRule)(nil)

func (w *WeightedPreferenceBaselineCapacityRangeRule) Check(item *WeightedPreferenceBaseline) []string {
	value := item.Capacity
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, w.Max))
	}
	return problems
}

// WeightedPreferenceBaselineValidator runs every rule of a weighted preference baseline.
type WeightedPreferenceBaselineValidator struct {
	Rules []WeightedPreferenceBaselineRule
}

func (w *WeightedPreferenceBaselineValidator) Validate(item *WeightedPreferenceBaseline) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedPreferenceBaselineValidator) RequireValid(item *WeightedPreferenceBaseline) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedPreferenceBaselineValidator) ValidateAll(items []*WeightedPreferenceBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedPreferenceBaselineValidator() *WeightedPreferenceBaselineValidator {
	return &WeightedPreferenceBaselineValidator{
		Rules: []WeightedPreferenceBaselineRule{
			&WeightedPreferenceBaselineLocaleLengthRule{MaxLength: 32},
			&WeightedPreferenceBaselineScoreRangeRule{Min: 7.0, Max: 1399.8},
			&WeightedPreferenceBaselineAllowedLocaleRule{Allowed: []string{"lenient", "pending", "default"}},
			&WeightedPreferenceBaselineCodeLengthRule{MaxLength: 1000},
			&WeightedPreferenceBaselineFloorValueRangeRule{Min: 1.1, Max: 1667.8},
			&WeightedPreferenceBaselineCapacityRangeRule{Min: 3600, Max: 86400},
		},
	}
}

// WeightedPreferenceBaselineStore keeps weighted preference baselines by code.
type WeightedPreferenceBaselineStore interface {
	Find(code string) (*WeightedPreferenceBaseline, bool)
	Save(item *WeightedPreferenceBaseline)
	Remove(code string) bool
	List() []*WeightedPreferenceBaseline
}

// MemoryWeightedPreferenceBaselineStore keeps records in memory, in the order they were first saved.
type MemoryWeightedPreferenceBaselineStore struct {
	Items map[string]*WeightedPreferenceBaseline
	Order []string
}

var _ WeightedPreferenceBaselineStore = (*MemoryWeightedPreferenceBaselineStore)(nil)

func (m *MemoryWeightedPreferenceBaselineStore) Find(code string) (*WeightedPreferenceBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedPreferenceBaselineStore) Save(item *WeightedPreferenceBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedPreferenceBaselineStore) Remove(code string) bool {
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

func (m *MemoryWeightedPreferenceBaselineStore) List() []*WeightedPreferenceBaseline {
	out := []*WeightedPreferenceBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedPreferenceBaselineStore() WeightedPreferenceBaselineStore {
	return &MemoryWeightedPreferenceBaselineStore{
		Items: map[string]*WeightedPreferenceBaseline{},
		Order: []string{},
	}
}

// CachedWeightedPreferenceBaselineStore serves reads from a short-lived cache in front of another store.
type CachedWeightedPreferenceBaselineStore struct {
	Inner  WeightedPreferenceBaselineStore
	Cache  *cache.TTLCache[*WeightedPreferenceBaseline]
	Hits   int
	Misses int
}

var _ WeightedPreferenceBaselineStore = (*CachedWeightedPreferenceBaselineStore)(nil)

func (c *CachedWeightedPreferenceBaselineStore) Find(code string) (*WeightedPreferenceBaseline, bool) {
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

func (c *CachedWeightedPreferenceBaselineStore) Save(item *WeightedPreferenceBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedPreferenceBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedPreferenceBaselineStore) List() []*WeightedPreferenceBaseline {
	return c.Inner.List()
}

func NewCachedWeightedPreferenceBaselineStore(inner WeightedPreferenceBaselineStore, ttl int, clockValue clock.Clock) WeightedPreferenceBaselineStore {
	return &CachedWeightedPreferenceBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedPreferenceBaseline](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedPreferenceBaselineQuery selects weighted preference baselines. Empty fields match all.
type WeightedPreferenceBaselineQuery struct {
	Locale   string
	MinScore float64
	Statuses []string
	Limit    int
}

func (w *WeightedPreferenceBaselineQuery) Matches(item *WeightedPreferenceBaseline) bool {
	if w.Locale != "" && text.Normalize(item.Locale) != text.Normalize(w.Locale) {
		return false
	}
	if item.Score < w.MinScore {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedPreferenceBaselineQuery) Apply(items []*WeightedPreferenceBaseline) []*WeightedPreferenceBaseline {
	matched := collections.Filter(items, func(candidate *WeightedPreferenceBaseline) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedPreferenceBaselines(store WeightedPreferenceBaselineStore, query *WeightedPreferenceBaselineQuery) []*WeightedPreferenceBaseline {
	return query.Apply(store.List())
}

// WeightedPreferenceBaselineFactor is one step of the weighted preference baseline calculation.
type WeightedPreferenceBaselineFactor interface {
	Describe() string
	Adjust(item *WeightedPreferenceBaseline, value float64) float64
}

type CapWeightedPreferenceBaselineAdjuster struct {
	Cap float64
}

var _ WeightedPreferenceBaselineFactor = (*CapWeightedPreferenceBaselineAdjuster)(nil)

func (c *CapWeightedPreferenceBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWeightedPreferenceBaselineAdjuster) Adjust(item *WeightedPreferenceBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingWeightedPreferenceBaselineAdjuster struct {
	Step float64
}

var _ WeightedPreferenceBaselineFactor = (*RoundingWeightedPreferenceBaselineAdjuster)(nil)

func (r *RoundingWeightedPreferenceBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedPreferenceBaselineAdjuster) Adjust(item *WeightedPreferenceBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumWeightedPreferenceBaselineAdjuster struct {
	Minimum float64
}

var _ WeightedPreferenceBaselineFactor = (*MinimumWeightedPreferenceBaselineAdjuster)(nil)

func (m *MinimumWeightedPreferenceBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedPreferenceBaselineAdjuster) Adjust(item *WeightedPreferenceBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type WeightedPreferenceBaselineCapacityOffsetAdjuster struct {
	Weight float64
}

var _ WeightedPreferenceBaselineFactor = (*WeightedPreferenceBaselineCapacityOffsetAdjuster)(nil)

func (w *WeightedPreferenceBaselineCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", w.Weight)
}

func (w *WeightedPreferenceBaselineCapacityOffsetAdjuster) Adjust(item *WeightedPreferenceBaseline, value float64) float64 {
	return value + float64(item.Capacity)*w.Weight
}

type LocaleWeightedPreferenceBaselineAdjuster struct {
	Factors map[string]float64
}

var _ WeightedPreferenceBaselineFactor = (*LocaleWeightedPreferenceBaselineAdjuster)(nil)

func (l *LocaleWeightedPreferenceBaselineAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleWeightedPreferenceBaselineAdjuster) Adjust(item *WeightedPreferenceBaseline, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedWeightedPreferenceBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedPreferenceBaselineFactor = (*FlaggedWeightedPreferenceBaselineAdjuster)(nil)

func (f *FlaggedWeightedPreferenceBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedPreferenceBaselineAdjuster) Adjust(item *WeightedPreferenceBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// WeightedPreferenceBaselineEngine runs the weighted preference baseline steps in order and keeps a trace of
// each.
type WeightedPreferenceBaselineEngine struct {
	Steps   []WeightedPreferenceBaselineFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedPreferenceBaselineEngine) Evaluate(item *WeightedPreferenceBaseline) float64 {
	current := item.WeightedTotal()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedPreferenceBaselineEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedPreferenceBaselineEngine) EvaluateAll(items []*WeightedPreferenceBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWeightedPreferenceBaselineEngine(flagsValue *flags.Registry) *WeightedPreferenceBaselineEngine {
	return &WeightedPreferenceBaselineEngine{
		Steps: []WeightedPreferenceBaselineFactor{
			&CapWeightedPreferenceBaselineAdjuster{Cap: 16380.0},
			&RoundingWeightedPreferenceBaselineAdjuster{Step: 1.0},
			&MinimumWeightedPreferenceBaselineAdjuster{Minimum: 21.9},
			&WeightedPreferenceBaselineCapacityOffsetAdjuster{Weight: 0.32},
			&LocaleWeightedPreferenceBaselineAdjuster{
				Factors: map[string]float64{"north": 1.35, "retail": 1.36, "online": 1.07},
			},
			&FlaggedWeightedPreferenceBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-preference-baseline-legacy",
				Percent: 7.4,
			},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 36856.1,
	}
}

// WeightedPreferenceBaselineReport totals of weighted preference baselines by locale.
type WeightedPreferenceBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedPreferenceBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedPreferenceBaselineReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedPreferenceBaselineReport(title string, items []*WeightedPreferenceBaseline, clockValue clock.Clock) *WeightedPreferenceBaselineReport {
	groups := collections.GroupBy(items, func(entry *WeightedPreferenceBaseline) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedPreferenceBaseline) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedPreferenceBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedPreferenceBaselineManager moves weighted preference baselines through their life cycle and keeps a
// journal of what it did.
type WeightedPreferenceBaselineManager struct {
	Store     WeightedPreferenceBaselineStore
	Validator *WeightedPreferenceBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedPreferenceBaselineEngine
}

func (w *WeightedPreferenceBaselineManager) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedPreferenceBaselineManager) Advance(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted preference baseline %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedPreferenceBaselineStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (w *WeightedPreferenceBaselineManager) Retire(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted preference baseline %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedPreferenceBaselineStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (w *WeightedPreferenceBaselineManager) Estimate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted preference baseline %v not found", code)
	}
	result := w.Engine.Evaluate(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedPreferenceBaselineManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedPreferenceBaselineManager(store WeightedPreferenceBaselineStore, clockValue clock.Clock, flagsValue *flags.Registry) *WeightedPreferenceBaselineManager {
	return &WeightedPreferenceBaselineManager{
		Store:     store,
		Validator: DefaultWeightedPreferenceBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedPreferenceBaselineEngine(flagsValue),
	}
}

func WeightedPreferenceBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeWeightedPreferenceBaselineCode puts a weighted preference baseline code in its canonical WPB-
// form.
func NormalizeWeightedPreferenceBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WPB-") {
		return clean
	}
	return fmt.Sprintf("WPB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyWeightedPreferenceBaseline names the band a weighted preference baseline score falls in.
func ClassifyWeightedPreferenceBaseline(score float64) string {
	if score < 56.9 {
		return "minimal"
	}
	if score < 59.2 {
		return "ok"
	}
	if score < 93.3 {
		return "elevated"
	}
	return "watch"
}

func WeightedPreferenceBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.71
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
