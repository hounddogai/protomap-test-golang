package baseline

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationOverrideStatus where a localization override is in its life cycle.
type LocalizationOverrideStatus string

const (
	LocalizationOverrideStatusNew     LocalizationOverrideStatus = "new"
	LocalizationOverrideStatusQueued  LocalizationOverrideStatus = "queued"
	LocalizationOverrideStatusRunning LocalizationOverrideStatus = "running"
	LocalizationOverrideStatusDone    LocalizationOverrideStatus = "done"
	LocalizationOverrideStatusFailed  LocalizationOverrideStatus = "failed"
)

// LocalizationOverride is a localization override as the localization team keeps it.
type LocalizationOverride struct {
	Code         string
	Title        string
	UpdatedAt    int
	ContactEmail string
	Cost         float64
	UnitPrice    float64
	Archived     bool
	Maximum      float64
	Aisle        string
	Status       LocalizationOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationOverride) IsTerminal() bool {
	switch l.Status {
	case LocalizationOverrideStatusFailed:
		return true
	}
	return false
}

func (l *LocalizationOverride) CanMoveTo(next LocalizationOverrideStatus) bool {
	switch l.Status {
	case LocalizationOverrideStatusNew:
		return next == LocalizationOverrideStatusQueued || next == LocalizationOverrideStatusDone
	case LocalizationOverrideStatusQueued:
		return next == LocalizationOverrideStatusRunning || next == LocalizationOverrideStatusFailed
	case LocalizationOverrideStatusRunning:
		switch next {
		case LocalizationOverrideStatusDone, LocalizationOverrideStatusFailed:
			return true
		}
		return false
	case LocalizationOverrideStatusDone:
		return next == LocalizationOverrideStatusFailed
	}
	return false
}

func (l *LocalizationOverride) MoveTo(next LocalizationOverrideStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization override %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (l *LocalizationOverride) Label() string {
	return fmt.Sprintf("%v %v", "localization override", l.Code)
}

func (l *LocalizationOverride) EffectiveValue() float64 {
	return math.Round(l.Cost*l.UnitPrice*100) / 100
}

func (l *LocalizationOverride) Copy() *LocalizationOverride {
	return &LocalizationOverride{
		Code:         l.Code,
		Title:        l.Title,
		UpdatedAt:    l.UpdatedAt,
		ContactEmail: l.ContactEmail,
		Cost:         l.Cost,
		UnitPrice:    l.UnitPrice,
		Archived:     l.Archived,
		Maximum:      l.Maximum,
		Aisle:        l.Aisle,
		Status:       l.Status,
	}
}

func (l *LocalizationOverride) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLocalizationOverride starts a localization override in status new.
func NewLocalizationOverride(code string, title string) *LocalizationOverride {
	return &LocalizationOverride{
		Code:         code,
		Title:        title,
		UpdatedAt:    0,
		ContactEmail: "",
		Cost:         0.0,
		UnitPrice:    0.0,
		Archived:     false,
		Maximum:      0.0,
		Aisle:        "",
		Status:       LocalizationOverrideStatusNew,
	}
}

// LocalizationOverrideRule is a rule a localization override must pass. Check returns its problems, or none.
type LocalizationOverrideRule interface {
	Check(item *LocalizationOverride) []string
}

type LocalizationOverrideTitleLengthRule struct {
	MaxLength int
}

var _ LocalizationOverrideRule = (*LocalizationOverrideTitleLengthRule)(nil)

func (l *LocalizationOverrideTitleLengthRule) Check(item *LocalizationOverride) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationOverrideAllowedAisleRule struct {
	Allowed []string
}

var _ LocalizationOverrideRule = (*LocalizationOverrideAllowedAisleRule)(nil)

func (l *LocalizationOverrideAllowedAisleRule) Check(item *LocalizationOverride) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Aisle)) {
		return []string{fmt.Sprintf("aisle %v is expired", item.Aisle)}
	}
	return []string{}
}

type LocalizationOverrideCodeLengthRule struct {
	MaxLength int
}

var _ LocalizationOverrideRule = (*LocalizationOverrideCodeLengthRule)(nil)

func (l *LocalizationOverrideCodeLengthRule) Check(item *LocalizationOverride) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationOverrideMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ LocalizationOverrideRule = (*LocalizationOverrideMaximumRangeRule)(nil)

