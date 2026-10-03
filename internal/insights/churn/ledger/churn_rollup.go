package ledger

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnRollupStatus where a churn rollup is in its life cycle.
type ChurnRollupStatus string

const (
	ChurnRollupStatusOpen     ChurnRollupStatus = "open"
	ChurnRollupStatusInReview ChurnRollupStatus = "in_review"
	ChurnRollupStatusResolved ChurnRollupStatus = "resolved"
	ChurnRollupStatusReopened ChurnRollupStatus = "reopened"
	ChurnRollupStatusArchived ChurnRollupStatus = "archived"
)

// ChurnRollup is one churn rollup, with what the planners need to act on it.
type ChurnRollup struct {
	Code            string
	Name            string
	DurationMinutes int
	Category        string
	ExpiresAt       int
	Status          ChurnRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnRollup) IsTerminal() bool {
	switch c.Status {
	case ChurnRollupStatusArchived:
		return true
	}
	return false
}

func (c *ChurnRollup) CanMoveTo(next ChurnRollupStatus) bool {
	switch c.Status {
	case ChurnRollupStatusOpen:
		return next == ChurnRollupStatusReopened
	case ChurnRollupStatusInReview:
		return next == ChurnRollupStatusResolved
	case ChurnRollupStatusResolved:
		switch next {
		case ChurnRollupStatusReopened:
			return true
		}
		return false
	case ChurnRollupStatusReopened:
		return next == ChurnRollupStatusArchived
	}
	return false
}

func (c *ChurnRollup) MoveTo(next ChurnRollupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn rollup %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *ChurnRollup) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *ChurnRollup) WeightedValue() float64 {
	return math.Round((float64(c.ExpiresAt)+float64(c.DurationMinutes))*100) / 100
}

func (c *ChurnRollup) Copy() *ChurnRollup {
	return &ChurnRollup{
		Code:            c.Code,
		Name:            c.Name,
		DurationMinutes: c.DurationMinutes,
		Category:        c.Category,
		ExpiresAt:       c.ExpiresAt,
		Status:          c.Status,
	}
}

func (c *ChurnRollup) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewChurnRollup starts a churn rollup in status open.
func NewChurnRollup(code string, name string) *ChurnRollup {
	return &ChurnRollup{
		Code:            code,
		Name:            name,
		DurationMinutes: 0,
		Category:        "",
		ExpiresAt:       0,
		Status:          ChurnRollupStatusOpen,
	}
}

// ChurnRollupStore keeps churn rollups by code.
type ChurnRollupStore interface {
	Find(code string) (*ChurnRollup, bool)
	Save(item *ChurnRollup)
	Remove(code string) bool
	List() []*ChurnRollup
}

// MemoryChurnRollupStore keeps records in memory, in the order they were first saved.
type MemoryChurnRollupStore struct {
	Items map[string]*ChurnRollup
	Order []string
}

var _ ChurnRollupStore = (*MemoryChurnRollupStore)(nil)

func (m *MemoryChurnRollupStore) Find(code string) (*ChurnRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnRollupStore) Save(item *ChurnRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnRollupStore) Remove(code string) bool {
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

func (m *MemoryChurnRollupStore) List() []*ChurnRollup {
	out := []*ChurnRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnRollupStore() ChurnRollupStore {
	return &MemoryChurnRollupStore{Items: map[string]*ChurnRollup{}, Order: []string{}}
}

// CachedChurnRollupStore serves reads from a short-lived cache in front of another store.
type CachedChurnRollupStore struct {
	Inner  ChurnRollupStore
	Cache  *cache.TTLCache[*ChurnRollup]
	Hits   int
	Misses int
}

var _ ChurnRollupStore = (*CachedChurnRollupStore)(nil)

func (c *CachedChurnRollupStore) Find(code string) (*ChurnRollup, bool) {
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

func (c *CachedChurnRollupStore) Save(item *ChurnRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnRollupStore) List() []*ChurnRollup {
	return c.Inner.List()
}

func NewCachedChurnRollupStore(inner ChurnRollupStore, ttl int, clockValue clock.Clock) ChurnRollupStore {
	return &CachedChurnRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnRollup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnRollupQuery selects churn rollups. Empty fields match all.
type ChurnRollupQuery struct {
	Category     string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (c *ChurnRollupQuery) Matches(item *ChurnRollup) bool {
	if c.Category != "" && text.Normalize(item.Category) != text.Normalize(c.Category) {
		return false
	}
	if item.ExpiresAt < c.MinExpiresAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnRollupQuery) Apply(items []*ChurnRollup) []*ChurnRollup {
	matched := collections.Filter(items, func(candidate *ChurnRollup) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnRollups(store ChurnRollupStore, query *ChurnRollupQuery) []*ChurnRollup {
	return query.Apply(store.List())
}

// ChurnRollupView how screens and exports show a churn rollup.
type ChurnRollupView struct {
	Code            string
	NameText        string
	DurationMinutes string
	Category        string
	ExpiresAt       string
	StatusLabel     string
}

func ToChurnRollupView(item *ChurnRollup) *ChurnRollupView {
	return &ChurnRollupView{
		Code:            item.Code,
		NameText:        item.Name,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Category:        text.Truncate(item.Category, 40),
		ExpiresAt:       strconv.Itoa(item.ExpiresAt),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToChurnRollupViews(items []*ChurnRollup) []*ChurnRollupView {
	views := []*ChurnRollupView{}
	for _, item := range items {
		views = append(views, ToChurnRollupView(item))
	}
	return views
}

func SumChurnRollupView(view *ChurnRollupView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedDurationMinutes) + float64(parsedExpiresAt), nil
}

// ClassifyChurnRollup names the band a churn rollup score falls in.
func ClassifyChurnRollup(score float64) string {
	if score < 11.0 {
		return "ok"
	}
	if score < 78.1 {
		return "elevated"
	}
	return "minimal"
}

func ChurnRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.7
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeChurnRollup runs the default retry policy against a probe that succeeds late.
func ProbeChurnRollup() int {
	policy := retry.DefaultPolicy("churn-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ChurnRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
