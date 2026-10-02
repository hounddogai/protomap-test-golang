package storedraft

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

// ManualShipFromStoreTemplateStatus where a manual ship from store template is in its life cycle.
type ManualShipFromStoreTemplateStatus string

const (
	ManualShipFromStoreTemplateStatusNew     ManualShipFromStoreTemplateStatus = "new"
	ManualShipFromStoreTemplateStatusQueued  ManualShipFromStoreTemplateStatus = "queued"
	ManualShipFromStoreTemplateStatusRunning ManualShipFromStoreTemplateStatus = "running"
	ManualShipFromStoreTemplateStatusDone    ManualShipFromStoreTemplateStatus = "done"
	ManualShipFromStoreTemplateStatusFailed  ManualShipFromStoreTemplateStatus = "failed"
)

// ManualShipFromStoreTemplate is a manual ship from store template. Its code is unique within a tenant.
type ManualShipFromStoreTemplate struct {
	Code       string
	Label      string
	Name       string
	Archived   bool
	Region     string
	TaxCode    string
	Attributes map[string]string
	Quantity   int
	Status     ManualShipFromStoreTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualShipFromStoreTemplate) IsTerminal() bool {
	switch m.Status {
	case ManualShipFromStoreTemplateStatusFailed:
		return true
	}
	return false
}

func (m *ManualShipFromStoreTemplate) CanMoveTo(next ManualShipFromStoreTemplateStatus) bool {
	switch m.Status {
	case ManualShipFromStoreTemplateStatusNew:
		return next == ManualShipFromStoreTemplateStatusQueued
	case ManualShipFromStoreTemplateStatusQueued:
		switch next {
		case ManualShipFromStoreTemplateStatusFailed:
			return true
		}
		return false
	case ManualShipFromStoreTemplateStatusRunning:
		switch next {
		case ManualShipFromStoreTemplateStatusDone, ManualShipFromStoreTemplateStatusFailed:
			return true
		}
		return false
	case ManualShipFromStoreTemplateStatusDone:
		return next == ManualShipFromStoreTemplateStatusFailed
	}
	return false
}

func (m *ManualShipFromStoreTemplate) MoveTo(next ManualShipFromStoreTemplateStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual ship from store template %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualShipFromStoreTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", m.Code, m.Label)
}