func (l *LocalizationOverrideMaximumRangeRule) Check(item *LocalizationOverride) []string {
	value := item.Maximum
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LocalizationOverrideContactEmailLengthRule struct {
	MaxLength int
}

var _ LocalizationOverrideRule = (*LocalizationOverrideContactEmailLengthRule)(nil)

func (l *LocalizationOverrideContactEmailLengthRule) Check(item *LocalizationOverride) []string {
	size := len(item.ContactEmail)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LocalizationOverrideValidator runs every rule of a localization override.
type LocalizationOverrideValidator struct {
	Rules []LocalizationOverrideRule
}

func (l *LocalizationOverrideValidator) Validate(item *LocalizationOverride) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LocalizationOverrideValidator) RequireValid(item *LocalizationOverride) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationOverrideValidator) ValidateAll(items []*LocalizationOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationOverrideValidator() *LocalizationOverrideValidator {
	return &LocalizationOverrideValidator{
		Rules: []LocalizationOverrideRule{
			&LocalizationOverrideTitleLengthRule{MaxLength: 80},
			&LocalizationOverrideAllowedAisleRule{Allowed: []string{}},
			&LocalizationOverrideCodeLengthRule{MaxLength: 86400},
			&LocalizationOverrideMaximumRangeRule{Min: 0.8, Max: 553.4},
			&LocalizationOverrideContactEmailLengthRule{MaxLength: 16},
		},
	}
}

// LocalizationOverrideStore keeps localization overrides by code.
type LocalizationOverrideStore interface {
	Find(code string) (*LocalizationOverride, bool)
	Save(item *LocalizationOverride)
	Remove(code string) bool
	List() []*LocalizationOverride
}

// MemoryLocalizationOverrideStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationOverrideStore struct {
	Items map[string]*LocalizationOverride
	Order []string
}

var _ LocalizationOverrideStore = (*MemoryLocalizationOverrideStore)(nil)

