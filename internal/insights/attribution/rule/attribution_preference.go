package rule

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionPreferenceStatus where a attribution preference is in its life cycle.
type AttributionPreferenceStatus string

const (
	AttributionPreferenceStatusNew     AttributionPreferenceStatus = "new"
	AttributionPreferenceStatusQueued  AttributionPreferenceStatus = "queued"
	AttributionPreferenceStatusRunning AttributionPreferenceStatus = "running"
	AttributionPreferenceStatusDone    AttributionPreferenceStatus = "done"
	AttributionPreferenceStatusFailed  AttributionPreferenceStatus = "failed"
)

// AttributionPreference is one attribution preference, with what the planners need to act on it.
type AttributionPreference struct {
	Code        string
	Name        string
	Description string
	TaxCode     string
	OwnerID     string
	Priority    int
	Status      AttributionPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionPreference) IsTerminal() bool {
	switch a.Status {
	case AttributionPreferenceStatusFailed:
		return true
	}
	return false
}

func (a *AttributionPreference) CanMoveTo(next AttributionPreferenceStatus) bool {
	switch a.Status {
	case AttributionPreferenceStatusNew:
		switch next {
		case AttributionPreferenceStatusQueued, AttributionPreferenceStatusRunning:
			return true
		}
		return false
	case AttributionPreferenceStatusQueued:
		switch next {
		case AttributionPreferenceStatusRunning, AttributionPreferenceStatusDone:
			return true
		}
		return false
	case AttributionPreferenceStatusRunning:
		switch next {
		case AttributionPreferenceStatusDone, AttributionPreferenceStatusFailed:
			return true
		}
		return false
	case AttributionPreferenceStatusDone:
		return next == AttributionPreferenceStatusFailed
	}
	return false
}

func (a *AttributionPreference) MoveTo(next AttributionPreferenceStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution preference %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionPreference) Label() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Name)
}

func (a *AttributionPreference) MeasuredValue() float64 {
	return float64(a.Priority)
}

func (a *AttributionPreference) Copy() *AttributionPreference {
	return &AttributionPreference{
		Code:        a.Code,
		Name:        a.Name,
		Description: a.Description,
		TaxCode:     a.TaxCode,
		OwnerID:     a.OwnerID,
		Priority:    a.Priority,
		Status:      a.Status,
	}
}

func (a *AttributionPreference) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAttributionPreference starts a attribution preference in status new.
func NewAttributionPreference(code string, name string) *AttributionPreference {
	return &AttributionPreference{
		Code:        code,
		Name:        name,
		Description: "",
		TaxCode:     "",
		OwnerID:     "",
		Priority:    0,
		Status:      AttributionPreferenceStatusNew,
	}
}

// AttributionPreferenceStore keeps attribution preferences by code.
type AttributionPreferenceStore interface {
	Find(code string) (*AttributionPreference, bool)
	Save(item *AttributionPreference)
	Remove(code string) bool
	List() []*AttributionPreference
}

// MemoryAttributionPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryAttributionPreferenceStore struct {
	Items map[string]*AttributionPreference
	Order []string
}

var _ AttributionPreferenceStore = (*MemoryAttributionPreferenceStore)(nil)

