package cycle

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

// HandoffBaselineStatus where a handoff baseline is in its life cycle.
type HandoffBaselineStatus string

const (
	HandoffBaselineStatusDraft     HandoffBaselineStatus = "draft"
	HandoffBaselineStatusPending   HandoffBaselineStatus = "pending"
	HandoffBaselineStatusActive    HandoffBaselineStatus = "active"
	HandoffBaselineStatusSuspended HandoffBaselineStatus = "suspended"
	HandoffBaselineStatusClosed    HandoffBaselineStatus = "closed"
)

// HandoffBaseline is a handoff baseline as the handoff team keeps it.
type HandoffBaseline struct {
	Code      string
	Name      string
	ListPrice float64
	Channel   string
	ShelfCode string
	Version   int
	Status    HandoffBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffBaseline) IsTerminal() bool {
	switch h.Status {
	case HandoffBaselineStatusClosed:
		return true
	}
	return false
}

func (h *HandoffBaseline) CanMoveTo(next HandoffBaselineStatus) bool {
	switch h.Status {
	case HandoffBaselineStatusDraft:
		switch next {
		case HandoffBaselineStatusPending:
			return true
		}
		return false
	case HandoffBaselineStatusPending:
		switch next {
		case HandoffBaselineStatusSuspended:
			return true
		}
		return false
	case HandoffBaselineStatusActive:
		switch next {
		case HandoffBaselineStatusClosed:
			return true
		}
		return false
	case HandoffBaselineStatusSuspended:
		return next == HandoffBaselineStatusClosed
	}
	return false
}

func (h *HandoffBaseline) MoveTo(next HandoffBaselineStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff baseline %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.Version += 1
	return nil
}

func (h *HandoffBaseline) Label() string {
	return fmt.Sprintf("%v: %v", h.Code, h.Name)
}

func (h *HandoffBaseline) NetTotal() float64 {
	return math.Round(h.ListPrice*float64(h.Version)*100) / 100
}

func (h *HandoffBaseline) Copy() *HandoffBaseline {
	return &HandoffBaseline{
		Code:      h.Code,
		Name:      h.Name,
		ListPrice: h.ListPrice,
		Channel:   h.Channel,
		ShelfCode: h.ShelfCode,
		Version:   h.Version,
		Status:    h.Status,
	}
}

func (h *HandoffBaseline) GroupKey() string {
	return text.Normalize(h.Channel)
}

// NewHandoffBaseline starts a handoff baseline in status draft.
func NewHandoffBaseline(code string, name string) *HandoffBaseline {
	return &HandoffBaseline{
		Code:      code,
		Name:      name,
		ListPrice: 0.0,
		Channel:   "",
		ShelfCode: "",
		Version:   0,
		Status:    HandoffBaselineStatusDraft,
	}
}

// HandoffBaselineStore keeps handoff baselines by code.
type HandoffBaselineStore interface {
	Find(code string) (*HandoffBaseline, bool)
	Save(item *HandoffBaseline)
	Remove(code string) bool
	List() []*HandoffBaseline
}

// MemoryHandoffBaselineStore keeps records in memory, in the order they were first saved.
type MemoryHandoffBaselineStore struct {
	Items map[string]*HandoffBaseline
	Order []string
}

var _ HandoffBaselineStore = (*MemoryHandoffBaselineStore)(nil)

