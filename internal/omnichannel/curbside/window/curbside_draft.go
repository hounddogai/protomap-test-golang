package window

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CurbsideDraftStatus where a curbside draft is in its life cycle.
type CurbsideDraftStatus string

const (
	CurbsideDraftStatusPlanned    CurbsideDraftStatus = "planned"
	CurbsideDraftStatusScheduled  CurbsideDraftStatus = "scheduled"
	CurbsideDraftStatusInProgress CurbsideDraftStatus = "in_progress"
	CurbsideDraftStatusCompleted  CurbsideDraftStatus = "completed"
	CurbsideDraftStatusCancelled  CurbsideDraftStatus = "cancelled"
)

// CurbsideDraft is a curbside draft. Its code is unique within a tenant.
type CurbsideDraft struct {
	Code            string
	Name            string
	Segment         string
	BatchSize       int
	UpdatedAt       int
	BasketSize      int
	ContactEmail    string
	DurationMinutes int
	DiscountRate    float64
	Status          CurbsideDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideDraft) IsTerminal() bool {
	switch c.Status {
	case CurbsideDraftStatusCancelled:
		return true
	}
	return false
}

func (c *CurbsideDraft) CanMoveTo(next CurbsideDraftStatus) bool {
	switch c.Status {
	case CurbsideDraftStatusPlanned:
		return next == CurbsideDraftStatusInProgress || next == CurbsideDraftStatusCancelled
	case CurbsideDraftStatusScheduled:
		switch next {
		case CurbsideDraftStatusInProgress:
			return true
		}
		return false
	case CurbsideDraftStatusInProgress:
		return next == CurbsideDraftStatusCancelled
	case CurbsideDraftStatusCompleted:
		switch next {
		case CurbsideDraftStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CurbsideDraft) MoveTo(next CurbsideDraftStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside draft %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *CurbsideDraft) Label() string {
	return fmt.Sprintf("%v %v", "curbside draft", c.Code)
}

func (c *CurbsideDraft) NetVolume() float64 {
	return math.Round((float64(c.BasketSize)+float64(c.BatchSize))*100) / 100
}

func (c *CurbsideDraft) Copy() *CurbsideDraft {
	return &CurbsideDraft{
		Code:            c.Code,
		Name:            c.Name,
		Segment:         c.Segment,
		BatchSize:       c.BatchSize,
		UpdatedAt:       c.UpdatedAt,
		BasketSize:      c.BasketSize,
		ContactEmail:    c.ContactEmail,
		DurationMinutes: c.DurationMinutes,
		DiscountRate:    c.DiscountRate,
		Status:          c.Status,
	}
}

func (c *CurbsideDraft) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewCurbsideDraft starts a curbside draft in status planned.
func NewCurbsideDraft(code string, name string) *CurbsideDraft {
	return &CurbsideDraft{
		Code:            code,
		Name:            name,
		Segment:         "",
		BatchSize:       0,
		UpdatedAt:       0,
		BasketSize:      0,
		ContactEmail:    "",
		DurationMinutes: 0,
		DiscountRate:    0.0,
		Status:          CurbsideDraftStatusPlanned,
	}
}

// CurbsideDraftStore keeps curbside drafts by code.
type CurbsideDraftStore interface {
	Find(code string) (*CurbsideDraft, bool)
	Save(item *CurbsideDraft)
	Remove(code string) bool
	List() []*CurbsideDraft
}

// MemoryCurbsideDraftStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideDraftStore struct {
	Items map[string]*CurbsideDraft
	Order []string
}

var _ CurbsideDraftStore = (*MemoryCurbsideDraftStore)(nil)

func (m *MemoryCurbsideDraftStore) Find(code string) (*CurbsideDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideDraftStore) Save(item *CurbsideDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideDraftStore) Remove(code string) bool {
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

func (m *MemoryCurbsideDraftStore) List() []*CurbsideDraft {
	out := []*CurbsideDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideDraftStore() CurbsideDraftStore {
	return &MemoryCurbsideDraftStore{Items: map[string]*CurbsideDraft{}, Order: []string{}}
}

// CachedCurbsideDraftStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideDraftStore struct {
	Inner  CurbsideDraftStore
	Cache  *cache.TTLCache[*CurbsideDraft]
	Hits   int
	Misses int
}

var _ CurbsideDraftStore = (*CachedCurbsideDraftStore)(nil)

func (c *CachedCurbsideDraftStore) Find(code string) (*CurbsideDraft, bool) {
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

func (c *CachedCurbsideDraftStore) Save(item *CurbsideDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideDraftStore) List() []*CurbsideDraft {
	return c.Inner.List()
}

func NewCachedCurbsideDraftStore(inner CurbsideDraftStore, ttl int, clockValue clock.Clock) CurbsideDraftStore {
	return &CachedCurbsideDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideDraft](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideDraftQuery selects curbside drafts. Empty fields match all.
type CurbsideDraftQuery struct {
	Segment      string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (c *CurbsideDraftQuery) Matches(item *CurbsideDraft) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.UpdatedAt < c.MinUpdatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideDraftQuery) Apply(items []*CurbsideDraft) []*CurbsideDraft {
	matched := collections.Filter(items, func(candidate *CurbsideDraft) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideDrafts(store CurbsideDraftStore, query *CurbsideDraftQuery) []*CurbsideDraft {
	return query.Apply(store.List())
}

// CurbsideDraftFactor is one step of the curbside draft calculation.
type CurbsideDraftFactor interface {
	Describe() string
	Adjust(item *CurbsideDraft, value float64) float64
}

type FlaggedCurbsideDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CurbsideDraftFactor = (*FlaggedCurbsideDraftAdjuster)(nil)

func (f *FlaggedCurbsideDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCurbsideDraftAdjuster) Adjust(item *CurbsideDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CurbsideDraftDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ CurbsideDraftFactor = (*CurbsideDraftDiscountRateOffsetAdjuster)(nil)

func (c *CurbsideDraftDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", c.Weight)
}

func (c *CurbsideDraftDiscountRateOffsetAdjuster) Adjust(item *CurbsideDraft, value float64) float64 {
	return value + item.DiscountRate*c.Weight
}

type CapCurbsideDraftAdjuster struct {
	Cap float64
}

var _ CurbsideDraftFactor = (*CapCurbsideDraftAdjuster)(nil)

func (c *CapCurbsideDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCurbsideDraftAdjuster) Adjust(item *CurbsideDraft, value float64) float64 {
	return min(value, c.Cap)
}

type PercentCurbsideDraftAdjuster struct {
	Percent float64
}

var _ CurbsideDraftFactor = (*PercentCurbsideDraftAdjuster)(nil)

func (p *PercentCurbsideDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCurbsideDraftAdjuster) Adjust(item *CurbsideDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SegmentCurbsideDraftAdjuster struct {
	Factors map[string]float64
}

var _ CurbsideDraftFactor = (*SegmentCurbsideDraftAdjuster)(nil)

func (s *SegmentCurbsideDraftAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentCurbsideDraftAdjuster) Adjust(item *CurbsideDraft, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredCurbsideDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CurbsideDraftFactor = (*TieredCurbsideDraftAdjuster)(nil)

func (tcda *TieredCurbsideDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcda.Bounds))
}

func (tcda *TieredCurbsideDraftAdjuster) Adjust(item *CurbsideDraft, value float64) float64 {
	for index := range len(tcda.Bounds) {
		if value <= tcda.Bounds[index] && index < len(tcda.Rates) {
			return value * tcda.Rates[index]
		}
	}
	return value
}

// CurbsideDraftEngine runs the curbside draft steps in order and keeps a trace of each.
type CurbsideDraftEngine struct {
	Steps   []CurbsideDraftFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CurbsideDraftEngine) Compute(item *CurbsideDraft) float64 {
	current := item.NetVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CurbsideDraftEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CurbsideDraftEngine) EvaluateAll(items []*CurbsideDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCurbsideDraftEngine(flagsValue *flags.Registry) *CurbsideDraftEngine {
	return &CurbsideDraftEngine{
		Steps: []CurbsideDraftFactor{
			&FlaggedCurbsideDraftAdjuster{Flags: flagsValue, Flag: "curbside-draft-weighted", Percent: -2.0},
			&CurbsideDraftDiscountRateOffsetAdjuster{Weight: 0.42},
			&CapCurbsideDraftAdjuster{Cap: 9062.0},
			&PercentCurbsideDraftAdjuster{Percent: -10.9},
			&SegmentCurbsideDraftAdjuster{Factors: map[string]float64{"south": 1.18}},
			&TieredCurbsideDraftAdjuster{
				Bounds: []float64{1778.0, 5746.0, 6999.0},
				Rates:  []float64{0.97, 0.9, 0.87},
			},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 54982.9,
	}
}

// NormalizeCurbsideDraftCode puts a curbside draft code in its canonical CD- form.
func NormalizeCurbsideDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CD-") {
		return clean
	}
	return fmt.Sprintf("CD-%v", strings.ReplaceAll(clean, " ", "-"))
}

// CurbsideDraftBudgetFit counts how many amounts fit in a budget of 87213.0, in order.
func CurbsideDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 87213.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
