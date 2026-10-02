package profile

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookSnapshotStatus where a lookbook snapshot is in its life cycle.
type LookbookSnapshotStatus string

const (
	LookbookSnapshotStatusIdle     LookbookSnapshotStatus = "idle"
	LookbookSnapshotStatusWarming  LookbookSnapshotStatus = "warming"
	LookbookSnapshotStatusReady    LookbookSnapshotStatus = "ready"
	LookbookSnapshotStatusDraining LookbookSnapshotStatus = "draining"
	LookbookSnapshotStatusStopped  LookbookSnapshotStatus = "stopped"
)

// LookbookSnapshot is a lookbook snapshot as the lookbook team keeps it.
type LookbookSnapshot struct {
	Code         string
	Name         string
	Timezone     string
	ContactEmail string
	Revision     int
	Category     string
	Summary      string
	Status       LookbookSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookSnapshot) IsTerminal() bool {
	switch l.Status {
	case LookbookSnapshotStatusStopped:
		return true
	}
	return false
}

func (l *LookbookSnapshot) CanMoveTo(next LookbookSnapshotStatus) bool {
	switch l.Status {
	case LookbookSnapshotStatusIdle:
		switch next {
		case LookbookSnapshotStatusReady, LookbookSnapshotStatusDraining:
			return true
		}
		return false
	case LookbookSnapshotStatusWarming:
		switch next {
		case LookbookSnapshotStatusStopped:
			return true
		}
		return false
	case LookbookSnapshotStatusReady:
		switch next {
		case LookbookSnapshotStatusStopped:
			return true
		}
		return false
	case LookbookSnapshotStatusDraining:
		return next == LookbookSnapshotStatusStopped
	}
	return false
}

func (l *LookbookSnapshot) MoveTo(next LookbookSnapshotStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook snapshot %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Revision += 1
	return nil
}

func (l *LookbookSnapshot) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *LookbookSnapshot) MeasuredValue() float64 {
	return float64(l.Revision)
}

func (l *LookbookSnapshot) Copy() *LookbookSnapshot {
	return &LookbookSnapshot{
		Code:         l.Code,
		Name:         l.Name,
		Timezone:     l.Timezone,
		ContactEmail: l.ContactEmail,
		Revision:     l.Revision,
		Category:     l.Category,
		Summary:      l.Summary,
		Status:       l.Status,
	}
}

func (l *LookbookSnapshot) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewLookbookSnapshot starts a lookbook snapshot in status idle.
func NewLookbookSnapshot(code string, name string) *LookbookSnapshot {
	return &LookbookSnapshot{
		Code:         code,
		Name:         name,
		Timezone:     "",
		ContactEmail: "",
		Revision:     0,
		Category:     "",
		Summary:      "",
		Status:       LookbookSnapshotStatusIdle,
	}
}

// LookbookSnapshotRule is a rule a lookbook snapshot must pass. Check returns its problems, or none.
type LookbookSnapshotRule interface {
	Check(item *LookbookSnapshot) []string
}

type LookbookSnapshotTimezoneLengthRule struct {
	MaxLength int
}

var _ LookbookSnapshotRule = (*LookbookSnapshotTimezoneLengthRule)(nil)

func (l *LookbookSnapshotTimezoneLengthRule) Check(item *LookbookSnapshot) []string {
	size := len(item.Timezone)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookSnapshotRevisionRangeRule struct {
	Min int
	Max int
}

var _ LookbookSnapshotRule = (*LookbookSnapshotRevisionRangeRule)(nil)

func (l *LookbookSnapshotRevisionRangeRule) Check(item *LookbookSnapshot) []string {
	value := item.Revision
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, l.Max))
	}
	return problems
}

type LookbookSnapshotCodePrefixRule struct {
	Prefix string
}

var _ LookbookSnapshotRule = (*LookbookSnapshotCodePrefixRule)(nil)

