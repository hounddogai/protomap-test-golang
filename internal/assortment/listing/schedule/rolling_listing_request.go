package schedule

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingListingRequestStatus where a rolling listing request is in its life cycle.
type RollingListingRequestStatus string

const (
	RollingListingRequestStatusNew     RollingListingRequestStatus = "new"
	RollingListingRequestStatusQueued  RollingListingRequestStatus = "queued"
	RollingListingRequestStatusRunning RollingListingRequestStatus = "running"
	RollingListingRequestStatusDone    RollingListingRequestStatus = "done"
	RollingListingRequestStatusFailed  RollingListingRequestStatus = "failed"
)

// RollingListingRequest is a rolling listing request as the listing team keeps it.
type RollingListingRequest struct {
	Code       string
	Name       string
	Notes      string
	Rate       float64
	WindowDays int
	Status     RollingListingRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingListingRequest) IsTerminal() bool {
	switch r.Status {
	case RollingListingRequestStatusFailed:
		return true
	}
	return false
}

func (r *RollingListingRequest) CanMoveTo(next RollingListingRequestStatus) bool {
	switch r.Status {
	case RollingListingRequestStatusNew:
		return next == RollingListingRequestStatusDone || next == RollingListingRequestStatusFailed
	case RollingListingRequestStatusQueued:
		return next == RollingListingRequestStatusRunning || next == RollingListingRequestStatusDone
	case RollingListingRequestStatusRunning:
		return next == RollingListingRequestStatusFailed
	case RollingListingRequestStatusDone:
		switch next {
		case RollingListingRequestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RollingListingRequest) MoveTo(next RollingListingRequestStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling listing request %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingListingRequest) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Name)
}

func (r *RollingListingRequest) WeightedVolume() float64 {
	return math.Round((float64(r.WindowDays)-r.Rate)*100) / 100
}

func (r *RollingListingRequest) Copy() *RollingListingRequest {
	return &RollingListingRequest{
		Code:       r.Code,
		Name:       r.Name,
		Notes:      r.Notes,
		Rate:       r.Rate,
		WindowDays: r.WindowDays,
		Status:     r.Status,
	}
}

func (r *RollingListingRequest) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRollingListingRequest starts a rolling listing request in status new.
func NewRollingListingRequest(code string, name string) *RollingListingRequest {
	return &RollingListingRequest{
		Code:       code,
		Name:       name,
		Notes:      "",
		Rate:       0.0,
		WindowDays: 0,
		Status:     RollingListingRequestStatusNew,
	}
}

// RollingListingRequestStore keeps rolling listing requests by code.
type RollingListingRequestStore interface {
	Find(code string) (*RollingListingRequest, bool)
	Save(item *RollingListingRequest)
	Remove(code string) bool
	List() []*RollingListingRequest
}

// MemoryRollingListingRequestStore keeps records in memory, in the order they were first saved.
type MemoryRollingListingRequestStore struct {
	Items map[string]*RollingListingRequest
	Order []string
}

var _ RollingListingRequestStore = (*MemoryRollingListingRequestStore)(nil)

func (m *MemoryRollingListingRequestStore) Find(code string) (*RollingListingRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingListingRequestStore) Save(item *RollingListingRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingListingRequestStore) Remove(code string) bool {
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

func (m *MemoryRollingListingRequestStore) List() []*RollingListingRequest {
	out := []*RollingListingRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingListingRequestStore() RollingListingRequestStore {
	return &MemoryRollingListingRequestStore{Items: map[string]*RollingListingRequest{}, Order: []string{}}
}

// CachedRollingListingRequestStore serves reads from a short-lived cache in front of another store.
type CachedRollingListingRequestStore struct {
	Inner  RollingListingRequestStore
	Cache  *cache.TTLCache[*RollingListingRequest]
	Hits   int
	Misses int
}

var _ RollingListingRequestStore = (*CachedRollingListingRequestStore)(nil)

func (c *CachedRollingListingRequestStore) Find(code string) (*RollingListingRequest, bool) {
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

func (c *CachedRollingListingRequestStore) Save(item *RollingListingRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingListingRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingListingRequestStore) List() []*RollingListingRequest {
	return c.Inner.List()
}

func NewCachedRollingListingRequestStore(inner RollingListingRequestStore, ttl int, clockValue clock.Clock) RollingListingRequestStore {
	return &CachedRollingListingRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingListingRequest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingListingRequestQuery selects rolling listing requests. Empty fields match all.
type RollingListingRequestQuery struct {
	Name          string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (r *RollingListingRequestQuery) Matches(item *RollingListingRequest) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.WindowDays < r.MinWindowDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingListingRequestQuery) Apply(items []*RollingListingRequest) []*RollingListingRequest {
	matched := collections.Filter(items, func(candidate *RollingListingRequest) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingListingRequests(store RollingListingRequestStore, query *RollingListingRequestQuery) []*RollingListingRequest {
	return query.Apply(store.List())
}

// RollingListingRequestAdjuster is one step of the rolling listing request calculation.
type RollingListingRequestAdjuster interface {
	Describe() string
	Adjust(item *RollingListingRequest, value float64) float64
}

type FlaggedRollingListingRequestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RollingListingRequestAdjuster = (*FlaggedRollingListingRequestAdjuster)(nil)

func (f *FlaggedRollingListingRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRollingListingRequestAdjuster) Adjust(item *RollingListingRequest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapRollingListingRequestAdjuster struct {
	Cap float64
}

var _ RollingListingRequestAdjuster = (*CapRollingListingRequestAdjuster)(nil)

func (c *CapRollingListingRequestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingListingRequestAdjuster) Adjust(item *RollingListingRequest, value float64) float64 {
	return min(value, c.Cap)
}

type RollingListingRequestRateOffsetAdjuster struct {
	Weight float64
}

var _ RollingListingRequestAdjuster = (*RollingListingRequestRateOffsetAdjuster)(nil)

func (r *RollingListingRequestRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", r.Weight)
}

func (r *RollingListingRequestRateOffsetAdjuster) Adjust(item *RollingListingRequest, value float64) float64 {
	return value + item.Rate*r.Weight
}

type PercentRollingListingRequestAdjuster struct {
	Percent float64
}

var _ RollingListingRequestAdjuster = (*PercentRollingListingRequestAdjuster)(nil)

func (p *PercentRollingListingRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingListingRequestAdjuster) Adjust(item *RollingListingRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// RollingListingRequestEngine runs the rolling listing request steps in order and keeps a trace of each.
type RollingListingRequestEngine struct {
	Steps   []RollingListingRequestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingListingRequestEngine) Compute(item *RollingListingRequest) float64 {
	current := item.WeightedVolume()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RollingListingRequestEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingListingRequestEngine) EvaluateAll(items []*RollingListingRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRollingListingRequestEngine(flagsValue *flags.Registry) *RollingListingRequestEngine {
	return &RollingListingRequestEngine{
		Steps: []RollingListingRequestAdjuster{
			&FlaggedRollingListingRequestAdjuster{
				Flags:   flagsValue,
				Flag:    "rolling-listing-request-batched",
				Percent: -6.8,
			},
			&CapRollingListingRequestAdjuster{Cap: 7843.0},
			&RollingListingRequestRateOffsetAdjuster{Weight: 1.85},
			&PercentRollingListingRequestAdjuster{Percent: 14.0},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 79303.8,
	}
}

func RollingListingRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func RollingListingRequestBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeRollingListingRequestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
