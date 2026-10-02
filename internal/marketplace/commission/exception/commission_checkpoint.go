package exception

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CommissionCheckpointStatus where a commission checkpoint is in its life cycle.
type CommissionCheckpointStatus string

const (
	CommissionCheckpointStatusOpen     CommissionCheckpointStatus = "open"
	CommissionCheckpointStatusInReview CommissionCheckpointStatus = "in_review"
	CommissionCheckpointStatusResolved CommissionCheckpointStatus = "resolved"
	CommissionCheckpointStatusReopened CommissionCheckpointStatus = "reopened"
	CommissionCheckpointStatusArchived CommissionCheckpointStatus = "archived"
)

// CommissionCheckpoint is one commission checkpoint, with what the planners need to act on it.
type CommissionCheckpoint struct {
	Code        string
	Title       string
	Ratio       float64
	ExternalRef string
	Retries     int
	Maximum     float64
	Discount    float64
	Quantity    int
	Attributes  map[string]string
	Source      string
	Notes       string
	Status      CommissionCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionCheckpoint) IsTerminal() bool {
	switch c.Status {
	case CommissionCheckpointStatusArchived:
		return true
	}
	return false
}

func (c *CommissionCheckpoint) CanMoveTo(next CommissionCheckpointStatus) bool {
	switch c.Status {
	case CommissionCheckpointStatusOpen:
		return next == CommissionCheckpointStatusInReview || next == CommissionCheckpointStatusResolved
	case CommissionCheckpointStatusInReview:
		switch next {
		case CommissionCheckpointStatusArchived:
			return true
		}
		return false
	case CommissionCheckpointStatusResolved:
		return next == CommissionCheckpointStatusArchived
	case CommissionCheckpointStatusReopened:
		switch next {
		case CommissionCheckpointStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionCheckpoint) MoveTo(next CommissionCheckpointStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission checkpoint %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionCheckpoint) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CommissionCheckpoint) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CommissionCheckpoint) NetExposure() float64 {
	return math.Round(float64(c.Quantity)*c.Maximum*100) / 100
}

func (c *CommissionCheckpoint) Copy() *CommissionCheckpoint {
	return &CommissionCheckpoint{
		Code:        c.Code,
		Title:       c.Title,
		Ratio:       c.Ratio,
		ExternalRef: c.ExternalRef,
		Retries:     c.Retries,
		Maximum:     c.Maximum,
		Discount:    c.Discount,
		Quantity:    c.Quantity,
		Attributes:  c.Attributes,
		Source:      c.Source,
		Notes:       c.Notes,
		Status:      c.Status,
	}
}

func (c *CommissionCheckpoint) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewCommissionCheckpoint starts a commission checkpoint in status open.
func NewCommissionCheckpoint(code string, title string) *CommissionCheckpoint {
	return &CommissionCheckpoint{
		Code:        code,
		Title:       title,
		Ratio:       0.0,
		ExternalRef: "",
		Retries:     0,
		Maximum:     0.0,
		Discount:    0.0,
		Quantity:    0,
		Attributes:  map[string]string{},
		Source:      "",
		Notes:       "",
		Status:      CommissionCheckpointStatusOpen,
	}
}

// CommissionCheckpointStore keeps commission checkpoints by code.
type CommissionCheckpointStore interface {
	Find(code string) (*CommissionCheckpoint, bool)
	Save(item *CommissionCheckpoint)
	Remove(code string) bool
	List() []*CommissionCheckpoint
}

// MemoryCommissionCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryCommissionCheckpointStore struct {
	Items map[string]*CommissionCheckpoint
	Order []string
}

var _ CommissionCheckpointStore = (*MemoryCommissionCheckpointStore)(nil)

func (m *MemoryCommissionCheckpointStore) Find(code string) (*CommissionCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionCheckpointStore) Save(item *CommissionCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionCheckpointStore) Remove(code string) bool {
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

func (m *MemoryCommissionCheckpointStore) List() []*CommissionCheckpoint {
	out := []*CommissionCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionCheckpointStore() CommissionCheckpointStore {
	return &MemoryCommissionCheckpointStore{Items: map[string]*CommissionCheckpoint{}, Order: []string{}}
}

// CachedCommissionCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedCommissionCheckpointStore struct {
	Inner  CommissionCheckpointStore
	Cache  *cache.TTLCache[*CommissionCheckpoint]
	Hits   int
	Misses int
}

var _ CommissionCheckpointStore = (*CachedCommissionCheckpointStore)(nil)

func (c *CachedCommissionCheckpointStore) Find(code string) (*CommissionCheckpoint, bool) {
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

func (c *CachedCommissionCheckpointStore) Save(item *CommissionCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionCheckpointStore) List() []*CommissionCheckpoint {
	return c.Inner.List()
}

func NewCachedCommissionCheckpointStore(inner CommissionCheckpointStore, ttl int, clockValue clock.Clock) CommissionCheckpointStore {
	return &CachedCommissionCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionCheckpoint](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionCheckpointQuery selects commission checkpoints. Empty fields match all.
type CommissionCheckpointQuery struct {
	Source   string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (c *CommissionCheckpointQuery) Matches(item *CommissionCheckpoint) bool {
	if c.Source != "" && text.Normalize(item.Source) != text.Normalize(c.Source) {
		return false
	}
	if item.Ratio < c.MinRatio {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionCheckpointQuery) Apply(items []*CommissionCheckpoint) []*CommissionCheckpoint {
	matched := collections.Filter(items, func(candidate *CommissionCheckpoint) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionCheckpoints(store CommissionCheckpointStore, query *CommissionCheckpointQuery) []*CommissionCheckpoint {
	return query.Apply(store.List())
}

// CommissionCheckpointView how screens and exports show a commission checkpoint.
type CommissionCheckpointView struct {
	Code        string
	TitleText   string
	RatioText   string
	ExternalRef string
	RetriesText string
	MaximumText string
	Discount    string
	Quantity    string
	Source      string
	Notes       string
	StatusLabel string
}

func ToCommissionCheckpointView(item *CommissionCheckpoint) *CommissionCheckpointView {
	return &CommissionCheckpointView{
		Code:        item.Code,
		TitleText:   item.Title,
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		ExternalRef: text.Truncate(item.ExternalRef, 80),
		RetriesText: strconv.Itoa(item.Retries),
		MaximumText: strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Quantity:    strconv.Itoa(item.Quantity),
		Source:      item.Source,
		Notes:       text.Truncate(item.Notes, 80),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionCheckpointViews(items []*CommissionCheckpoint) []*CommissionCheckpointView {
	views := []*CommissionCheckpointView{}
	for _, item := range items {
		views = append(views, ToCommissionCheckpointView(item))
	}
	return views
}

func SumCommissionCheckpointView(view *CommissionCheckpointView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedRatio + float64(parsedRetries) + parsedMaximum, nil
}

// ClassifyCommissionCheckpoint names the band a commission checkpoint score falls in.
func ClassifyCommissionCheckpoint(score float64) string {
	if score < 12.9 {
		return "elevated"
	}
	if score < 14.0 {
		return "low"
	}
	if score < 38.5 {
		return "critical"
	}
	return "high"
}

func CommissionCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func CommissionCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
