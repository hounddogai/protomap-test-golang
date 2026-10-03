package draft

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

// PendingListingAuditStatus where a pending listing audit is in its life cycle.
type PendingListingAuditStatus string

const (
	PendingListingAuditStatusPlanned    PendingListingAuditStatus = "planned"
	PendingListingAuditStatusScheduled  PendingListingAuditStatus = "scheduled"
	PendingListingAuditStatusInProgress PendingListingAuditStatus = "in_progress"
	PendingListingAuditStatusCompleted  PendingListingAuditStatus = "completed"
	PendingListingAuditStatusCancelled  PendingListingAuditStatus = "cancelled"
)

// PendingListingAudit is the record of a pending listing audit and its current status.
type PendingListingAudit struct {
	Code     string
	Label    string
	Cost     float64
	Discount float64
	Minimum  float64
	Status   PendingListingAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingListingAudit) IsTerminal() bool {
	switch p.Status {
	case PendingListingAuditStatusCancelled:
		return true
	}
	return false
}

func (p *PendingListingAudit) CanMoveTo(next PendingListingAuditStatus) bool {
	switch p.Status {
	case PendingListingAuditStatusPlanned:
		return next == PendingListingAuditStatusScheduled
	case PendingListingAuditStatusScheduled:
		switch next {
		case PendingListingAuditStatusInProgress, PendingListingAuditStatusCompleted:
			return true
		}
		return false
	case PendingListingAuditStatusInProgress:
		return next == PendingListingAuditStatusCancelled
	case PendingListingAuditStatusCompleted:
		return next == PendingListingAuditStatusCancelled
	}
	return false
}

func (p *PendingListingAudit) MoveTo(next PendingListingAuditStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending listing audit %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingListingAudit) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PendingListingAudit) NetExposure() float64 {
	return math.Round((p.Minimum-p.Cost)*100) / 100
}

func (p *PendingListingAudit) Copy() *PendingListingAudit {
	return &PendingListingAudit{
		Code:     p.Code,
		Label:    p.Label,
		Cost:     p.Cost,
		Discount: p.Discount,
		Minimum:  p.Minimum,
		Status:   p.Status,
	}
}

func (p *PendingListingAudit) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPendingListingAudit starts a pending listing audit in status planned.
func NewPendingListingAudit(code string, label string) *PendingListingAudit {
	return &PendingListingAudit{
		Code:     code,
		Label:    label,
		Cost:     0.0,
		Discount: 0.0,
		Minimum:  0.0,
		Status:   PendingListingAuditStatusPlanned,
	}
}

// PendingListingAuditStore keeps pending listing audits by code.
type PendingListingAuditStore interface {
	Find(code string) (*PendingListingAudit, bool)
	Save(item *PendingListingAudit)
	Remove(code string) bool
	List() []*PendingListingAudit
}

// MemoryPendingListingAuditStore keeps records in memory, in the order they were first saved.
type MemoryPendingListingAuditStore struct {
	Items map[string]*PendingListingAudit
	Order []string
}

var _ PendingListingAuditStore = (*MemoryPendingListingAuditStore)(nil)

func (m *MemoryPendingListingAuditStore) Find(code string) (*PendingListingAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingListingAuditStore) Save(item *PendingListingAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingListingAuditStore) Remove(code string) bool {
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

func (m *MemoryPendingListingAuditStore) List() []*PendingListingAudit {
	out := []*PendingListingAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingListingAuditStore() PendingListingAuditStore {
	return &MemoryPendingListingAuditStore{Items: map[string]*PendingListingAudit{}, Order: []string{}}
}

// CachedPendingListingAuditStore serves reads from a short-lived cache in front of another store.
type CachedPendingListingAuditStore struct {
	Inner  PendingListingAuditStore
	Cache  *cache.TTLCache[*PendingListingAudit]
	Hits   int
	Misses int
}

var _ PendingListingAuditStore = (*CachedPendingListingAuditStore)(nil)

func (c *CachedPendingListingAuditStore) Find(code string) (*PendingListingAudit, bool) {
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

func (c *CachedPendingListingAuditStore) Save(item *PendingListingAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingListingAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingListingAuditStore) List() []*PendingListingAudit {
	return c.Inner.List()
}

func NewCachedPendingListingAuditStore(inner PendingListingAuditStore, ttl int, clockValue clock.Clock) PendingListingAuditStore {
	return &CachedPendingListingAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingListingAudit](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingListingAuditQuery selects pending listing audits. Empty fields match all.
type PendingListingAuditQuery struct {
	Label       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (p *PendingListingAuditQuery) Matches(item *PendingListingAudit) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Discount < p.MinDiscount {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingListingAuditQuery) Apply(items []*PendingListingAudit) []*PendingListingAudit {
	matched := collections.Filter(items, func(candidate *PendingListingAudit) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingListingAudits(store PendingListingAuditStore, query *PendingListingAuditQuery) []*PendingListingAudit {
	return query.Apply(store.List())
}

// PendingListingAuditView how screens and exports show a pending listing audit.
type PendingListingAuditView struct {
	CodeText    string
	Label       string
	Cost        string
	Discount    string
	Minimum     string
	StatusLabel string
}

func ToPendingListingAuditView(item *PendingListingAudit) *PendingListingAuditView {
	return &PendingListingAuditView{
		CodeText:    item.Code,
		Label:       text.Truncate(item.Label, 120),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPendingListingAuditViews(items []*PendingListingAudit) []*PendingListingAuditView {
	views := []*PendingListingAuditView{}
	for _, item := range items {
		views = append(views, ToPendingListingAuditView(item))
	}
	return views
}

func SumPendingListingAuditView(view *PendingListingAuditView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedCost + parsedDiscount + parsedMinimum, nil
}

func PendingListingAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func PendingListingAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.34
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizePendingListingAuditCode puts a pending listing audit code in its canonical PLA- form.
func NormalizePendingListingAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PLA-") {
		return clean
	}
	return fmt.Sprintf("PLA-%v", strings.ReplaceAll(clean, " ", "-"))
}
