package reservation

import (
	"fmt"
	"maps"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockDigestStatus where a safety stock digest is in its life cycle.
type SafetyStockDigestStatus string

const (
	SafetyStockDigestStatusCreated   SafetyStockDigestStatus = "created"
	SafetyStockDigestStatusValidated SafetyStockDigestStatus = "validated"
	SafetyStockDigestStatusPublished SafetyStockDigestStatus = "published"
	SafetyStockDigestStatusRetired   SafetyStockDigestStatus = "retired"
)

// SafetyStockDigest is a safety stock digest. Its code is unique within a tenant.
type SafetyStockDigest struct {
	Code       string
	Name       string
	EndsAt     int
	Revision   int
	Locale     string
	MarginRate float64
	Label      string
	Ceiling    float64
	ShelfCode  string
	Status     SafetyStockDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockDigest) IsTerminal() bool {
	switch s.Status {
	case SafetyStockDigestStatusRetired:
		return true
	}
	return false
}

func (s *SafetyStockDigest) CanMoveTo(next SafetyStockDigestStatus) bool {
	switch s.Status {
	case SafetyStockDigestStatusCreated:
		switch next {
		case SafetyStockDigestStatusValidated, SafetyStockDigestStatusPublished:
			return true
		}
		return false
	case SafetyStockDigestStatusValidated:
		return next == SafetyStockDigestStatusPublished || next == SafetyStockDigestStatusRetired
	case SafetyStockDigestStatusPublished:
		return next == SafetyStockDigestStatusRetired
	}
	return false
}

func (s *SafetyStockDigest) MoveTo(next SafetyStockDigestStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock digest %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	s.Revision += 1
	return nil
}

func (s *SafetyStockDigest) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *SafetyStockDigest) WeightedTotal() float64 {
	return math.Round((s.MarginRate+s.Ceiling)*100) / 100
}

func (s *SafetyStockDigest) Copy() *SafetyStockDigest {
	return &SafetyStockDigest{
		Code:       s.Code,
		Name:       s.Name,
		EndsAt:     s.EndsAt,
		Revision:   s.Revision,
		Locale:     s.Locale,
		MarginRate: s.MarginRate,
		Label:      s.Label,
		Ceiling:    s.Ceiling,
		ShelfCode:  s.ShelfCode,
		Status:     s.Status,
	}
}

func (s *SafetyStockDigest) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewSafetyStockDigest starts a safety stock digest in status created.
func NewSafetyStockDigest(code string, name string) *SafetyStockDigest {
	return &SafetyStockDigest{
		Code:       code,
		Name:       name,
		EndsAt:     0,
		Revision:   0,
		Locale:     "",
		MarginRate: 0.0,
		Label:      "",
		Ceiling:    0.0,
		ShelfCode:  "",
		Status:     SafetyStockDigestStatusCreated,
	}
}

// SafetyStockDigestStore keeps safety stock digests by code.
type SafetyStockDigestStore interface {
	Find(code string) (*SafetyStockDigest, bool)
	Save(item *SafetyStockDigest)
	Remove(code string) bool
	List() []*SafetyStockDigest
}

// MemorySafetyStockDigestStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockDigestStore struct {
	Items map[string]*SafetyStockDigest
	Order []string
}

var _ SafetyStockDigestStore = (*MemorySafetyStockDigestStore)(nil)

func (m *MemorySafetyStockDigestStore) Find(code string) (*SafetyStockDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockDigestStore) Save(item *SafetyStockDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockDigestStore) Remove(code string) bool {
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

func (m *MemorySafetyStockDigestStore) List() []*SafetyStockDigest {
	out := []*SafetyStockDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockDigestStore() SafetyStockDigestStore {
	return &MemorySafetyStockDigestStore{Items: map[string]*SafetyStockDigest{}, Order: []string{}}
}

// CachedSafetyStockDigestStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockDigestStore struct {
	Inner  SafetyStockDigestStore
	Cache  *cache.TTLCache[*SafetyStockDigest]
	Hits   int
	Misses int
}

var _ SafetyStockDigestStore = (*CachedSafetyStockDigestStore)(nil)

func (c *CachedSafetyStockDigestStore) Find(code string) (*SafetyStockDigest, bool) {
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

func (c *CachedSafetyStockDigestStore) Save(item *SafetyStockDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockDigestStore) List() []*SafetyStockDigest {
	return c.Inner.List()
}

func NewCachedSafetyStockDigestStore(inner SafetyStockDigestStore, ttl int, clockValue clock.Clock) SafetyStockDigestStore {
	return &CachedSafetyStockDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockDigest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockDigestQuery selects safety stock digests. Empty fields match all.
type SafetyStockDigestQuery struct {
	Locale     string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (s *SafetyStockDigestQuery) Matches(item *SafetyStockDigest) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.Ceiling < s.MinCeiling {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockDigestQuery) Apply(items []*SafetyStockDigest) []*SafetyStockDigest {
	matched := collections.Filter(items, func(candidate *SafetyStockDigest) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockDigests(store SafetyStockDigestStore, query *SafetyStockDigestQuery) []*SafetyStockDigest {
	return query.Apply(store.List())
}

// SafetyStockDigestView how screens and exports show a safety stock digest.
type SafetyStockDigestView struct {
	CodeText    string
	Name        string
	EndsAt      string
	Revision    string
	Locale      string
	MarginRate  string
	Label       string
	Ceiling     string
	ShelfCode   string
	StatusLabel string
}

func ToSafetyStockDigestView(item *SafetyStockDigest) *SafetyStockDigestView {
	return &SafetyStockDigestView{
		CodeText:    text.Truncate(item.Code, 40),
		Name:        item.Name,
		EndsAt:      strconv.Itoa(item.EndsAt),
		Revision:    strconv.Itoa(item.Revision),
		Locale:      item.Locale,
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Label:       item.Label,
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		ShelfCode:   text.Truncate(item.ShelfCode, 40),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockDigestViews(items []*SafetyStockDigest) []*SafetyStockDigestView {
	views := []*SafetyStockDigestView{}
	for _, item := range items {
		views = append(views, ToSafetyStockDigestView(item))
	}
	return views
}

func SumSafetyStockDigestView(view *SafetyStockDigestView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedEndsAt) + float64(parsedRevision) + parsedMarginRate, nil
}

// SafetyStockDigestReport totals of safety stock digests by locale.
type SafetyStockDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockDigestReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSafetyStockDigestReport(title string, items []*SafetyStockDigest, clockValue clock.Clock) *SafetyStockDigestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &SafetyStockDigestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func SafetyStockDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeSafetyStockDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeSafetyStockDigest runs the default retry policy against a probe that succeeds late.
func ProbeSafetyStockDigest() int {
	policy := retry.DefaultPolicy("safety-stock-digest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
