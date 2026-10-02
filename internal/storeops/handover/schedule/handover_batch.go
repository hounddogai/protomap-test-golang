package schedule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoverBatchStatus where a handover batch is in its life cycle.
type HandoverBatchStatus string

const (
	HandoverBatchStatusIdle     HandoverBatchStatus = "idle"
	HandoverBatchStatusWarming  HandoverBatchStatus = "warming"
	HandoverBatchStatusReady    HandoverBatchStatus = "ready"
	HandoverBatchStatusDraining HandoverBatchStatus = "draining"
	HandoverBatchStatusStopped  HandoverBatchStatus = "stopped"
)

// HandoverBatch is a handover batch as the handover team keeps it.
type HandoverBatch struct {
	Code       string
	Title      string
	ShelfCode  string
	Checksum   string
	Phone      string
	Revision   int
	Limit      int
	WindowDays int
	Summary    string
	EndsAt     int
	Attempts   int
	Status     HandoverBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverBatch) IsTerminal() bool {
	switch h.Status {
	case HandoverBatchStatusStopped:
		return true
	}
	return false
}

func (h *HandoverBatch) CanMoveTo(next HandoverBatchStatus) bool {
	switch h.Status {
	case HandoverBatchStatusIdle:
		return next == HandoverBatchStatusWarming || next == HandoverBatchStatusReady
	case HandoverBatchStatusWarming:
		switch next {
		case HandoverBatchStatusDraining, HandoverBatchStatusStopped:
			return true
		}
		return false
	case HandoverBatchStatusReady:
		switch next {
		case HandoverBatchStatusDraining, HandoverBatchStatusStopped:
			return true
		}
		return false
	case HandoverBatchStatusDraining:
		switch next {
		case HandoverBatchStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverBatch) MoveTo(next HandoverBatchStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover batch %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.EndsAt = int(time.Now().Unix())
	h.Revision += 1
	return nil
}

func (h *HandoverBatch) Label() string {
	return fmt.Sprintf("%v %v", "handover batch", h.Code)
}

func (h *HandoverBatch) AdjustedVolume() float64 {
	return math.Round((float64(h.EndsAt)+float64(h.Attempts))*100) / 100
}

func (h *HandoverBatch) Copy() *HandoverBatch {
	return &HandoverBatch{
		Code:       h.Code,
		Title:      h.Title,
		ShelfCode:  h.ShelfCode,
		Checksum:   h.Checksum,
		Phone:      h.Phone,
		Revision:   h.Revision,
		Limit:      h.Limit,
		WindowDays: h.WindowDays,
		Summary:    h.Summary,
		EndsAt:     h.EndsAt,
		Attempts:   h.Attempts,
		Status:     h.Status,
	}
}

func (h *HandoverBatch) GroupKey() string {
	return text.Normalize(h.Title)
}

// NewHandoverBatch starts a handover batch in status idle.
func NewHandoverBatch(code string, title string) *HandoverBatch {
	return &HandoverBatch{
		Code:       code,
		Title:      title,
		ShelfCode:  "",
		Checksum:   "",
		Phone:      "",
		Revision:   0,
		Limit:      0,
		WindowDays: 0,
		Summary:    "",
		EndsAt:     0,
		Attempts:   0,
		Status:     HandoverBatchStatusIdle,
	}
}

// HandoverBatchStore keeps handover batches by code.
type HandoverBatchStore interface {
	Find(code string) (*HandoverBatch, bool)
	Save(item *HandoverBatch)
	Remove(code string) bool
	List() []*HandoverBatch
}

// MemoryHandoverBatchStore keeps records in memory, in the order they were first saved.
type MemoryHandoverBatchStore struct {
	Items map[string]*HandoverBatch
	Order []string
}

var _ HandoverBatchStore = (*MemoryHandoverBatchStore)(nil)

func (m *MemoryHandoverBatchStore) Find(code string) (*HandoverBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverBatchStore) Save(item *HandoverBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverBatchStore) Remove(code string) bool {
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

func (m *MemoryHandoverBatchStore) List() []*HandoverBatch {
	out := []*HandoverBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverBatchStore() HandoverBatchStore {
	return &MemoryHandoverBatchStore{Items: map[string]*HandoverBatch{}, Order: []string{}}
}

// CachedHandoverBatchStore serves reads from a short-lived cache in front of another store.
type CachedHandoverBatchStore struct {
	Inner  HandoverBatchStore
	Cache  *cache.TTLCache[*HandoverBatch]
	Hits   int
	Misses int
}

var _ HandoverBatchStore = (*CachedHandoverBatchStore)(nil)

func (c *CachedHandoverBatchStore) Find(code string) (*HandoverBatch, bool) {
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

func (c *CachedHandoverBatchStore) Save(item *HandoverBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverBatchStore) List() []*HandoverBatch {
	return c.Inner.List()
}

func NewCachedHandoverBatchStore(inner HandoverBatchStore, ttl int, clockValue clock.Clock) HandoverBatchStore {
	return &CachedHandoverBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverBatch](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverBatchQuery selects handover batches. Empty fields match all.
type HandoverBatchQuery struct {
	Title       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (h *HandoverBatchQuery) Matches(item *HandoverBatch) bool {
	if h.Title != "" && text.Normalize(item.Title) != text.Normalize(h.Title) {
		return false
	}
	if item.Attempts < h.MinAttempts {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverBatchQuery) Apply(items []*HandoverBatch) []*HandoverBatch {
	matched := collections.Filter(items, func(candidate *HandoverBatch) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverBatches(store HandoverBatchStore, query *HandoverBatchQuery) []*HandoverBatch {
	return query.Apply(store.List())
}

// HandoverBatchModifier is one step of the handover batch calculation.
type HandoverBatchModifier interface {
	Describe() string
	Adjust(item *HandoverBatch, value float64) float64
}

type HandoverBatchEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ HandoverBatchModifier = (*HandoverBatchEndsAtOffsetAdjuster)(nil)

func (h *HandoverBatchEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", h.Weight)
}

func (h *HandoverBatchEndsAtOffsetAdjuster) Adjust(item *HandoverBatch, value float64) float64 {
	return value + float64(item.EndsAt)*h.Weight
}

type TitleHandoverBatchAdjuster struct {
	Factors map[string]float64
}

var _ HandoverBatchModifier = (*TitleHandoverBatchAdjuster)(nil)

func (thba *TitleHandoverBatchAdjuster) Describe() string {
	return "by title"
}

func (thba *TitleHandoverBatchAdjuster) Adjust(item *HandoverBatch, value float64) float64 {
	factor, ok := thba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedHandoverBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoverBatchModifier = (*FlaggedHandoverBatchAdjuster)(nil)

func (f *FlaggedHandoverBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoverBatchAdjuster) Adjust(item *HandoverBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentHandoverBatchAdjuster struct {
	Percent float64
}

var _ HandoverBatchModifier = (*PercentHandoverBatchAdjuster)(nil)

func (p *PercentHandoverBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoverBatchAdjuster) Adjust(item *HandoverBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredHandoverBatchAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoverBatchModifier = (*TieredHandoverBatchAdjuster)(nil)

func (thba *TieredHandoverBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thba.Bounds))
}

func (thba *TieredHandoverBatchAdjuster) Adjust(item *HandoverBatch, value float64) float64 {
	for index := range len(thba.Bounds) {
		if value <= thba.Bounds[index] && index < len(thba.Rates) {
			return value * thba.Rates[index]
		}
	}
	return value
}

type CapHandoverBatchAdjuster struct {
	Cap float64
}

var _ HandoverBatchModifier = (*CapHandoverBatchAdjuster)(nil)

func (c *CapHandoverBatchAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoverBatchAdjuster) Adjust(item *HandoverBatch, value float64) float64 {
	return min(value, c.Cap)
}

// HandoverBatchEngine runs the handover batch steps in order and keeps a trace of each.
type HandoverBatchEngine struct {
	Steps   []HandoverBatchModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverBatchEngine) Evaluate(item *HandoverBatch) float64 {
	current := item.AdjustedVolume()
	h.Trace = []string{}
	for index := range len(h.Steps) {
		step := h.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			h.Trace = append(h.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < h.Floor {
		return h.Floor
	}
	if current > h.Ceiling {
		return h.Ceiling
	}
	return current
}

func (h *HandoverBatchEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverBatchEngine) EvaluateAll(items []*HandoverBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Evaluate(item)
	}
	return results
}

func DefaultHandoverBatchEngine(flagsValue *flags.Registry) *HandoverBatchEngine {
	return &HandoverBatchEngine{
		Steps: []HandoverBatchModifier{
			&HandoverBatchEndsAtOffsetAdjuster{Weight: 1.02},
			&TitleHandoverBatchAdjuster{
				Factors: map[string]float64{"online": 1.34, "west": 0.84, "north": 0.79},
			},
			&FlaggedHandoverBatchAdjuster{Flags: flagsValue, Flag: "handover-batch-lenient", Percent: 5.2},
			&PercentHandoverBatchAdjuster{Percent: 1.9},
			&TieredHandoverBatchAdjuster{Bounds: []float64{7951.0, 9118.0}, Rates: []float64{0.83, 0.86}},
			&CapHandoverBatchAdjuster{Cap: 21825.0},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 88624.9,
	}
}

func HandoverBatchWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.3
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func HandoverBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeHandoverBatch runs the default retry policy against a probe that succeeds late.
func ProbeHandoverBatch() int {
	policy := retry.DefaultPolicy("handover-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeHandoverBatchCode puts a handover batch code in its canonical HB- form.
func NormalizeHandoverBatchCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HB-") {
		return clean
	}
	return fmt.Sprintf("HB-%v", strings.ReplaceAll(clean, " ", "-"))
}