func (m *MemoryHandoffBaselineStore) Find(code string) (*HandoffBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffBaselineStore) Save(item *HandoffBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffBaselineStore) Remove(code string) bool {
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

func (m *MemoryHandoffBaselineStore) List() []*HandoffBaseline {
	out := []*HandoffBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffBaselineStore() HandoffBaselineStore {
	return &MemoryHandoffBaselineStore{Items: map[string]*HandoffBaseline{}, Order: []string{}}
}

// CachedHandoffBaselineStore serves reads from a short-lived cache in front of another store.
type CachedHandoffBaselineStore struct {
	Inner  HandoffBaselineStore
	Cache  *cache.TTLCache[*HandoffBaseline]
	Hits   int
	Misses int
}

var _ HandoffBaselineStore = (*CachedHandoffBaselineStore)(nil)

func (c *CachedHandoffBaselineStore) Find(code string) (*HandoffBaseline, bool) {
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

func (c *CachedHandoffBaselineStore) Save(item *HandoffBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffBaselineStore) List() []*HandoffBaseline {
	return c.Inner.List()
}

func NewCachedHandoffBaselineStore(inner HandoffBaselineStore, ttl int, clockValue clock.Clock) HandoffBaselineStore {
	return &CachedHandoffBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffBaseline](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffBaselineQuery selects handoff baselines. Empty fields match all.
type HandoffBaselineQuery struct {
	Channel    string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (h *HandoffBaselineQuery) Matches(item *HandoffBaseline) bool {
	if h.Channel != "" && text.Normalize(item.Channel) != text.Normalize(h.Channel) {
		return false
	}
	if item.Version < h.MinVersion {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffBaselineQuery) Apply(items []*HandoffBaseline) []*HandoffBaseline {
	matched := collections.Filter(items, func(candidate *HandoffBaseline) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffBaselines(store HandoffBaselineStore, query *HandoffBaselineQuery) []*HandoffBaseline {
	return query.Apply(store.List())
}

// HandoffBaselineStep is one step of the handoff baseline calculation.
type HandoffBaselineStep interface {
	Describe() string
	Adjust(item *HandoffBaseline, value float64) float64
}

type HandoffBaselineListPriceOffsetAdjuster struct {
	Weight float64
}

var _ HandoffBaselineStep = (*HandoffBaselineListPriceOffsetAdjuster)(nil)

func (h *HandoffBaselineListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", h.Weight)
}

func (h *HandoffBaselineListPriceOffsetAdjuster) Adjust(item *HandoffBaseline, value float64) float64 {
	return value + item.ListPrice*h.Weight
}

type PercentHandoffBaselineAdjuster struct {
	Percent float64
}

var _ HandoffBaselineStep = (*PercentHandoffBaselineAdjuster)(nil)

func (p *PercentHandoffBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoffBaselineAdjuster) Adjust(item *HandoffBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapHandoffBaselineAdjuster struct {
	Cap float64
}

var _ HandoffBaselineStep = (*CapHandoffBaselineAdjuster)(nil)

func (c *CapHandoffBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoffBaselineAdjuster) Adjust(item *HandoffBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type TieredHandoffBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffBaselineStep = (*TieredHandoffBaselineAdjuster)(nil)

func (thba *TieredHandoffBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thba.Bounds))
}

func (thba *TieredHandoffBaselineAdjuster) Adjust(item *HandoffBaseline, value float64) float64 {
	for index := range len(thba.Bounds) {
		if value <= thba.Bounds[index] && index < len(thba.Rates) {
			return value * thba.Rates[index]
		}
	}
	return value
}

// HandoffBaselineEngine runs the handoff baseline steps in order and keeps a trace of each.
type HandoffBaselineEngine struct {
	Steps   []HandoffBaselineStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffBaselineEngine) Compute(item *HandoffBaseline) float64 {
	current := item.NetTotal()
	h.Trace = []string{}
	for _, step := range h.Steps {
		next := step.Adjust(item, current)
		h.Trace = append(h.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, h.Floor, h.Ceiling)
}

func (h *HandoffBaselineEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffBaselineEngine) EvaluateAll(items []*HandoffBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Compute(item)
	}
	return results
}

func DefaultHandoffBaselineEngine() *HandoffBaselineEngine {
	return &HandoffBaselineEngine{
		Steps: []HandoffBaselineStep{
			&HandoffBaselineListPriceOffsetAdjuster{Weight: 0.05},
			&PercentHandoffBaselineAdjuster{Percent: -2.9},
			&CapHandoffBaselineAdjuster{Cap: 48901.0},
			&TieredHandoffBaselineAdjuster{Bounds: []float64{8335.0, 8920.0}, Rates: []float64{1.04, 0.82}},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 84088.5,
	}
}

func HandoffBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func MergeHandoffBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeHandoffBaselineCode puts a handoff baseline code in its canonical HB- form.
func NormalizeHandoffBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HB-") {
		return clean
	}
	return fmt.Sprintf("HB-%v", strings.ReplaceAll(clean, " ", "-"))
}
