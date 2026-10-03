package audit

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedHandoffDraftStatus where a batched handoff draft is in its life cycle.
type BatchedHandoffDraftStatus string

const (
	BatchedHandoffDraftStatusProposed  BatchedHandoffDraftStatus = "proposed"
	BatchedHandoffDraftStatusApproved  BatchedHandoffDraftStatus = "approved"
	BatchedHandoffDraftStatusRejected  BatchedHandoffDraftStatus = "rejected"
	BatchedHandoffDraftStatusWithdrawn BatchedHandoffDraftStatus = "withdrawn"
)

// BatchedHandoffDraft is the record of a batched handoff draft and its current status.
type BatchedHandoffDraft struct {
	Code      string
	Label     string
	Pinned    bool
	Reviewer  string
	SKU       string
	Attempts  int
	GraceDays int
	Archived  bool
	Title     string
	Status    BatchedHandoffDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedHandoffDraft) IsTerminal() bool {
	switch b.Status {
	case BatchedHandoffDraftStatusWithdrawn:
		return true
	}
	return false
}

func (b *BatchedHandoffDraft) CanMoveTo(next BatchedHandoffDraftStatus) bool {
	switch b.Status {
	case BatchedHandoffDraftStatusProposed:
		switch next {
		case BatchedHandoffDraftStatusApproved, BatchedHandoffDraftStatusRejected:
			return true
		}
		return false
	case BatchedHandoffDraftStatusApproved:
		return next == BatchedHandoffDraftStatusWithdrawn
	case BatchedHandoffDraftStatusRejected:
		return next == BatchedHandoffDraftStatusWithdrawn
	}
	return false
}

func (b *BatchedHandoffDraft) MoveTo(next BatchedHandoffDraftStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched handoff draft %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedHandoffDraft) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "batched handoff draft", b.Code)
}

func (b *BatchedHandoffDraft) AdjustedLoad() float64 {
	return math.Round(float64(b.GraceDays)*float64(b.Attempts)*100) / 100
}

func (b *BatchedHandoffDraft) Copy() *BatchedHandoffDraft {
	return &BatchedHandoffDraft{
		Code:      b.Code,
		Label:     b.Label,
		Pinned:    b.Pinned,
		Reviewer:  b.Reviewer,
		SKU:       b.SKU,
		Attempts:  b.Attempts,
		GraceDays: b.GraceDays,
		Archived:  b.Archived,
		Title:     b.Title,
		Status:    b.Status,
	}
}

func (b *BatchedHandoffDraft) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBatchedHandoffDraft starts a batched handoff draft in status proposed.
func NewBatchedHandoffDraft(code string, label string) *BatchedHandoffDraft {
	return &BatchedHandoffDraft{
		Code:      code,
		Label:     label,
		Pinned:    false,
		Reviewer:  "",
		SKU:       "",
		Attempts:  0,
		GraceDays: 0,
		Archived:  false,
		Title:     "",
		Status:    BatchedHandoffDraftStatusProposed,
	}
}

// BatchedHandoffDraftStore keeps batched handoff drafts by code.
type BatchedHandoffDraftStore interface {
	Find(code string) (*BatchedHandoffDraft, bool)
	Save(item *BatchedHandoffDraft)
	Remove(code string) bool
	List() []*BatchedHandoffDraft
}

// MemoryBatchedHandoffDraftStore keeps records in memory, in the order they were first saved.
type MemoryBatchedHandoffDraftStore struct {
	Items map[string]*BatchedHandoffDraft
	Order []string
}

var _ BatchedHandoffDraftStore = (*MemoryBatchedHandoffDraftStore)(nil)

func (m *MemoryBatchedHandoffDraftStore) Find(code string) (*BatchedHandoffDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedHandoffDraftStore) Save(item *BatchedHandoffDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedHandoffDraftStore) Remove(code string) bool {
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

func (m *MemoryBatchedHandoffDraftStore) List() []*BatchedHandoffDraft {
	out := []*BatchedHandoffDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedHandoffDraftStore() BatchedHandoffDraftStore {
	return &MemoryBatchedHandoffDraftStore{Items: map[string]*BatchedHandoffDraft{}, Order: []string{}}
}

// CachedBatchedHandoffDraftStore serves reads from a short-lived cache in front of another store.
type CachedBatchedHandoffDraftStore struct {
	Inner  BatchedHandoffDraftStore
	Cache  *cache.TTLCache[*BatchedHandoffDraft]
	Hits   int
	Misses int
}

var _ BatchedHandoffDraftStore = (*CachedBatchedHandoffDraftStore)(nil)

func (c *CachedBatchedHandoffDraftStore) Find(code string) (*BatchedHandoffDraft, bool) {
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

func (c *CachedBatchedHandoffDraftStore) Save(item *BatchedHandoffDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedHandoffDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedHandoffDraftStore) List() []*BatchedHandoffDraft {
	return c.Inner.List()
}

func NewCachedBatchedHandoffDraftStore(inner BatchedHandoffDraftStore, ttl int, clockValue clock.Clock) BatchedHandoffDraftStore {
	return &CachedBatchedHandoffDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedHandoffDraft](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedHandoffDraftQuery selects batched handoff drafts. Empty fields match all.
type BatchedHandoffDraftQuery struct {
	Label        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (b *BatchedHandoffDraftQuery) Matches(item *BatchedHandoffDraft) bool {
	if b.Label != "" && text.Normalize(item.Label) != text.Normalize(b.Label) {
		return false
	}
	if item.GraceDays < b.MinGraceDays {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedHandoffDraftQuery) Apply(items []*BatchedHandoffDraft) []*BatchedHandoffDraft {
	matched := collections.Filter(items, func(candidate *BatchedHandoffDraft) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedHandoffDrafts(store BatchedHandoffDraftStore, query *BatchedHandoffDraftQuery) []*BatchedHandoffDraft {
	return query.Apply(store.List())
}

// ProbeBatchedHandoffDraft runs the default retry policy against a probe that succeeds late.
func ProbeBatchedHandoffDraft() int {
	policy := retry.DefaultPolicy("batched-handoff-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func BatchedHandoffDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func BatchedHandoffDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// NormalizeBatchedHandoffDraftCode puts a batched handoff draft code in its canonical BHD- form.
func NormalizeBatchedHandoffDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BHD-") {
		return clean
	}
	return fmt.Sprintf("BHD-%v", strings.ReplaceAll(clean, " ", "-"))
}
