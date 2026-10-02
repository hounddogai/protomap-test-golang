package schedule

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveListingSnapshotStatus where a adaptive listing snapshot is in its life cycle.
type AdaptiveListingSnapshotStatus string

const (
	AdaptiveListingSnapshotStatusNew     AdaptiveListingSnapshotStatus = "new"
	AdaptiveListingSnapshotStatusQueued  AdaptiveListingSnapshotStatus = "queued"
	AdaptiveListingSnapshotStatusRunning AdaptiveListingSnapshotStatus = "running"
	AdaptiveListingSnapshotStatusDone    AdaptiveListingSnapshotStatus = "done"
	AdaptiveListingSnapshotStatusFailed  AdaptiveListingSnapshotStatus = "failed"
)

// AdaptiveListingSnapshot is one adaptive listing snapshot, with what the planners need to act on it.
type AdaptiveListingSnapshot struct {
	Code     string
	Label    string
	Approved bool
	Quantity int
	Category string
	Status   AdaptiveListingSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveListingSnapshot) IsTerminal() bool {
	switch a.Status {
	case AdaptiveListingSnapshotStatusFailed:
		return true
	}
	return false
}

func (a *AdaptiveListingSnapshot) CanMoveTo(next AdaptiveListingSnapshotStatus) bool {
	switch a.Status {
	case AdaptiveListingSnapshotStatusNew:
		switch next {
		case AdaptiveListingSnapshotStatusRunning:
			return true
		}
		return false
	case AdaptiveListingSnapshotStatusQueued:
		switch next {
		case AdaptiveListingSnapshotStatusRunning, AdaptiveListingSnapshotStatusDone:
			return true
		}
		return false
	case AdaptiveListingSnapshotStatusRunning:
		switch next {
		case AdaptiveListingSnapshotStatusFailed:
			return true
		}
		return false
	case AdaptiveListingSnapshotStatusDone:
		return next == AdaptiveListingSnapshotStatusFailed
	}
	return false
}

func (a *AdaptiveListingSnapshot) MoveTo(next AdaptiveListingSnapshotStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive listing snapshot %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveListingSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Label)
}

func (a *AdaptiveListingSnapshot) MeasuredValue() float64 {
	return float64(a.Quantity)
}

func (a *AdaptiveListingSnapshot) Copy() *AdaptiveListingSnapshot {
	return &AdaptiveListingSnapshot{
		Code:     a.Code,
		Label:    a.Label,
		Approved: a.Approved,
		Quantity: a.Quantity,
		Category: a.Category,
		Status:   a.Status,
	}
}

func (a *AdaptiveListingSnapshot) GroupKey() string {
	return text.Normalize(a.Category)
}

// NewAdaptiveListingSnapshot starts a adaptive listing snapshot in status new.
func NewAdaptiveListingSnapshot(code string, label string) *AdaptiveListingSnapshot {
	return &AdaptiveListingSnapshot{
		Code:     code,
		Label:    label,
		Approved: false,
		Quantity: 0,
		Category: "",
		Status:   AdaptiveListingSnapshotStatusNew,
	}
}

// AdaptiveListingSnapshotRule is a rule a adaptive listing snapshot must pass. Check returns its problems, or
// none.
type AdaptiveListingSnapshotRule interface {
	Check(item *AdaptiveListingSnapshot) []string
}

type AdaptiveListingSnapshotCodeLengthRule struct {
	MaxLength int
}

var _ AdaptiveListingSnapshotRule = (*AdaptiveListingSnapshotCodeLengthRule)(nil)

func (a *AdaptiveListingSnapshotCodeLengthRule) Check(item *AdaptiveListingSnapshot) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveListingSnapshotRequiredCategoryRule struct {
	Message string
}

var _ AdaptiveListingSnapshotRule = (*AdaptiveListingSnapshotRequiredCategoryRule)(nil)