func (m *ManualShipFromStoreTemplate) Attribute(key string, fallback string) string {
	found, ok := m.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (m *ManualShipFromStoreTemplate) MeasuredValue() float64 {
	return float64(m.Quantity)
}

func (m *ManualShipFromStoreTemplate) Copy() *ManualShipFromStoreTemplate {
	return &ManualShipFromStoreTemplate{
		Code:       m.Code,
		Label:      m.Label,
		Name:       m.Name,
		Archived:   m.Archived,
		Region:     m.Region,
		TaxCode:    m.TaxCode,
		Attributes: m.Attributes,
		Quantity:   m.Quantity,
		Status:     m.Status,
	}
}

func (m *ManualShipFromStoreTemplate) GroupKey() string {
	return text.Normalize(m.Region)
}

// NewManualShipFromStoreTemplate starts a manual ship from store template in status new.
func NewManualShipFromStoreTemplate(code string, label string) *ManualShipFromStoreTemplate {
	return &ManualShipFromStoreTemplate{
		Code:       code,
		Label:      label,
		Name:       "",
		Archived:   false,
		Region:     "",
		TaxCode:    "",
		Attributes: map[string]string{},
		Quantity:   0,
		Status:     ManualShipFromStoreTemplateStatusNew,
	}
}

// ManualShipFromStoreTemplateStore keeps manual ship from store templates by code.
type ManualShipFromStoreTemplateStore interface {
	Find(code string) (*ManualShipFromStoreTemplate, bool)
	Save(item *ManualShipFromStoreTemplate)
	Remove(code string) bool
	List() []*ManualShipFromStoreTemplate
}

// MemoryManualShipFromStoreTemplateStore keeps records in memory, in the order they were first saved.
type MemoryManualShipFromStoreTemplateStore struct {
	Items map[string]*ManualShipFromStoreTemplate
	Order []string
}

var _ ManualShipFromStoreTemplateStore = (*MemoryManualShipFromStoreTemplateStore)(nil)

func (m *MemoryManualShipFromStoreTemplateStore) Find(code string) (*ManualShipFromStoreTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualShipFromStoreTemplateStore) Save(item *ManualShipFromStoreTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualShipFromStoreTemplateStore) Remove(code string) bool {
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

func (m *MemoryManualShipFromStoreTemplateStore) List() []*ManualShipFromStoreTemplate {
	out := []*ManualShipFromStoreTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualShipFromStoreTemplateStore() ManualShipFromStoreTemplateStore {
	return &MemoryManualShipFromStoreTemplateStore{
		Items: map[string]*ManualShipFromStoreTemplate{},
		Order: []string{},
	}
}

// CachedManualShipFromStoreTemplateStore serves reads from a short-lived cache in front of another store.
type CachedManualShipFromStoreTemplateStore struct {
	Inner  ManualShipFromStoreTemplateStore
	Cache  *cache.TTLCache[*ManualShipFromStoreTemplate]
	Hits   int
	Misses int
}

var _ ManualShipFromStoreTemplateStore = (*CachedManualShipFromStoreTemplateStore)(nil)

func (c *CachedManualShipFromStoreTemplateStore) Find(code string) (*ManualShipFromStoreTemplate, bool) {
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

func (c *CachedManualShipFromStoreTemplateStore) Save(item *ManualShipFromStoreTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualShipFromStoreTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualShipFromStoreTemplateStore) List() []*ManualShipFromStoreTemplate {
	return c.Inner.List()
}

func NewCachedManualShipFromStoreTemplateStore(inner ManualShipFromStoreTemplateStore, ttl int, clockValue clock.Clock) ManualShipFromStoreTemplateStore {
	return &CachedManualShipFromStoreTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualShipFromStoreTemplate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualShipFromStoreTemplateQuery selects manual ship from store templates. Empty fields match all.
type ManualShipFromStoreTemplateQuery struct {
	Region      string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (m *ManualShipFromStoreTemplateQuery) Matches(item *ManualShipFromStoreTemplate) bool {
	if m.Region != "" && text.Normalize(item.Region) != text.Normalize(m.Region) {
		return false
	}
	if item.Quantity < m.MinQuantity {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualShipFromStoreTemplateQuery) Apply(items []*ManualShipFromStoreTemplate) []*ManualShipFromStoreTemplate {
	matched := collections.Filter(items, func(candidate *ManualShipFromStoreTemplate) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualShipFromStoreTemplates(store ManualShipFromStoreTemplateStore, query *ManualShipFromStoreTemplateQuery) []*ManualShipFromStoreTemplate {
	return query.Apply(store.List())
}

// ManualShipFromStoreTemplateAdjuster is one step of the manual ship from store template calculation.
type ManualShipFromStoreTemplateAdjuster interface {
	Describe() string
	Adjust(item *ManualShipFromStoreTemplate, value float64) float64
}

type CapManualShipFromStoreTemplateAdjuster struct {
	Cap float64
}

var _ ManualShipFromStoreTemplateAdjuster = (*CapManualShipFromStoreTemplateAdjuster)(nil)

func (c *CapManualShipFromStoreTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualShipFromStoreTemplateAdjuster) Adjust(item *ManualShipFromStoreTemplate, value float64) float64 {
	return min(value, c.Cap)
}

type PercentManualShipFromStoreTemplateAdjuster struct {
	Percent float64
}

var _ ManualShipFromStoreTemplateAdjuster = (*PercentManualShipFromStoreTemplateAdjuster)(nil)

func (p *PercentManualShipFromStoreTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualShipFromStoreTemplateAdjuster) Adjust(item *ManualShipFromStoreTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ManualShipFromStoreTemplateQuantityOffsetAdjuster struct {
	Weight float64
}

var _ ManualShipFromStoreTemplateAdjuster = (*ManualShipFromStoreTemplateQuantityOffsetAdjuster)(nil)

func (m *ManualShipFromStoreTemplateQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", m.Weight)
}

func (m *ManualShipFromStoreTemplateQuantityOffsetAdjuster) Adjust(item *ManualShipFromStoreTemplate, value float64) float64 {
	return value + float64(item.Quantity)*m.Weight
}

type RoundingManualShipFromStoreTemplateAdjuster struct {
	Step float64
}

var _ ManualShipFromStoreTemplateAdjuster = (*RoundingManualShipFromStoreTemplateAdjuster)(nil)

func (r *RoundingManualShipFromStoreTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualShipFromStoreTemplateAdjuster) Adjust(item *ManualShipFromStoreTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumManualShipFromStoreTemplateAdjuster struct {
	Minimum float64
}

var _ ManualShipFromStoreTemplateAdjuster = (*MinimumManualShipFromStoreTemplateAdjuster)(nil)

func (m *MinimumManualShipFromStoreTemplateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumManualShipFromStoreTemplateAdjuster) Adjust(item *ManualShipFromStoreTemplate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ManualShipFromStoreTemplateEngine runs the manual ship from store template steps in order and keeps a trace
// of each.
type ManualShipFromStoreTemplateEngine struct {
	Steps   []ManualShipFromStoreTemplateAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualShipFromStoreTemplateEngine) Evaluate(item *ManualShipFromStoreTemplate) float64 {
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

func (m *ManualShipFromStoreTemplateEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualShipFromStoreTemplateEngine) EvaluateAll(items []*ManualShipFromStoreTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultManualShipFromStoreTemplateEngine() *ManualShipFromStoreTemplateEngine {
	return &ManualShipFromStoreTemplateEngine{
		Steps: []ManualShipFromStoreTemplateAdjuster{
			&CapManualShipFromStoreTemplateAdjuster{Cap: 19360.0},
			&PercentManualShipFromStoreTemplateAdjuster{Percent: 3.1},
			&ManualShipFromStoreTemplateQuantityOffsetAdjuster{Weight: 0.66},
			&RoundingManualShipFromStoreTemplateAdjuster{Step: 0.05},
			&MinimumManualShipFromStoreTemplateAdjuster{Minimum: 12.4},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 35429.8,
	}
}

func ManualShipFromStoreTemplateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

func ManualShipFromStoreTemplateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.88
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyManualShipFromStoreTemplate names the band a manual ship from store template score falls in.
func ClassifyManualShipFromStoreTemplate(score float64) string {
	if score < 5.9 {
		return "critical"
	}
	if score < 43.2 {
		return "ok"
	}
	if score < 53.3 {
		return "minimal"
	}
	if score < 67.9 {
		return "watch"
	}
	return "high"
}

func ManualShipFromStoreTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
