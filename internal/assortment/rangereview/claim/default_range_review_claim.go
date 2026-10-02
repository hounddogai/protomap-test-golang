package claim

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultRangeReviewClaimStatus where a default range review claim is in its life cycle.
type DefaultRangeReviewClaimStatus string

const (
	DefaultRangeReviewClaimStatusCreated   DefaultRangeReviewClaimStatus = "created"
	DefaultRangeReviewClaimStatusValidated DefaultRangeReviewClaimStatus = "validated"
	DefaultRangeReviewClaimStatusPublished DefaultRangeReviewClaimStatus = "published"
	DefaultRangeReviewClaimStatusRetired   DefaultRangeReviewClaimStatus = "retired"
)

// DefaultRangeReviewClaim is the record of a default range review claim and its current status.
type DefaultRangeReviewClaim struct {
	Code       string
	Title      string
	Weight     float64
	Category   string
	MarginRate float64
	Budget     float64
	GraceDays  int
	Discount   float64
	Checksum   string
	Retries    int
	Status     DefaultRangeReviewClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultRangeReviewClaim) IsTerminal() bool {
	switch d.Status {
	case DefaultRangeReviewClaimStatusRetired:
		return true
	}
	return false
}

func (d *DefaultRangeReviewClaim) CanMoveTo(next DefaultRangeReviewClaimStatus) bool {
	switch d.Status {
	case DefaultRangeReviewClaimStatusCreated:
		return next == DefaultRangeReviewClaimStatusPublished || next == DefaultRangeReviewClaimStatusRetired
	case DefaultRangeReviewClaimStatusValidated:
		switch next {
		case DefaultRangeReviewClaimStatusPublished, DefaultRangeReviewClaimStatusRetired:
			return true
		}
		return false
	case DefaultRangeReviewClaimStatusPublished:
		return next == DefaultRangeReviewClaimStatusRetired
	}
	return false
}

func (d *DefaultRangeReviewClaim) MoveTo(next DefaultRangeReviewClaimStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default range review claim %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultRangeReviewClaim) Label() string {
	return fmt.Sprintf("%v %v", "default range review claim", d.Code)
}

func (d *DefaultRangeReviewClaim) NetExposure() float64 {
	return math.Round((d.Budget-float64(d.Retries))*100) / 100
}

func (d *DefaultRangeReviewClaim) Copy() *DefaultRangeReviewClaim {
	return &DefaultRangeReviewClaim{
		Code:       d.Code,
		Title:      d.Title,
		Weight:     d.Weight,
		Category:   d.Category,
		MarginRate: d.MarginRate,
		Budget:     d.Budget,
		GraceDays:  d.GraceDays,
		Discount:   d.Discount,
		Checksum:   d.Checksum,
		Retries:    d.Retries,
		Status:     d.Status,
	}
}

func (d *DefaultRangeReviewClaim) GroupKey() string {
	return text.Normalize(d.Category)
}

// NewDefaultRangeReviewClaim starts a default range review claim in status created.
func NewDefaultRangeReviewClaim(code string, title string) *DefaultRangeReviewClaim {
	return &DefaultRangeReviewClaim{
		Code:       code,
		Title:      title,
		Weight:     0.0,
		Category:   "",
		MarginRate: 0.0,
		Budget:     0.0,
		GraceDays:  0,
		Discount:   0.0,
		Checksum:   "",
		Retries:    0,
		Status:     DefaultRangeReviewClaimStatusCreated,
	}
}

// DefaultRangeReviewClaimStore keeps default range review claims by code.
type DefaultRangeReviewClaimStore interface {
	Find(code string) (*DefaultRangeReviewClaim, bool)
	Save(item *DefaultRangeReviewClaim)
	Remove(code string) bool
	List() []*DefaultRangeReviewClaim
}

// MemoryDefaultRangeReviewClaimStore keeps records in memory, in the order they were first saved.
type MemoryDefaultRangeReviewClaimStore struct {
	Items map[string]*DefaultRangeReviewClaim
	Order []string
}

var _ DefaultRangeReviewClaimStore = (*MemoryDefaultRangeReviewClaimStore)(nil)

