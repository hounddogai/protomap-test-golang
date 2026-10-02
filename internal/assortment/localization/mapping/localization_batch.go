package mapping

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationBatchStatus where a localization batch is in its life cycle.
type LocalizationBatchStatus string

const (
	LocalizationBatchStatusRequested LocalizationBatchStatus = "requested"
	LocalizationBatchStatusGranted   LocalizationBatchStatus = "granted"
	LocalizationBatchStatusRevoked   LocalizationBatchStatus = "revoked"
	LocalizationBatchStatusExpired   LocalizationBatchStatus = "expired"
)

// LocalizationBatch is a localization batch. Its code is unique within a tenant.
type LocalizationBatch struct {
	Code      string
	Label     string
	Name      string
	Timezone  string
	PromoCode string
	Brand     string
	Score     float64
	Status    LocalizationBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationBatch) IsTerminal() bool {
	switch l.Status {
	case LocalizationBatchStatusExpired:
		return true
	}
	return false
}

func (l *LocalizationBatch) CanMoveTo(next LocalizationBatchStatus) bool {
	switch l.Status {
	case LocalizationBatchStatusRequested:
		switch next {
		case LocalizationBatchStatusRevoked:
			return true
		}
		return false
	case LocalizationBatchStatusGranted:
		return next == LocalizationBatchStatusRevoked || next == LocalizationBatchStatusExpired
	case LocalizationBatchStatusRevoked:
		switch next {
		case LocalizationBatchStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *LocalizationBatch) MoveTo(next LocalizationBatchStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization batch %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LocalizationBatch) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Label)
}

func (l *LocalizationBatch) MeasuredValue() float64 {
	return l.Score
}

func (l *LocalizationBatch) Copy() *LocalizationBatch {
	return &LocalizationBatch{
		Code:      l.Code,
		Label:     l.Label,
		Name:      l.Name,
		Timezone:  l.Timezone,
		PromoCode: l.PromoCode,
		Brand:     l.Brand,
		Score:     l.Score,
		Status:    l.Status,
	}
}

func (l *LocalizationBatch) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLocalizationBatch starts a localization batch in status requested.
func NewLocalizationBatch(code string, label string) *LocalizationBatch {
	return &LocalizationBatch{
		Code:      code,
		Label:     label,
		Name:      "",
		Timezone:  "",
		PromoCode: "",
		Brand:     "",
		Score:     0.0,
		Status:    LocalizationBatchStatusRequested,
	}
}

// LocalizationBatchStore keeps localization batches by code.
type LocalizationBatchStore interface {
	Find(code string) (*LocalizationBatch, bool)
	Save(item *LocalizationBatch)
	Remove(code string) bool
	List() []*LocalizationBatch
}

// MemoryLocalizationBatchStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationBatchStore struct {
	Items map[string]*LocalizationBatch
	Order []string
}

var _ LocalizationBatchStore = (*MemoryLocalizationBatchStore)(nil)

func (m *MemoryLocalizationBatchStore) Find(code string) (*LocalizationBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationBatchStore) Save(item *LocalizationBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationBatchStore) Remove(code string) bool {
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

func (m *MemoryLocalizationBatchStore) List() []*LocalizationBatch {
	out := []*LocalizationBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationBatchStore() LocalizationBatchStore {
	return &MemoryLocalizationBatchStore{Items: map[string]*LocalizationBatch{}, Order: []string{}}
}

// CachedLocalizationBatchStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationBatchStore struct {
	Inner  LocalizationBatchStore
	Cache  *cache.TTLCache[*LocalizationBatch]
	Hits   int
	Misses int
}

var _ LocalizationBatchStore = (*CachedLocalizationBatchStore)(nil)

func (c *CachedLocalizationBatchStore) Find(code string) (*LocalizationBatch, bool) {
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

func (c *CachedLocalizationBatchStore) Save(item *LocalizationBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationBatchStore) List() []*LocalizationBatch {
	return c.Inner.List()
}

func NewCachedLocalizationBatchStore(inner LocalizationBatchStore, ttl int, clockValue clock.Clock) LocalizationBatchStore {
	return &CachedLocalizationBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationBatch](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationBatchQuery selects localization batches. Empty fields match all.
type LocalizationBatchQuery struct {
	Label    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (l *LocalizationBatchQuery) Matches(item *LocalizationBatch) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.Score < l.MinScore {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationBatchQuery) Apply(items []*LocalizationBatch) []*LocalizationBatch {
	matched := collections.Filter(items, func(candidate *LocalizationBatch) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationBatches(store LocalizationBatchStore, query *LocalizationBatchQuery) []*LocalizationBatch {
	return query.Apply(store.List())
}

// LocalizationBatchView how screens and exports show a localization batch.
type LocalizationBatchView struct {
	Code        string
	Label       string
	Name        string
	Timezone    string
	PromoCode   string
	Brand       string
	ScoreText   string
	StatusLabel string
}

func ToLocalizationBatchView(item *LocalizationBatch) *LocalizationBatchView {
	return &LocalizationBatchView{
		Code:        text.Truncate(item.Code, 40),
		Label:       item.Label,
		Name:        text.Truncate(item.Name, 64),
		Timezone:    item.Timezone,
		PromoCode:   item.PromoCode,
		Brand:       text.Truncate(item.Brand, 64),
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLocalizationBatchViews(items []*LocalizationBatch) []*LocalizationBatchView {
	views := []*LocalizationBatchView{}
	for _, item := range items {
		views = append(views, ToLocalizationBatchView(item))
	}
	return views
}

func SumLocalizationBatchView(view *LocalizationBatchView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

func LocalizationBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func LocalizationBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