func (m *MemoryLocalizationOverrideStore) Find(code string) (*LocalizationOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationOverrideStore) Save(item *LocalizationOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationOverrideStore) Remove(code string) bool {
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

func (m *MemoryLocalizationOverrideStore) List() []*LocalizationOverride {
	out := []*LocalizationOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationOverrideStore() LocalizationOverrideStore {
	return &MemoryLocalizationOverrideStore{Items: map[string]*LocalizationOverride{}, Order: []string{}}
}

// CachedLocalizationOverrideStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationOverrideStore struct {
	Inner  LocalizationOverrideStore
	Cache  *cache.TTLCache[*LocalizationOverride]
	Hits   int
	Misses int
}

var _ LocalizationOverrideStore = (*CachedLocalizationOverrideStore)(nil)

func (c *CachedLocalizationOverrideStore) Find(code string) (*LocalizationOverride, bool) {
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

func (c *CachedLocalizationOverrideStore) Save(item *LocalizationOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationOverrideStore) List() []*LocalizationOverride {
	return c.Inner.List()
}

func NewCachedLocalizationOverrideStore(inner LocalizationOverrideStore, ttl int, clockValue clock.Clock) LocalizationOverrideStore {
	return &CachedLocalizationOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationOverride](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationOverrideQuery selects localization overrides. Empty fields match all.
type LocalizationOverrideQuery struct {
	Title        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (l *LocalizationOverrideQuery) Matches(item *LocalizationOverride) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.UpdatedAt < l.MinUpdatedAt {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationOverrideQuery) Apply(items []*LocalizationOverride) []*LocalizationOverride {
	matched := collections.Filter(items, func(candidate *LocalizationOverride) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationOverrides(store LocalizationOverrideStore, query *LocalizationOverrideQuery) []*LocalizationOverride {
	return query.Apply(store.List())
}

// LocalizationOverrideAdjuster is one step of the localization override calculation.
type LocalizationOverrideAdjuster interface {
	Describe() string
	Adjust(item *LocalizationOverride, value float64) float64
}

type MinimumLocalizationOverrideAdjuster struct {
	Minimum float64
}

var _ LocalizationOverrideAdjuster = (*MinimumLocalizationOverrideAdjuster)(nil)

func (m *MinimumLocalizationOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLocalizationOverrideAdjuster) Adjust(item *LocalizationOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredLocalizationOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LocalizationOverrideAdjuster = (*TieredLocalizationOverrideAdjuster)(nil)

func (tloa *TieredLocalizationOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tloa.Bounds))
}

func (tloa *TieredLocalizationOverrideAdjuster) Adjust(item *LocalizationOverride, value float64) float64 {
	for index := range len(tloa.Bounds) {
		if value <= tloa.Bounds[index] && index < len(tloa.Rates) {
			return value * tloa.Rates[index]
		}
	}
	return value
}

type CapLocalizationOverrideAdjuster struct {
	Cap float64
}

var _ LocalizationOverrideAdjuster = (*CapLocalizationOverrideAdjuster)(nil)

func (c *CapLocalizationOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLocalizationOverrideAdjuster) Adjust(item *LocalizationOverride, value float64) float64 {
	return min(value, c.Cap)
}

type PercentLocalizationOverrideAdjuster struct {
	Percent float64
}

var _ LocalizationOverrideAdjuster = (*PercentLocalizationOverrideAdjuster)(nil)

func (p *PercentLocalizationOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLocalizationOverrideAdjuster) Adjust(item *LocalizationOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedLocalizationOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LocalizationOverrideAdjuster = (*FlaggedLocalizationOverrideAdjuster)(nil)

func (f *FlaggedLocalizationOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLocalizationOverrideAdjuster) Adjust(item *LocalizationOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// LocalizationOverrideEngine runs the localization override steps in order and keeps a trace of each.
type LocalizationOverrideEngine struct {
	Steps   []LocalizationOverrideAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LocalizationOverrideEngine) Run(item *LocalizationOverride) float64 {
	current := item.EffectiveValue()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LocalizationOverrideEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LocalizationOverrideEngine) EvaluateAll(items []*LocalizationOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLocalizationOverrideEngine(flagsValue *flags.Registry) *LocalizationOverrideEngine {
	return &LocalizationOverrideEngine{
		Steps: []LocalizationOverrideAdjuster{
			&MinimumLocalizationOverrideAdjuster{Minimum: 24.0},
			&TieredLocalizationOverrideAdjuster{
				Bounds: []float64{2824.0, 3571.0, 4562.0, 5981.0},
				Rates:  []float64{0.99, 1.16, 0.91, 1.08},
			},
			&CapLocalizationOverrideAdjuster{Cap: 47960.0},
			&PercentLocalizationOverrideAdjuster{Percent: 15.7},
			&FlaggedLocalizationOverrideAdjuster{
				Flags:   flagsValue,
				Flag:    "localization-override-fallback",
				Percent: -9.2,
			},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 59439.6,
	}
}

// LocalizationOverrideReport totals of localization overrides by title.
type LocalizationOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LocalizationOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LocalizationOverrideReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"title", "count", "total", "share"})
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

func BuildLocalizationOverrideReport(title string, items []*LocalizationOverride, clockValue clock.Clock) *LocalizationOverrideReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &LocalizationOverrideReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LocalizationOverrideService moves localization overrides through their life cycle and keeps a journal of
// what it did.
type LocalizationOverrideService struct {
	Store     LocalizationOverrideStore
	Validator *LocalizationOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LocalizationOverrideEngine
}

func (l *LocalizationOverrideService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LocalizationOverrideService) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization override %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LocalizationOverrideStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (l *LocalizationOverrideService) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization override %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LocalizationOverrideStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (l *LocalizationOverrideService) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("localization override %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LocalizationOverrideService) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLocalizationOverrideService(store LocalizationOverrideStore, clockValue clock.Clock, flagsValue *flags.Registry) *LocalizationOverrideService {
	return &LocalizationOverrideService{
		Store:     store,
		Validator: DefaultLocalizationOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLocalizationOverrideEngine(flagsValue),
	}
}

func MergeLocalizationOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyLocalizationOverride names the band a localization override score falls in.
func ClassifyLocalizationOverride(score float64) string {
	if score < 14.4 {
		return "ok"
	}
	if score < 60.6 {
		return "low"
	}
	if score < 82.5 {
		return "minimal"
	}
	return "elevated"
}

func LocalizationOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.48
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