func (l *LookbookSnapshotCodePrefixRule) Check(item *LookbookSnapshot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LookbookSnapshotAllowedContactEmailRule struct {
	Allowed []string
}

var _ LookbookSnapshotRule = (*LookbookSnapshotAllowedContactEmailRule)(nil)

func (l *LookbookSnapshotAllowedContactEmailRule) Check(item *LookbookSnapshot) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.ContactEmail)) {
		return []string{fmt.Sprintf("contact email %v is expired", item.ContactEmail)}
	}
	return []string{}
}

type LookbookSnapshotCodeLengthRule struct {
	MaxLength int
}

var _ LookbookSnapshotRule = (*LookbookSnapshotCodeLengthRule)(nil)

func (l *LookbookSnapshotCodeLengthRule) Check(item *LookbookSnapshot) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookSnapshotRequiredNameRule struct {
	Message string
}

var _ LookbookSnapshotRule = (*LookbookSnapshotRequiredNameRule)(nil)

func (l *LookbookSnapshotRequiredNameRule) Check(item *LookbookSnapshot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LookbookSnapshotValidator runs every rule of a lookbook snapshot.
type LookbookSnapshotValidator struct {
	Rules []LookbookSnapshotRule
}

func (l *LookbookSnapshotValidator) Validate(item *LookbookSnapshot) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LookbookSnapshotValidator) RequireValid(item *LookbookSnapshot) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookSnapshotValidator) ValidateAll(items []*LookbookSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookSnapshotValidator() *LookbookSnapshotValidator {
	return &LookbookSnapshotValidator{
		Rules: []LookbookSnapshotRule{
			&LookbookSnapshotTimezoneLengthRule{MaxLength: 255},
			&LookbookSnapshotRevisionRangeRule{Min: 255, Max: 3600},
			&LookbookSnapshotCodePrefixRule{Prefix: "Q"},
			&LookbookSnapshotAllowedContactEmailRule{Allowed: []string{"pending", "capped", "legacy"}},
			&LookbookSnapshotCodeLengthRule{MaxLength: 3600},
			&LookbookSnapshotRequiredNameRule{Message: "lookbook snapshot needs this field"},
		},
	}
}

// LookbookSnapshotStore keeps lookbook snapshots by code.
type LookbookSnapshotStore interface {
	Find(code string) (*LookbookSnapshot, bool)
	Save(item *LookbookSnapshot)
	Remove(code string) bool
	List() []*LookbookSnapshot
}

// MemoryLookbookSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryLookbookSnapshotStore struct {
	Items map[string]*LookbookSnapshot
	Order []string
}

var _ LookbookSnapshotStore = (*MemoryLookbookSnapshotStore)(nil)

