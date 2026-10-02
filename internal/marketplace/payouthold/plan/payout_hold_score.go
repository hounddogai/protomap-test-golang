package plan

import (
	"fmt"
	"math"
	"slices"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldScoreStatus where a payout hold score is in its life cycle.
type PayoutHoldScoreStatus string

const (
	PayoutHoldScoreStatusPlanned    PayoutHoldScoreStatus = "planned"
	PayoutHoldScoreStatusScheduled  PayoutHoldScoreStatus = "scheduled"
	PayoutHoldScoreStatusInProgress PayoutHoldScoreStatus = "in_progress"
	PayoutHoldScoreStatusCompleted  PayoutHoldScoreStatus = "completed"
	PayoutHoldScoreStatusCancelled  PayoutHoldScoreStatus = "cancelled"
)

// PayoutHoldScore is one payout hold score, with what the planners need to act on it.
type PayoutHoldScore struct {
	Code        string
	Name        string
	Segment     string
	Description string
	Rate        float64
	Region      string
	Label       string
	Pinned      bool
	VendorID    string
	GraceDays   int
	Revision    int
	Status      PayoutHoldScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldScore) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldScoreStatusCancelled:
		return true
	}
	return false
}

func (p *PayoutHoldScore) CanMoveTo(next PayoutHoldScoreStatus) bool {
	switch p.Status {
	case PayoutHoldScoreStatusPlanned:
		return next == PayoutHoldScoreStatusScheduled
	case PayoutHoldScoreStatusScheduled:
		switch next {
		case PayoutHoldScoreStatusCompleted:
			return true
		}
		return false
	case PayoutHoldScoreStatusInProgress:
		switch next {
		case PayoutHoldScoreStatusCancelled:
			return true
		}
		return false
	case PayoutHoldScoreStatusCompleted:
		switch next {
		case PayoutHoldScoreStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldScore) MoveTo(next PayoutHoldScoreStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold score %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PayoutHoldScore) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "payout hold score", p.Code)
}

func (p *PayoutHoldScore) WeightedVolume() float64 {
	return math.Round((p.Rate+float64(p.Revision))*100) / 100
}

func (p *PayoutHoldScore) Copy() *PayoutHoldScore {
	return &PayoutHoldScore{
		Code:        p.Code,
		Name:        p.Name,
		Segment:     p.Segment,
		Description: p.Description,
		Rate:        p.Rate,
		Region:      p.Region,
		Label:       p.Label,
		Pinned:      p.Pinned,
		VendorID:    p.VendorID,
		GraceDays:   p.GraceDays,
		Revision:    p.Revision,
		Status:      p.Status,
	}
}

func (p *PayoutHoldScore) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPayoutHoldScore starts a payout hold score in status planned.
func NewPayoutHoldScore(code string, name string) *PayoutHoldScore {
	return &PayoutHoldScore{
		Code:        code,
		Name:        name,
		Segment:     "",
		Description: "",
		Rate:        0.0,
		Region:      "",
		Label:       "",
		Pinned:      false,
		VendorID:    "",
		GraceDays:   0,
		Revision:    0,
		Status:      PayoutHoldScoreStatusPlanned,
	}
}

// PayoutHoldScoreStore keeps payout hold scores by code.
type PayoutHoldScoreStore interface {
	Find(code string) (*PayoutHoldScore, bool)
	Save(item *PayoutHoldScore)
	Remove(code string) bool
	List() []*PayoutHoldScore
}

// MemoryPayoutHoldScoreStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldScoreStore struct {
	Items map[string]*PayoutHoldScore
	Order []string
}

var _ PayoutHoldScoreStore = (*MemoryPayoutHoldScoreStore)(nil)

func (m *MemoryPayoutHoldScoreStore) Find(code string) (*PayoutHoldScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldScoreStore) Save(item *PayoutHoldScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldScoreStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldScoreStore) List() []*PayoutHoldScore {
	out := []*PayoutHoldScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldScoreStore() PayoutHoldScoreStore {
	return &MemoryPayoutHoldScoreStore{Items: map[string]*PayoutHoldScore{}, Order: []string{}}
}

// CachedPayoutHoldScoreStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldScoreStore struct {
	Inner  PayoutHoldScoreStore
	Cache  *cache.TTLCache[*PayoutHoldScore]
	Hits   int
	Misses int
}

var _ PayoutHoldScoreStore = (*CachedPayoutHoldScoreStore)(nil)

func (c *CachedPayoutHoldScoreStore) Find(code string) (*PayoutHoldScore, bool) {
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

func (c *CachedPayoutHoldScoreStore) Save(item *PayoutHoldScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldScoreStore) List() []*PayoutHoldScore {
	return c.Inner.List()
}

func NewCachedPayoutHoldScoreStore(inner PayoutHoldScoreStore, ttl int, clockValue clock.Clock) PayoutHoldScoreStore {
	return &CachedPayoutHoldScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldScore](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldScoreQuery selects payout hold scores. Empty fields match all.
type PayoutHoldScoreQuery struct {
	Segment  string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (p *PayoutHoldScoreQuery) Matches(item *PayoutHoldScore) bool {
	if p.Segment != "" && text.Normalize(item.Segment) != text.Normalize(p.Segment) {
		return false
	}
	if item.Rate < p.MinRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldScoreQuery) Apply(items []*PayoutHoldScore) []*PayoutHoldScore {
	matched := collections.Filter(items, func(candidate *PayoutHoldScore) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldScores(store PayoutHoldScoreStore, query *PayoutHoldScoreQuery) []*PayoutHoldScore {
	return query.Apply(store.List())
}

// ProbePayoutHoldScore runs the default retry policy against a probe that succeeds late.
func ProbePayoutHoldScore() int {
	policy := retry.DefaultPolicy("payout-hold-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PayoutHoldScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