func (m *MemoryDefaultRangeReviewClaimStore) Find(code string) (*DefaultRangeReviewClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultRangeReviewClaimStore) Save(item *DefaultRangeReviewClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultRangeReviewClaimStore) Remove(code string) bool {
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

func (m *MemoryDefaultRangeReviewClaimStore) List() []*DefaultRangeReviewClaim {
	out := []*DefaultRangeReviewClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultRangeReviewClaimStore() DefaultRangeReviewClaimStore {
	return &MemoryDefaultRangeReviewClaimStore{Items: map[string]*DefaultRangeReviewClaim{}, Order: []string{}}
}

// CachedDefaultRangeReviewClaimStore serves reads from a short-lived cache in front of another store.
type CachedDefaultRangeReviewClaimStore struct {
	Inner  DefaultRangeReviewClaimStore
	Cache  *cache.TTLCache[*DefaultRangeReviewClaim]
	Hits   int
	Misses int
}

var _ DefaultRangeReviewClaimStore = (*CachedDefaultRangeReviewClaimStore)(nil)

func (c *CachedDefaultRangeReviewClaimStore) Find(code string) (*DefaultRangeReviewClaim, bool) {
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

func (c *CachedDefaultRangeReviewClaimStore) Save(item *DefaultRangeReviewClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultRangeReviewClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultRangeReviewClaimStore) List() []*DefaultRangeReviewClaim {
	return c.Inner.List()
}

func NewCachedDefaultRangeReviewClaimStore(inner DefaultRangeReviewClaimStore, ttl int, clockValue clock.Clock) DefaultRangeReviewClaimStore {
	return &CachedDefaultRangeReviewClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultRangeReviewClaim](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultRangeReviewClaimQuery selects default range review claims. Empty fields match all.
type DefaultRangeReviewClaimQuery struct {
	Category     string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (d *DefaultRangeReviewClaimQuery) Matches(item *DefaultRangeReviewClaim) bool {
	if d.Category != "" && text.Normalize(item.Category) != text.Normalize(d.Category) {
		return false
	}
	if item.GraceDays < d.MinGraceDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultRangeReviewClaimQuery) Apply(items []*DefaultRangeReviewClaim) []*DefaultRangeReviewClaim {
	matched := collections.Filter(items, func(candidate *DefaultRangeReviewClaim) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultRangeReviewClaims(store DefaultRangeReviewClaimStore, query *DefaultRangeReviewClaimQuery) []*DefaultRangeReviewClaim {
	return query.Apply(store.List())
}

// DefaultRangeReviewClaimAdjuster is one step of the default range review claim calculation.
type DefaultRangeReviewClaimAdjuster interface {
	Describe() string
	Adjust(item *DefaultRangeReviewClaim, value float64) float64
}

type CategoryDefaultRangeReviewClaimAdjuster struct {
	Factors map[string]float64
}

var _ DefaultRangeReviewClaimAdjuster = (*CategoryDefaultRangeReviewClaimAdjuster)(nil)

func (c *CategoryDefaultRangeReviewClaimAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryDefaultRangeReviewClaimAdjuster) Adjust(item *DefaultRangeReviewClaim, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapDefaultRangeReviewClaimAdjuster struct {
	Cap float64
}

var _ DefaultRangeReviewClaimAdjuster = (*CapDefaultRangeReviewClaimAdjuster)(nil)

func (c *CapDefaultRangeReviewClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultRangeReviewClaimAdjuster) Adjust(item *DefaultRangeReviewClaim, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedDefaultRangeReviewClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultRangeReviewClaimAdjuster = (*FlaggedDefaultRangeReviewClaimAdjuster)(nil)

func (f *FlaggedDefaultRangeReviewClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultRangeReviewClaimAdjuster) Adjust(item *DefaultRangeReviewClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// DefaultRangeReviewClaimEngineExtra runs the default range review claim steps in order and keeps a trace of
// each.
type DefaultRangeReviewClaimEngineExtra struct {
	Steps   []DefaultRangeReviewClaimAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultRangeReviewClaimEngineExtra) Evaluate(item *DefaultRangeReviewClaim) float64 {
	current := item.NetExposure()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultRangeReviewClaimEngineExtra) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultRangeReviewClaimEngineExtra) EvaluateAll(items []*DefaultRangeReviewClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDefaultRangeReviewClaimEngine(flagsValue *flags.Registry) *DefaultRangeReviewClaimEngineExtra {
	return &DefaultRangeReviewClaimEngineExtra{
		Steps: []DefaultRangeReviewClaimAdjuster{
			&CategoryDefaultRangeReviewClaimAdjuster{Factors: map[string]float64{"east": 0.79, "north": 0.89}},
			&CapDefaultRangeReviewClaimAdjuster{Cap: 2353.0},
			&FlaggedDefaultRangeReviewClaimAdjuster{
				Flags:   flagsValue,
				Flag:    "default-range-review-claim-regional",
				Percent: 9.2,
			},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 74665.9,
	}
}

// ProbeDefaultRangeReviewClaim runs the default retry policy against a probe that succeeds late.
func ProbeDefaultRangeReviewClaim() int {
	policy := retry.DefaultPolicy("default-range-review-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeDefaultRangeReviewClaimLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DefaultRangeReviewClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.93
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
