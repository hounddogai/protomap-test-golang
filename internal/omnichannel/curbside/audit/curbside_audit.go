// Package audit holds the curbside audit records of omnichannel's curbside work, and the rules, stores, and
// calculations around them.
package audit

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CurbsideAuditStatus where a curbside audit is in its life cycle.
type CurbsideAuditStatus string

const (
	CurbsideAuditStatusPlanned    CurbsideAuditStatus = "planned"
	CurbsideAuditStatusScheduled  CurbsideAuditStatus = "scheduled"
	CurbsideAuditStatusInProgress CurbsideAuditStatus = "in_progress"
	CurbsideAuditStatusCompleted  CurbsideAuditStatus = "completed"
	CurbsideAuditStatusCancelled  CurbsideAuditStatus = "cancelled"
)

// CurbsideAudit is a curbside audit. Its code is unique within a tenant.
type CurbsideAudit struct {
	Code            string
	Title           string
	Weight          float64
	ExpiresAt       int
	DurationMinutes int
	Status          CurbsideAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideAudit) IsTerminal() bool {
	switch c.Status {
	case CurbsideAuditStatusCancelled:
		return true
	}
	return false
}

func (c *CurbsideAudit) CanMoveTo(next CurbsideAuditStatus) bool {
	switch c.Status {
	case CurbsideAuditStatusPlanned:
		return next == CurbsideAuditStatusInProgress
	case CurbsideAuditStatusScheduled:
		return next == CurbsideAuditStatusCompleted
	case CurbsideAuditStatusInProgress:
		return next == CurbsideAuditStatusCancelled
	case CurbsideAuditStatusCompleted:
		return next == CurbsideAuditStatusCancelled
	}
	return false
}

func (c *CurbsideAudit) MoveTo(next CurbsideAuditStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside audit %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *CurbsideAudit) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Title)
}

func (c *CurbsideAudit) ProjectedLoad() float64 {
	return math.Round((float64(c.ExpiresAt)+c.Weight)*100) / 100
}

func (c *CurbsideAudit) Copy() *CurbsideAudit {
	return &CurbsideAudit{
		Code:            c.Code,
		Title:           c.Title,
		Weight:          c.Weight,
		ExpiresAt:       c.ExpiresAt,
		DurationMinutes: c.DurationMinutes,
		Status:          c.Status,
	}
}

func (c *CurbsideAudit) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCurbsideAudit starts a curbside audit in status planned.
func NewCurbsideAudit(code string, title string) *CurbsideAudit {
	return &CurbsideAudit{
		Code:            code,
		Title:           title,
		Weight:          0.0,
		ExpiresAt:       0,
		DurationMinutes: 0,
		Status:          CurbsideAuditStatusPlanned,
	}
}

// CurbsideAuditStore keeps curbside audits by code.
type CurbsideAuditStore interface {
	Find(code string) (*CurbsideAudit, bool)
	Save(item *CurbsideAudit)
	Remove(code string) bool
	List() []*CurbsideAudit
}

// MemoryCurbsideAuditStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideAuditStore struct {
	Items map[string]*CurbsideAudit
	Order []string
}

var _ CurbsideAuditStore = (*MemoryCurbsideAuditStore)(nil)

func (m *MemoryCurbsideAuditStore) Find(code string) (*CurbsideAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideAuditStore) Save(item *CurbsideAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideAuditStore) Remove(code string) bool {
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

func (m *MemoryCurbsideAuditStore) List() []*CurbsideAudit {
	out := []*CurbsideAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideAuditStore() CurbsideAuditStore {
	return &MemoryCurbsideAuditStore{Items: map[string]*CurbsideAudit{}, Order: []string{}}
}

// CachedCurbsideAuditStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideAuditStore struct {
	Inner  CurbsideAuditStore
	Cache  *cache.TTLCache[*CurbsideAudit]
	Hits   int
	Misses int
}

var _ CurbsideAuditStore = (*CachedCurbsideAuditStore)(nil)

func (c *CachedCurbsideAuditStore) Find(code string) (*CurbsideAudit, bool) {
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

func (c *CachedCurbsideAuditStore) Save(item *CurbsideAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideAuditStore) List() []*CurbsideAudit {
	return c.Inner.List()
}

func NewCachedCurbsideAuditStore(inner CurbsideAuditStore, ttl int, clockValue clock.Clock) CurbsideAuditStore {
	return &CachedCurbsideAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideAudit](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideAuditQuery selects curbside audits. Empty fields match all.
type CurbsideAuditQuery struct {
	Title              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (c *CurbsideAuditQuery) Matches(item *CurbsideAudit) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.DurationMinutes < c.MinDurationMinutes {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideAuditQuery) Apply(items []*CurbsideAudit) []*CurbsideAudit {
	matched := collections.Filter(items, func(candidate *CurbsideAudit) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideAudits(store CurbsideAuditStore, query *CurbsideAuditQuery) []*CurbsideAudit {
	return query.Apply(store.List())
}

// CurbsideAuditView how screens and exports show a curbside audit.
type CurbsideAuditView struct {
	CodeText        string
	Title           string
	WeightText      string
	ExpiresAtText   string
	DurationMinutes string
	StatusLabel     string
}

func ToCurbsideAuditView(item *CurbsideAudit) *CurbsideAuditView {
	return &CurbsideAuditView{
		CodeText:        text.Truncate(item.Code, 40),
		Title:           item.Title,
		WeightText:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		ExpiresAtText:   strconv.Itoa(item.ExpiresAt),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideAuditViews(items []*CurbsideAudit) []*CurbsideAuditView {
	views := []*CurbsideAuditView{}
	for _, item := range items {
		views = append(views, ToCurbsideAuditView(item))
	}
	return views
}

func SumCurbsideAuditView(view *CurbsideAuditView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedWeight + float64(parsedExpiresAt) + float64(parsedDurationMinutes), nil
}

// ClassifyCurbsideAudit names the band a curbside audit score falls in.
func ClassifyCurbsideAudit(score float64) string {
	if score < 49.4 {
		return "minimal"
	}
	if score < 74.3 {
		return "critical"
	}
	if score < 82.9 {
		return "high"
	}
	if score < 96.9 {
		return "ok"
	}
	return "elevated"
}

func CurbsideAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func CurbsideAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// NormalizeCurbsideAuditCode puts a curbside audit code in its canonical CA- form.
func NormalizeCurbsideAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CA-") {
		return clean
	}
	return fmt.Sprintf("CA-%v", strings.ReplaceAll(clean, " ", "-"))
}