func (m *MemoryLookbookSnapshotStore) Find(code string) (*LookbookSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookSnapshotStore) Save(item *LookbookSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookSnapshotStore) Remove(code string) bool {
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

func (m *MemoryLookbookSnapshotStore) List() []*LookbookSnapshot {
	out := []*LookbookSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookSnapshotStore() LookbookSnapshotStore {
	return &MemoryLookbookSnapshotStore{Items: map[string]*LookbookSnapshot{}, Order: []string{}}
}

// CachedLookbookSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedLookbookSnapshotStore struct {
	Inner  LookbookSnapshotStore
	Cache  *cache.TTLCache[*LookbookSnapshot]
	Hits   int
	Misses int
}

var _ LookbookSnapshotStore = (*CachedLookbookSnapshotStore)(nil)

func (c *CachedLookbookSnapshotStore) Find(code string) (*LookbookSnapshot, bool) {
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

func (c *CachedLookbookSnapshotStore) Save(item *LookbookSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookSnapshotStore) List() []*LookbookSnapshot {
	return c.Inner.List()
}

func NewCachedLookbookSnapshotStore(inner LookbookSnapshotStore, ttl int, clockValue clock.Clock) LookbookSnapshotStore {
	return &CachedLookbookSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookSnapshot](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookSnapshotQuery selects lookbook snapshots. Empty fields match all.
type LookbookSnapshotQuery struct {
	Category    string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (l *LookbookSnapshotQuery) Matches(item *LookbookSnapshot) bool {
	if l.Category != "" && text.Normalize(item.Category) != text.Normalize(l.Category) {
		return false
	}
	if item.Revision < l.MinRevision {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookSnapshotQuery) Apply(items []*LookbookSnapshot) []*LookbookSnapshot {
	matched := collections.Filter(items, func(candidate *LookbookSnapshot) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookSnapshots(store LookbookSnapshotStore, query *LookbookSnapshotQuery) []*LookbookSnapshot {
	return query.Apply(store.List())
}

// LookbookSnapshotAdjuster is one step of the lookbook snapshot calculation.
type LookbookSnapshotAdjuster interface {
	Describe() string
	Adjust(item *LookbookSnapshot, value float64) float64
}

type TieredLookbookSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LookbookSnapshotAdjuster = (*TieredLookbookSnapshotAdjuster)(nil)

func (tlsa *TieredLookbookSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlsa.Bounds))
}

func (tlsa *TieredLookbookSnapshotAdjuster) Adjust(item *LookbookSnapshot, value float64) float64 {
	for index := range len(tlsa.Bounds) {
		if value <= tlsa.Bounds[index] && index < len(tlsa.Rates) {
			return value * tlsa.Rates[index]
		}
	}
	return value
}

type PercentLookbookSnapshotAdjuster struct {
	Percent float64
}

var _ LookbookSnapshotAdjuster = (*PercentLookbookSnapshotAdjuster)(nil)

func (p *PercentLookbookSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLookbookSnapshotAdjuster) Adjust(item *LookbookSnapshot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingLookbookSnapshotAdjuster struct {
	Step float64
}

var _ LookbookSnapshotAdjuster = (*RoundingLookbookSnapshotAdjuster)(nil)

func (r *RoundingLookbookSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLookbookSnapshotAdjuster) Adjust(item *LookbookSnapshot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumLookbookSnapshotAdjuster struct {
	Minimum float64
}

var _ LookbookSnapshotAdjuster = (*MinimumLookbookSnapshotAdjuster)(nil)

func (m *MinimumLookbookSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLookbookSnapshotAdjuster) Adjust(item *LookbookSnapshot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CategoryLookbookSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ LookbookSnapshotAdjuster = (*CategoryLookbookSnapshotAdjuster)(nil)

func (c *CategoryLookbookSnapshotAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryLookbookSnapshotAdjuster) Adjust(item *LookbookSnapshot, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// LookbookSnapshotEngine runs the lookbook snapshot steps in order and keeps a trace of each.
type LookbookSnapshotEngine struct {
	Steps   []LookbookSnapshotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookSnapshotEngine) Evaluate(item *LookbookSnapshot) float64 {
	current := item.MeasuredValue()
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

func (l *LookbookSnapshotEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookSnapshotEngine) EvaluateAll(items []*LookbookSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLookbookSnapshotEngine() *LookbookSnapshotEngine {
	return &LookbookSnapshotEngine{
		Steps: []LookbookSnapshotAdjuster{
			&TieredLookbookSnapshotAdjuster{
				Bounds: []float64{1489.0, 1963.0, 6008.0, 6310.0},
				Rates:  []float64{0.94, 1.11, 1.08, 1.16},
			},
			&PercentLookbookSnapshotAdjuster{Percent: -8.1},
			&RoundingLookbookSnapshotAdjuster{Step: 1.0},
			&MinimumLookbookSnapshotAdjuster{Minimum: 29.5},
			&CategoryLookbookSnapshotAdjuster{Factors: map[string]float64{"retail": 1.28}},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 10978.5,
	}
}

func LookbookSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func LookbookSnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func LookbookSnapshotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.48
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyLookbookSnapshot names the band a lookbook snapshot score falls in.
func ClassifyLookbookSnapshot(score float64) string {
	if score < 6.4 {
		return "minimal"
	}
	if score < 40.9 {
		return "low"
	}
	if score < 61.6 {
		return "medium"
	}
	if score < 85.8 {
		return "elevated"
	}
	return "watch"
}
