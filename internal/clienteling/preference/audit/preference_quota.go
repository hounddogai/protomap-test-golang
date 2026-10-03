package audit

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferenceQuotaStatus where a preference quota is in its life cycle.
type PreferenceQuotaStatus string

const (
	PreferenceQuotaStatusDraft     PreferenceQuotaStatus = "draft"
	PreferenceQuotaStatusPending   PreferenceQuotaStatus = "pending"
	PreferenceQuotaStatusActive    PreferenceQuotaStatus = "active"
	PreferenceQuotaStatusSuspended PreferenceQuotaStatus = "suspended"
	PreferenceQuotaStatusClosed    PreferenceQuotaStatus = "closed"
)

// PreferenceQuota is the record of a preference quota and its current status.
type PreferenceQuota struct {
	Code         string
	Name         string
	ReorderPoint int
	Priority     int
	Rate         float64
	Minimum      float64
	Description  string
	Limit        int
	Status       PreferenceQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceQuota) IsTerminal() bool {
	switch p.Status {
	case PreferenceQuotaStatusClosed:
		return true
	}
	return false
}

func (p *PreferenceQuota) CanMoveTo(next PreferenceQuotaStatus) bool {
	switch p.Status {
	case PreferenceQuotaStatusDraft:
		return next == PreferenceQuotaStatusSuspended
	case PreferenceQuotaStatusPending:
		switch next {
		case PreferenceQuotaStatusSuspended:
			return true
		}
		return false
	case PreferenceQuotaStatusActive:
		return next == PreferenceQuotaStatusSuspended
	case PreferenceQuotaStatusSuspended:
		switch next {
		case PreferenceQuotaStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PreferenceQuota) MoveTo(next PreferenceQuotaStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference quota %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PreferenceQuota) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PreferenceQuota) AdjustedValue() float64 {
	return math.Round((float64(p.Priority)-p.Rate)*100) / 100
}

func (p *PreferenceQuota) Copy() *PreferenceQuota {
	return &PreferenceQuota{
		Code:         p.Code,
		Name:         p.Name,
		ReorderPoint: p.ReorderPoint,
		Priority:     p.Priority,
		Rate:         p.Rate,
		Minimum:      p.Minimum,
		Description:  p.Description,
		Limit:        p.Limit,
		Status:       p.Status,
	}
}

func (p *PreferenceQuota) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPreferenceQuota starts a preference quota in status draft.
func NewPreferenceQuota(code string, name string) *PreferenceQuota {
	return &PreferenceQuota{
		Code:         code,
		Name:         name,
		ReorderPoint: 0,
		Priority:     0,
		Rate:         0.0,
		Minimum:      0.0,
		Description:  "",
		Limit:        0,
		Status:       PreferenceQuotaStatusDraft,
	}
}

// PreferenceQuotaStore keeps preference quotas by code.
type PreferenceQuotaStore interface {
	Find(code string) (*PreferenceQuota, bool)
	Save(item *PreferenceQuota)
	Remove(code string) bool
	List() []*PreferenceQuota
}

// MemoryPreferenceQuotaStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceQuotaStore struct {
	Items map[string]*PreferenceQuota
	Order []string
}

var _ PreferenceQuotaStore = (*MemoryPreferenceQuotaStore)(nil)

func (m *MemoryPreferenceQuotaStore) Find(code string) (*PreferenceQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceQuotaStore) Save(item *PreferenceQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceQuotaStore) Remove(code string) bool {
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

func (m *MemoryPreferenceQuotaStore) List() []*PreferenceQuota {
	out := []*PreferenceQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceQuotaStore() PreferenceQuotaStore {
	return &MemoryPreferenceQuotaStore{Items: map[string]*PreferenceQuota{}, Order: []string{}}
}

// CachedPreferenceQuotaStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceQuotaStore struct {
	Inner  PreferenceQuotaStore
	Cache  *cache.TTLCache[*PreferenceQuota]
	Hits   int
	Misses int
}

var _ PreferenceQuotaStore = (*CachedPreferenceQuotaStore)(nil)

func (c *CachedPreferenceQuotaStore) Find(code string) (*PreferenceQuota, bool) {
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

func (c *CachedPreferenceQuotaStore) Save(item *PreferenceQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceQuotaStore) List() []*PreferenceQuota {
	return c.Inner.List()
}

func NewCachedPreferenceQuotaStore(inner PreferenceQuotaStore, ttl int, clockValue clock.Clock) PreferenceQuotaStore {
	return &CachedPreferenceQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceQuota](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceQuotaQuery selects preference quotas. Empty fields match all.
type PreferenceQuotaQuery struct {
	Name       string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (p *PreferenceQuotaQuery) Matches(item *PreferenceQuota) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Minimum < p.MinMinimum {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceQuotaQuery) Apply(items []*PreferenceQuota) []*PreferenceQuota {
	matched := collections.Filter(items, func(candidate *PreferenceQuota) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceQuotas(store PreferenceQuotaStore, query *PreferenceQuotaQuery) []*PreferenceQuota {
	return query.Apply(store.List())
}

// PreferenceQuotaView how screens and exports show a preference quota.
type PreferenceQuotaView struct {
	CodeText     string
	Name         string
	ReorderPoint string
	Priority     string
	Rate         string
	Minimum      string
	Description  string
	LimitText    string
	StatusLabel  string
}

func ToPreferenceQuotaView(item *PreferenceQuota) *PreferenceQuotaView {
	return &PreferenceQuotaView{
		CodeText:     item.Code,
		Name:         item.Name,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Priority:     strconv.Itoa(item.Priority),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Description:  text.Truncate(item.Description, 64),
		LimitText:    strconv.Itoa(item.Limit),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPreferenceQuotaViews(items []*PreferenceQuota) []*PreferenceQuotaView {
	views := []*PreferenceQuotaView{}
	for _, item := range items {
		views = append(views, ToPreferenceQuotaView(item))
	}
	return views
}

func SumPreferenceQuotaView(view *PreferenceQuotaView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedReorderPoint) + float64(parsedPriority) + parsedRate, nil
}

// ProbePreferenceQuota runs the default retry policy against a probe that succeeds late.
func ProbePreferenceQuota() int {
	policy := retry.DefaultPolicy("preference-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PreferenceQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