func (a *AdaptiveListingSnapshotRequiredCategoryRule) Check(item *AdaptiveListingSnapshot) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveListingSnapshotRequiredLabelRule struct {
	Message string
}

var _ AdaptiveListingSnapshotRule = (*AdaptiveListingSnapshotRequiredLabelRule)(nil)

func (a *AdaptiveListingSnapshotRequiredLabelRule) Check(item *AdaptiveListingSnapshot) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AdaptiveListingSnapshotValidator runs every rule of a adaptive listing snapshot.
type AdaptiveListingSnapshotValidator struct {
	Rules []AdaptiveListingSnapshotRule
}

func (a *AdaptiveListingSnapshotValidator) Validate(item *AdaptiveListingSnapshot) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveListingSnapshotValidator) RequireValid(item *AdaptiveListingSnapshot) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveListingSnapshotValidator) ValidateAll(items []*AdaptiveListingSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveListingSnapshotValidator() *AdaptiveListingSnapshotValidator {
	return &AdaptiveListingSnapshotValidator{
		Rules: []AdaptiveListingSnapshotRule{
			&AdaptiveListingSnapshotCodeLengthRule{MaxLength: 120},
			&AdaptiveListingSnapshotRequiredCategoryRule{Message: "adaptive listing snapshot needs this field"},
			&AdaptiveListingSnapshotRequiredLabelRule{Message: "adaptive listing snapshot needs an entry"},
		},
	}
}

// AdaptiveListingSnapshotStore keeps adaptive listing snapshots by code.
type AdaptiveListingSnapshotStore interface {
	Find(code string) (*AdaptiveListingSnapshot, bool)
	Save(item *AdaptiveListingSnapshot)
	Remove(code string) bool
	List() []*AdaptiveListingSnapshot
}

// MemoryAdaptiveListingSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveListingSnapshotStore struct {
	Items map[string]*AdaptiveListingSnapshot
	Order []string
}

var _ AdaptiveListingSnapshotStore = (*MemoryAdaptiveListingSnapshotStore)(nil)

func (m *MemoryAdaptiveListingSnapshotStore) Find(code string) (*AdaptiveListingSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveListingSnapshotStore) Save(item *AdaptiveListingSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveListingSnapshotStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveListingSnapshotStore) List() []*AdaptiveListingSnapshot {
	out := []*AdaptiveListingSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveListingSnapshotStore() AdaptiveListingSnapshotStore {
	return &MemoryAdaptiveListingSnapshotStore{Items: map[string]*AdaptiveListingSnapshot{}, Order: []string{}}
}

// CachedAdaptiveListingSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveListingSnapshotStore struct {
	Inner  AdaptiveListingSnapshotStore
	Cache  *cache.TTLCache[*AdaptiveListingSnapshot]
	Hits   int
	Misses int
}

var _ AdaptiveListingSnapshotStore = (*CachedAdaptiveListingSnapshotStore)(nil)

