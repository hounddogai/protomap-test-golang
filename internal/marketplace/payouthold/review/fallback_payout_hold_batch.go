package review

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

// FallbackPayoutHoldBatchStatus where a fallback payout hold batch is in its life cycle.
type FallbackPayoutHoldBatchStatus string

const (
	FallbackPayoutHoldBatchStatusProposed  FallbackPayoutHoldBatchStatus = "proposed"
	FallbackPayoutHoldBatchStatusApproved  FallbackPayoutHoldBatchStatus = "approved"
	FallbackPayoutHoldBatchStatusRejected  FallbackPayoutHoldBatchStatus = "rejected"
	FallbackPayoutHoldBatchStatusWithdrawn FallbackPayoutHoldBatchStatus = "withdrawn"
)

// FallbackPayoutHoldBatch is one fallback payout hold batch, with what the planners need to act on it.
type FallbackPayoutHoldBatch struct {
	Code       string
	Name       string
	Summary    string
	Priority   int
	Segment    string
	WindowDays int
	Version    int
	Budget     float64
	Pinned     bool
	StoreID    string
	Unit       string
	Status     FallbackPayoutHoldBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackPayoutHoldBatch) IsTerminal() bool {
	switch f.Status {
	case FallbackPayoutHoldBatchStatusWithdrawn:
		return true
	}
	return false
}

func (f *FallbackPayoutHoldBatch) CanMoveTo(next FallbackPayoutHoldBatchStatus) bool {
	switch f.Status {
	case FallbackPayoutHoldBatchStatusProposed:
		switch next {
		case FallbackPayoutHoldBatchStatusRejected, FallbackPayoutHoldBatchStatusWithdrawn:
			return true
		}
		return false
	case FallbackPayoutHoldBatchStatusApproved:
		return next == FallbackPayoutHoldBatchStatusRejected
	case FallbackPayoutHoldBatchStatusRejected:
		switch next {
		case FallbackPayoutHoldBatchStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackPayoutHoldBatch) MoveTo(next FallbackPayoutHoldBatchStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback payout hold batch %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Version += 1
	return nil
}

func (f *FallbackPayoutHoldBatch) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Name)
}

func (f *FallbackPayoutHoldBatch) WeightedLoad() float64 {
	return math.Round(float64(f.Version)*float64(f.Priority)*100) / 100
}

func (f *FallbackPayoutHoldBatch) Copy() *FallbackPayoutHoldBatch {
	return &FallbackPayoutHoldBatch{
		Code:       f.Code,
		Name:       f.Name,
		Summary:    f.Summary,
		Priority:   f.Priority,
		Segment:    f.Segment,
		WindowDays: f.WindowDays,
		Version:    f.Version,
		Budget:     f.Budget,
		Pinned:     f.Pinned,
		StoreID:    f.StoreID,
		Unit:       f.Unit,
		Status:     f.Status,
	}
}

func (f *FallbackPayoutHoldBatch) GroupKey() string {
	return text.Normalize(f.Segment)
}

// NewFallbackPayoutHoldBatch starts a fallback payout hold batch in status proposed.
func NewFallbackPayoutHoldBatch(code string, name string) *FallbackPayoutHoldBatch {
	return &FallbackPayoutHoldBatch{
		Code:       code,
		Name:       name,
		Summary:    "",
		Priority:   0,
		Segment:    "",
		WindowDays: 0,
		Version:    0,
		Budget:     0.0,
		Pinned:     false,
		StoreID:    "",
		Unit:       "",
		Status:     FallbackPayoutHoldBatchStatusProposed,
	}
}

// FallbackPayoutHoldBatchRule is a rule a fallback payout hold batch must pass. Check returns its problems,
// or none.
type FallbackPayoutHoldBatchRule interface {
	Check(item *FallbackPayoutHoldBatch) []string
}

type FallbackPayoutHoldBatchNameLengthRule struct {
	MaxLength int
}

var _ FallbackPayoutHoldBatchRule = (*FallbackPayoutHoldBatchNameLengthRule)(nil)

func (f *FallbackPayoutHoldBatchNameLengthRule) Check(item *FallbackPayoutHoldBatch) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackPayoutHoldBatchRequiredSegmentRule struct {
	Message string
}

var _ FallbackPayoutHoldBatchRule = (*FallbackPayoutHoldBatchRequiredSegmentRule)(nil)

func (f *FallbackPayoutHoldBatchRequiredSegmentRule) Check(item *FallbackPayoutHoldBatch) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackPayoutHoldBatchPinnedGuardRule struct {
	Limit int
}

var _ FallbackPayoutHoldBatchRule = (*FallbackPayoutHoldBatchPinnedGuardRule)(nil)

func (f *FallbackPayoutHoldBatchPinnedGuardRule) Check(item *FallbackPayoutHoldBatch) []string {
	if item.Pinned && item.Priority > f.Limit {
		return []string{fmt.Sprintf("priority %v exceeds %v while pinned", item.Priority, f.Limit)}
	}
	return []string{}
}

type FallbackPayoutHoldBatchCodePrefixRule struct {
	Prefix string
}

