// Package variance holds the markdown variance records of storeops's markdown work, and the rules, stores,
// and calculations around them.
package variance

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

// MarkdownVarianceStatus where a markdown variance is in its life cycle.
type MarkdownVarianceStatus string

const (
	MarkdownVarianceStatusNew     MarkdownVarianceStatus = "new"
	MarkdownVarianceStatusQueued  MarkdownVarianceStatus = "queued"
	MarkdownVarianceStatusRunning MarkdownVarianceStatus = "running"
	MarkdownVarianceStatusDone    MarkdownVarianceStatus = "done"
	MarkdownVarianceStatusFailed  MarkdownVarianceStatus = "failed"
)

// MarkdownVariance is a markdown variance. Its code is unique within a tenant.
type MarkdownVariance struct {
	Code     string
	Title    string
	Reviewer string
	Brand    string
	Ratio    float64
	Status   MarkdownVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownVariance) IsTerminal() bool {
	switch m.Status {
	case MarkdownVarianceStatusFailed:
		return true
	}
	return false
}

func (m *MarkdownVariance) CanMoveTo(next MarkdownVarianceStatus) bool {
	switch m.Status {
	case MarkdownVarianceStatusNew:
		return next == MarkdownVarianceStatusRunning || next == MarkdownVarianceStatusDone
	case MarkdownVarianceStatusQueued:
		return next == MarkdownVarianceStatusDone || next == MarkdownVarianceStatusFailed
	case MarkdownVarianceStatusRunning:
		switch next {
		case MarkdownVarianceStatusDone, MarkdownVarianceStatusFailed:
			return true
		}
		return false
	case MarkdownVarianceStatusDone:
		switch next {
		case MarkdownVarianceStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownVariance) MoveTo(next MarkdownVarianceStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown variance %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *MarkdownVariance) Label() string {
	return fmt.Sprintf("%v: %v", m.Code, m.Title)
}

func (m *MarkdownVariance) MeasuredValue() float64 {
	return m.Ratio
}

func (m *MarkdownVariance) Copy() *MarkdownVariance {
	return &MarkdownVariance{
		Code:     m.Code,
		Title:    m.Title,
		Reviewer: m.Reviewer,
		Brand:    m.Brand,
		Ratio:    m.Ratio,
		Status:   m.Status,
	}
}

func (m *MarkdownVariance) GroupKey() string {
	return text.Normalize(m.Title)
}

// NewMarkdownVariance starts a markdown variance in status new.
func NewMarkdownVariance(code string, title string) *MarkdownVariance {
	return &MarkdownVariance{
		Code:     code,
		Title:    title,
		Reviewer: "",
		Brand:    "",
		Ratio:    0.0,
		Status:   MarkdownVarianceStatusNew,
	}
}

// MarkdownVarianceStore keeps markdown variances by code.
type MarkdownVarianceStore interface {
	Find(code string) (*MarkdownVariance, bool)
	Save(item *MarkdownVariance)
	Remove(code string) bool
	List() []*MarkdownVariance
}

// MemoryMarkdownVarianceStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownVarianceStore struct {
	Items map[string]*MarkdownVariance
	Order []string
}

var _ MarkdownVarianceStore = (*MemoryMarkdownVarianceStore)(nil)

func (m *MemoryMarkdownVarianceStore) Find(code string) (*MarkdownVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownVarianceStore) Save(item *MarkdownVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownVarianceStore) Remove(code string) bool {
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

func (m *MemoryMarkdownVarianceStore) List() []*MarkdownVariance {
	out := []*MarkdownVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownVarianceStore() MarkdownVarianceStore {
	return &MemoryMarkdownVarianceStore{Items: map[string]*MarkdownVariance{}, Order: []string{}}
}

// CachedMarkdownVarianceStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownVarianceStore struct {
	Inner  MarkdownVarianceStore
	Cache  *cache.TTLCache[*MarkdownVariance]
	Hits   int
	Misses int
}

var _ MarkdownVarianceStore = (*CachedMarkdownVarianceStore)(nil)

func (c *CachedMarkdownVarianceStore) Find(code string) (*MarkdownVariance, bool) {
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

func (c *CachedMarkdownVarianceStore) Save(item *MarkdownVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownVarianceStore) List() []*MarkdownVariance {
	return c.Inner.List()
}

func NewCachedMarkdownVarianceStore(inner MarkdownVarianceStore, ttl int, clockValue clock.Clock) MarkdownVarianceStore {
	return &CachedMarkdownVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownVariance](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownVarianceQuery selects markdown variances. Empty fields match all.
type MarkdownVarianceQuery struct {
	Title    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (m *MarkdownVarianceQuery) Matches(item *MarkdownVariance) bool {
	if m.Title != "" && text.Normalize(item.Title) != text.Normalize(m.Title) {
		return false
	}
	if item.Ratio < m.MinRatio {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownVarianceQuery) Apply(items []*MarkdownVariance) []*MarkdownVariance {
	matched := collections.Filter(items, func(candidate *MarkdownVariance) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownVariances(store MarkdownVarianceStore, query *MarkdownVarianceQuery) []*MarkdownVariance {
	return query.Apply(store.List())
}

// MarkdownVarianceAdjuster is one step of the markdown variance calculation.
type MarkdownVarianceAdjuster interface {
	Describe() string
	Adjust(item *MarkdownVariance, value float64) float64
}

type PercentMarkdownVarianceAdjuster struct {
	Percent float64
}

var _ MarkdownVarianceAdjuster = (*PercentMarkdownVarianceAdjuster)(nil)

func (p *PercentMarkdownVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentMarkdownVarianceAdjuster) Adjust(item *MarkdownVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapMarkdownVarianceAdjuster struct {
	Cap float64
}

var _ MarkdownVarianceAdjuster = (*CapMarkdownVarianceAdjuster)(nil)

func (c *CapMarkdownVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapMarkdownVarianceAdjuster) Adjust(item *MarkdownVariance, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingMarkdownVarianceAdjuster struct {
	Step float64
}

var _ MarkdownVarianceAdjuster = (*RoundingMarkdownVarianceAdjuster)(nil)

func (r *RoundingMarkdownVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingMarkdownVarianceAdjuster) Adjust(item *MarkdownVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedMarkdownVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownVarianceAdjuster = (*FlaggedMarkdownVarianceAdjuster)(nil)

func (f *FlaggedMarkdownVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownVarianceAdjuster) Adjust(item *MarkdownVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumMarkdownVarianceAdjuster struct {
	Minimum float64
}

var _ MarkdownVarianceAdjuster = (*MinimumMarkdownVarianceAdjuster)(nil)

func (m *MinimumMarkdownVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumMarkdownVarianceAdjuster) Adjust(item *MarkdownVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// MarkdownVarianceEngine runs the markdown variance steps in order and keeps a trace of each.
type MarkdownVarianceEngine struct {
	Steps   []MarkdownVarianceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownVarianceEngine) Evaluate(item *MarkdownVariance) float64 {
	current := item.MeasuredValue()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *MarkdownVarianceEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownVarianceEngine) EvaluateAll(items []*MarkdownVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultMarkdownVarianceEngine(flagsValue *flags.Registry) *MarkdownVarianceEngine {
	return &MarkdownVarianceEngine{
		Steps: []MarkdownVarianceAdjuster{
			&PercentMarkdownVarianceAdjuster{Percent: 23.6},
			&CapMarkdownVarianceAdjuster{Cap: 35389.0},
			&RoundingMarkdownVarianceAdjuster{Step: 0.25},
			&FlaggedMarkdownVarianceAdjuster{Flags: flagsValue, Flag: "markdown-variance-capped", Percent: 1.9},
			&MinimumMarkdownVarianceAdjuster{Minimum: 11.7},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 43017.8,
	}
}

// ClassifyMarkdownVariance names the band a markdown variance score falls in.
func ClassifyMarkdownVariance(score float64) string {
	if score < 29.1 {
		return "ok"
	}
	if score < 64.0 {
		return "low"
	}
	return "medium"
}

// NormalizeMarkdownVarianceCode puts a markdown variance code in its canonical MV- form.
func NormalizeMarkdownVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MV-") {
		return clean
	}
	return fmt.Sprintf("MV-%v", strings.ReplaceAll(clean, " ", "-"))
}