func (c *CachedAdaptiveListingSnapshotStore) Find(code string) (*AdaptiveListingSnapshot, bool) {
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

func (c *CachedAdaptiveListingSnapshotStore) Save(item *AdaptiveListingSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveListingSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveListingSnapshotStore) List() []*AdaptiveListingSnapshot {
	return c.Inner.List()
}

func NewCachedAdaptiveListingSnapshotStore(inner AdaptiveListingSnapshotStore, ttl int, clockValue clock.Clock) AdaptiveListingSnapshotStore {
	return &CachedAdaptiveListingSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveListingSnapshot](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveListingSnapshotQuery selects adaptive listing snapshots. Empty fields match all.
type AdaptiveListingSnapshotQuery struct {
	Category    string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (a *AdaptiveListingSnapshotQuery) Matches(item *AdaptiveListingSnapshot) bool {
	if a.Category != "" && text.Normalize(item.Category) != text.Normalize(a.Category) {
		return false
	}
	if item.Quantity < a.MinQuantity {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveListingSnapshotQuery) Apply(items []*AdaptiveListingSnapshot) []*AdaptiveListingSnapshot {
	matched := collections.Filter(items, func(candidate *AdaptiveListingSnapshot) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveListingSnapshots(store AdaptiveListingSnapshotStore, query *AdaptiveListingSnapshotQuery) []*AdaptiveListingSnapshot {
	return query.Apply(store.List())
}

// AdaptiveListingSnapshotModifier is one step of the adaptive listing snapshot calculation.
type AdaptiveListingSnapshotModifier interface {
	Describe() string
	Adjust(item *AdaptiveListingSnapshot, value float64) float64
}

type CapAdaptiveListingSnapshotAdjuster struct {
	Cap float64
}

var _ AdaptiveListingSnapshotModifier = (*CapAdaptiveListingSnapshotAdjuster)(nil)

func (c *CapAdaptiveListingSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAdaptiveListingSnapshotAdjuster) Adjust(item *AdaptiveListingSnapshot, value float64) float64 {
	return min(value, c.Cap)
}

type TieredAdaptiveListingSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AdaptiveListingSnapshotModifier = (*TieredAdaptiveListingSnapshotAdjuster)(nil)

func (talsa *TieredAdaptiveListingSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(talsa.Bounds))
}

func (talsa *TieredAdaptiveListingSnapshotAdjuster) Adjust(item *AdaptiveListingSnapshot, value float64) float64 {
	for index := range len(talsa.Bounds) {
		if value <= talsa.Bounds[index] && index < len(talsa.Rates) {
			return value * talsa.Rates[index]
		}
	}
	return value
}

type PercentAdaptiveListingSnapshotAdjuster struct {
	Percent float64
}

var _ AdaptiveListingSnapshotModifier = (*PercentAdaptiveListingSnapshotAdjuster)(nil)

func (p *PercentAdaptiveListingSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAdaptiveListingSnapshotAdjuster) Adjust(item *AdaptiveListingSnapshot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CategoryAdaptiveListingSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ AdaptiveListingSnapshotModifier = (*CategoryAdaptiveListingSnapshotAdjuster)(nil)

func (c *CategoryAdaptiveListingSnapshotAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryAdaptiveListingSnapshotAdjuster) Adjust(item *AdaptiveListingSnapshot, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AdaptiveListingSnapshotEngine runs the adaptive listing snapshot steps in order and keeps a trace of each.
type AdaptiveListingSnapshotEngine struct {
	Steps   []AdaptiveListingSnapshotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveListingSnapshotEngine) Run(item *AdaptiveListingSnapshot) float64 {
	current := item.MeasuredValue()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AdaptiveListingSnapshotEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveListingSnapshotEngine) EvaluateAll(items []*AdaptiveListingSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAdaptiveListingSnapshotEngine() *AdaptiveListingSnapshotEngine {
	return &AdaptiveListingSnapshotEngine{
		Steps: []AdaptiveListingSnapshotModifier{
			&CapAdaptiveListingSnapshotAdjuster{Cap: 25462.0},
			&TieredAdaptiveListingSnapshotAdjuster{
				Bounds: []float64{3177.0, 5507.0},
				Rates:  []float64{0.89, 1.05},
			},
			&PercentAdaptiveListingSnapshotAdjuster{Percent: 23.9},
			&CategoryAdaptiveListingSnapshotAdjuster{
				Factors: map[string]float64{"retail": 1.22, "online": 1.17},
			},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 85905.6,
	}
}

func AdaptiveListingSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func MergeAdaptiveListingSnapshotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AdaptiveListingSnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeAdaptiveListingSnapshotCode puts a adaptive listing snapshot code in its canonical ALS- form.
func NormalizeAdaptiveListingSnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ALS-") {
		return clean
	}
	return fmt.Sprintf("ALS-%v", strings.ReplaceAll(clean, " ", "-"))
}