var _ FallbackPayoutHoldBatchRule = (*FallbackPayoutHoldBatchCodePrefixRule)(nil)

func (f *FallbackPayoutHoldBatchCodePrefixRule) Check(item *FallbackPayoutHoldBatch) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

// FallbackPayoutHoldBatchValidator runs every rule of a fallback payout hold batch.
type FallbackPayoutHoldBatchValidator struct {
	Rules []FallbackPayoutHoldBatchRule
}

func (f *FallbackPayoutHoldBatchValidator) Validate(item *FallbackPayoutHoldBatch) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FallbackPayoutHoldBatchValidator) RequireValid(item *FallbackPayoutHoldBatch) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackPayoutHoldBatchValidator) ValidateAll(items []*FallbackPayoutHoldBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackPayoutHoldBatchValidator() *FallbackPayoutHoldBatchValidator {
	return &FallbackPayoutHoldBatchValidator{
		Rules: []FallbackPayoutHoldBatchRule{
			&FallbackPayoutHoldBatchNameLengthRule{MaxLength: 1000},
			&FallbackPayoutHoldBatchRequiredSegmentRule{Message: "fallback payout hold batch needs an entry"},
			&FallbackPayoutHoldBatchPinnedGuardRule{Limit: 80},
			&FallbackPayoutHoldBatchCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// FallbackPayoutHoldBatchStore keeps fallback payout hold batches by code.
type FallbackPayoutHoldBatchStore interface {
	Find(code string) (*FallbackPayoutHoldBatch, bool)
	Save(item *FallbackPayoutHoldBatch)
	Remove(code string) bool
	List() []*FallbackPayoutHoldBatch
}

// MemoryFallbackPayoutHoldBatchStore keeps records in memory, in the order they were first saved.
type MemoryFallbackPayoutHoldBatchStore struct {
	Items map[string]*FallbackPayoutHoldBatch
	Order []string
}

var _ FallbackPayoutHoldBatchStore = (*MemoryFallbackPayoutHoldBatchStore)(nil)

func (m *MemoryFallbackPayoutHoldBatchStore) Find(code string) (*FallbackPayoutHoldBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackPayoutHoldBatchStore) Save(item *FallbackPayoutHoldBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackPayoutHoldBatchStore) Remove(code string) bool {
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

func (m *MemoryFallbackPayoutHoldBatchStore) List() []*FallbackPayoutHoldBatch {
	out := []*FallbackPayoutHoldBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackPayoutHoldBatchStore() FallbackPayoutHoldBatchStore {
	return &MemoryFallbackPayoutHoldBatchStore{Items: map[string]*FallbackPayoutHoldBatch{}, Order: []string{}}
}

// CachedFallbackPayoutHoldBatchStore serves reads from a short-lived cache in front of another store.
type CachedFallbackPayoutHoldBatchStore struct {
	Inner  FallbackPayoutHoldBatchStore
	Cache  *cache.TTLCache[*FallbackPayoutHoldBatch]
	Hits   int
	Misses int
}

var _ FallbackPayoutHoldBatchStore = (*CachedFallbackPayoutHoldBatchStore)(nil)

func (c *CachedFallbackPayoutHoldBatchStore) Find(code string) (*FallbackPayoutHoldBatch, bool) {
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

func (c *CachedFallbackPayoutHoldBatchStore) Save(item *FallbackPayoutHoldBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackPayoutHoldBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackPayoutHoldBatchStore) List() []*FallbackPayoutHoldBatch {
	return c.Inner.List()
}

func NewCachedFallbackPayoutHoldBatchStore(inner FallbackPayoutHoldBatchStore, ttl int, clockValue clock.Clock) FallbackPayoutHoldBatchStore {
	return &CachedFallbackPayoutHoldBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackPayoutHoldBatch](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackPayoutHoldBatchQuery selects fallback payout hold batches. Empty fields match all.
type FallbackPayoutHoldBatchQuery struct {
	Segment     string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (f *FallbackPayoutHoldBatchQuery) Matches(item *FallbackPayoutHoldBatch) bool {
	if f.Segment != "" && text.Normalize(item.Segment) != text.Normalize(f.Segment) {
		return false
	}
	if item.Priority < f.MinPriority {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackPayoutHoldBatchQuery) Apply(items []*FallbackPayoutHoldBatch) []*FallbackPayoutHoldBatch {
	matched := collections.Filter(items, func(candidate *FallbackPayoutHoldBatch) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackPayoutHoldBatches(store FallbackPayoutHoldBatchStore, query *FallbackPayoutHoldBatchQuery) []*FallbackPayoutHoldBatch {
	return query.Apply(store.List())
}

func MergeFallbackPayoutHoldBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FallbackPayoutHoldBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ClassifyFallbackPayoutHoldBatch names the band a fallback payout hold batch score falls in.
func ClassifyFallbackPayoutHoldBatch(score float64) string {
	if score < 47.4 {
		return "elevated"
	}
	if score < 81.7 {
		return "medium"
	}
	if score < 88.5 {
		return "low"
	}
	return "minimal"
}

func FallbackPayoutHoldBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