func (m *MemoryAttributionPreferenceStore) Find(code string) (*AttributionPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionPreferenceStore) Save(item *AttributionPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionPreferenceStore) Remove(code string) bool {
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

func (m *MemoryAttributionPreferenceStore) List() []*AttributionPreference {
	out := []*AttributionPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionPreferenceStore() AttributionPreferenceStore {
	return &MemoryAttributionPreferenceStore{Items: map[string]*AttributionPreference{}, Order: []string{}}
}

// CachedAttributionPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedAttributionPreferenceStore struct {
	Inner  AttributionPreferenceStore
	Cache  *cache.TTLCache[*AttributionPreference]
	Hits   int
	Misses int
}

var _ AttributionPreferenceStore = (*CachedAttributionPreferenceStore)(nil)

func (c *CachedAttributionPreferenceStore) Find(code string) (*AttributionPreference, bool) {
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

func (c *CachedAttributionPreferenceStore) Save(item *AttributionPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionPreferenceStore) List() []*AttributionPreference {
	return c.Inner.List()
}

func NewCachedAttributionPreferenceStore(inner AttributionPreferenceStore, ttl int, clockValue clock.Clock) AttributionPreferenceStore {
	return &CachedAttributionPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionPreference](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionPreferenceQuery selects attribution preferences. Empty fields match all.
type AttributionPreferenceQuery struct {
	Name        string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (a *AttributionPreferenceQuery) Matches(item *AttributionPreference) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
		return false
	}
	if item.Priority < a.MinPriority {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionPreferenceQuery) Apply(items []*AttributionPreference) []*AttributionPreference {
	matched := collections.Filter(items, func(candidate *AttributionPreference) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionPreferences(store AttributionPreferenceStore, query *AttributionPreferenceQuery) []*AttributionPreference {
	return query.Apply(store.List())
}

// AttributionPreferenceAdjuster is one step of the attribution preference calculation.
type AttributionPreferenceAdjuster interface {
	Describe() string
	Adjust(item *AttributionPreference, value float64) float64
}

type PercentAttributionPreferenceAdjuster struct {
	Percent float64
}

var _ AttributionPreferenceAdjuster = (*PercentAttributionPreferenceAdjuster)(nil)

func (p *PercentAttributionPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAttributionPreferenceAdjuster) Adjust(item *AttributionPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapAttributionPreferenceAdjuster struct {
	Cap float64
}

var _ AttributionPreferenceAdjuster = (*CapAttributionPreferenceAdjuster)(nil)

func (c *CapAttributionPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAttributionPreferenceAdjuster) Adjust(item *AttributionPreference, value float64) float64 {
	return min(value, c.Cap)
}

type AttributionPreferencePriorityOffsetAdjuster struct {
	Weight float64
}

var _ AttributionPreferenceAdjuster = (*AttributionPreferencePriorityOffsetAdjuster)(nil)

func (a *AttributionPreferencePriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", a.Weight)
}

func (a *AttributionPreferencePriorityOffsetAdjuster) Adjust(item *AttributionPreference, value float64) float64 {
	return value + float64(item.Priority)*a.Weight
}

type RoundingAttributionPreferenceAdjuster struct {
	Step float64
}

var _ AttributionPreferenceAdjuster = (*RoundingAttributionPreferenceAdjuster)(nil)

func (r *RoundingAttributionPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAttributionPreferenceAdjuster) Adjust(item *AttributionPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedAttributionPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AttributionPreferenceAdjuster = (*FlaggedAttributionPreferenceAdjuster)(nil)

func (f *FlaggedAttributionPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAttributionPreferenceAdjuster) Adjust(item *AttributionPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AttributionPreferenceEngine runs the attribution preference steps in order and keeps a trace of each.
type AttributionPreferenceEngine struct {
	Steps   []AttributionPreferenceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionPreferenceEngine) Compute(item *AttributionPreference) float64 {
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

func (a *AttributionPreferenceEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionPreferenceEngine) EvaluateAll(items []*AttributionPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAttributionPreferenceEngine(flagsValue *flags.Registry) *AttributionPreferenceEngine {
	return &AttributionPreferenceEngine{
		Steps: []AttributionPreferenceAdjuster{
			&PercentAttributionPreferenceAdjuster{Percent: -24.4},
			&CapAttributionPreferenceAdjuster{Cap: 41484.0},
			&AttributionPreferencePriorityOffsetAdjuster{Weight: 0.68},
			&RoundingAttributionPreferenceAdjuster{Step: 0.1},
			&FlaggedAttributionPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "attribution-preference-capped",
				Percent: -9.1,
			},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 74987.6,
	}
}

// AttributionPreferenceBudgetFit counts how many amounts fit in a budget of 59036.0, in order.
func AttributionPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 59036.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeAttributionPreferenceCode puts a attribution preference code in its canonical AP- form.
func NormalizeAttributionPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AP-") {
		return clean
	}
	return fmt.Sprintf("AP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeAttributionPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AttributionPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
