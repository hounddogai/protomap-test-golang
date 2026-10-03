// Package notice holds the scorecard notice records of vendorhub's scorecard work, and the rules, stores, and
// calculations around them.
package notice

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScorecardNoticeStatus where a scorecard notice is in its life cycle.
type ScorecardNoticeStatus string

const (
	ScorecardNoticeStatusRequested ScorecardNoticeStatus = "requested"
	ScorecardNoticeStatusGranted   ScorecardNoticeStatus = "granted"
	ScorecardNoticeStatusRevoked   ScorecardNoticeStatus = "revoked"
	ScorecardNoticeStatusExpired   ScorecardNoticeStatus = "expired"
)

// ScorecardNotice is a scorecard notice as the scorecard team keeps it.
type ScorecardNotice struct {
	Code     string
	Label    string
	Priority int
	Currency string
	VendorID string
	Status   ScorecardNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardNotice) IsTerminal() bool {
	switch s.Status {
	case ScorecardNoticeStatusExpired:
		return true
	}
	return false
}

func (s *ScorecardNotice) CanMoveTo(next ScorecardNoticeStatus) bool {
	switch s.Status {
	case ScorecardNoticeStatusRequested:
		switch next {
		case ScorecardNoticeStatusRevoked:
			return true
		}
		return false
	case ScorecardNoticeStatusGranted:
		return next == ScorecardNoticeStatusRevoked || next == ScorecardNoticeStatusExpired
	case ScorecardNoticeStatusRevoked:
		return next == ScorecardNoticeStatusExpired
	}
	return false
}

func (s *ScorecardNotice) MoveTo(next ScorecardNoticeStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard notice %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardNotice) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "scorecard notice", s.Code)
}

func (s *ScorecardNotice) MeasuredValue() float64 {
	return float64(s.Priority)
}

func (s *ScorecardNotice) Copy() *ScorecardNotice {
	return &ScorecardNotice{
		Code:     s.Code,
		Label:    s.Label,
		Priority: s.Priority,
		Currency: s.Currency,
		VendorID: s.VendorID,
		Status:   s.Status,
	}
}

func (s *ScorecardNotice) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScorecardNotice starts a scorecard notice in status requested.
func NewScorecardNotice(code string, label string) *ScorecardNotice {
	return &ScorecardNotice{
		Code:     code,
		Label:    label,
		Priority: 0,
		Currency: "",
		VendorID: "",
		Status:   ScorecardNoticeStatusRequested,
	}
}

// ScorecardNoticeStore keeps scorecard notices by code.
type ScorecardNoticeStore interface {
	Find(code string) (*ScorecardNotice, bool)
	Save(item *ScorecardNotice)
	Remove(code string) bool
	List() []*ScorecardNotice
}

// MemoryScorecardNoticeStore keeps records in memory, in the order they were first saved.
type MemoryScorecardNoticeStore struct {
	Items map[string]*ScorecardNotice
	Order []string
}

var _ ScorecardNoticeStore = (*MemoryScorecardNoticeStore)(nil)

func (m *MemoryScorecardNoticeStore) Find(code string) (*ScorecardNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardNoticeStore) Save(item *ScorecardNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardNoticeStore) Remove(code string) bool {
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

func (m *MemoryScorecardNoticeStore) List() []*ScorecardNotice {
	out := []*ScorecardNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardNoticeStore() ScorecardNoticeStore {
	return &MemoryScorecardNoticeStore{Items: map[string]*ScorecardNotice{}, Order: []string{}}
}

// CachedScorecardNoticeStore serves reads from a short-lived cache in front of another store.
type CachedScorecardNoticeStore struct {
	Inner  ScorecardNoticeStore
	Cache  *cache.TTLCache[*ScorecardNotice]
	Hits   int
	Misses int
}

var _ ScorecardNoticeStore = (*CachedScorecardNoticeStore)(nil)

func (c *CachedScorecardNoticeStore) Find(code string) (*ScorecardNotice, bool) {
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

func (c *CachedScorecardNoticeStore) Save(item *ScorecardNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardNoticeStore) List() []*ScorecardNotice {
	return c.Inner.List()
}

func NewCachedScorecardNoticeStore(inner ScorecardNoticeStore, ttl int, clockValue clock.Clock) ScorecardNoticeStore {
	return &CachedScorecardNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardNotice](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardNoticeQuery selects scorecard notices. Empty fields match all.
type ScorecardNoticeQuery struct {
	Label       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (s *ScorecardNoticeQuery) Matches(item *ScorecardNotice) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Priority < s.MinPriority {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardNoticeQuery) Apply(items []*ScorecardNotice) []*ScorecardNotice {
	matched := collections.Filter(items, func(candidate *ScorecardNotice) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardNotices(store ScorecardNoticeStore, query *ScorecardNoticeQuery) []*ScorecardNotice {
	return query.Apply(store.List())
}

// ScorecardNoticeView how screens and exports show a scorecard notice.
type ScorecardNoticeView struct {
	CodeText     string
	LabelText    string
	PriorityText string
	CurrencyText string
	VendorID     string
	StatusLabel  string
}

func ToScorecardNoticeView(item *ScorecardNotice) *ScorecardNoticeView {
	return &ScorecardNoticeView{
		CodeText:     text.Truncate(item.Code, 120),
		LabelText:    text.Truncate(item.Label, 80),
		PriorityText: strconv.Itoa(item.Priority),
		CurrencyText: text.Truncate(item.Currency, 64),
		VendorID:     item.VendorID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardNoticeViews(items []*ScorecardNotice) []*ScorecardNoticeView {
	views := []*ScorecardNoticeView{}
	for _, item := range items {
		views = append(views, ToScorecardNoticeView(item))
	}
	return views
}

func SumScorecardNoticeView(view *ScorecardNoticeView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedPriority), nil
}

// ScorecardNoticeBudgetFit counts how many amounts fit in a budget of 50845.0, in order.
func ScorecardNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 50845.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ScorecardNoticeSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// NormalizeScorecardNoticeCode puts a scorecard notice code in its canonical SN- form.
func NormalizeScorecardNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SN-") {
		return clean
	}
	return fmt.Sprintf("SN-%v", strings.ReplaceAll(clean, " ", "-"))
}
