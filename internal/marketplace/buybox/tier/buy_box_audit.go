package tier

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BuyBoxAuditStatus where a buy box audit is in its life cycle.
type BuyBoxAuditStatus string

const (
	BuyBoxAuditStatusDraft     BuyBoxAuditStatus = "draft"
	BuyBoxAuditStatusPending   BuyBoxAuditStatus = "pending"
	BuyBoxAuditStatusActive    BuyBoxAuditStatus = "active"
	BuyBoxAuditStatusSuspended BuyBoxAuditStatus = "suspended"
	BuyBoxAuditStatusClosed    BuyBoxAuditStatus = "closed"
)

// BuyBoxAudit is a buy box audit. Its code is unique within a tenant.
type BuyBoxAudit struct {
	Code         string
	Name         string
	Source       string
	Checksum     string
	Ceiling      float64
	ContactEmail string
	Locale       string
	Brand        string
	Notes        string
	Minimum      float64
	Status       BuyBoxAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxAudit) IsTerminal() bool {
	switch b.Status {
	case BuyBoxAuditStatusClosed:
		return true
	}
	return false
}

func (b *BuyBoxAudit) CanMoveTo(next BuyBoxAuditStatus) bool {
	switch b.Status {
	case BuyBoxAuditStatusDraft:
		return next == BuyBoxAuditStatusClosed
	case BuyBoxAuditStatusPending:
		return next == BuyBoxAuditStatusClosed
	case BuyBoxAuditStatusActive:
		switch next {
		case BuyBoxAuditStatusSuspended, BuyBoxAuditStatusClosed:
			return true
		}
		return false
	case BuyBoxAuditStatusSuspended:
		switch next {
		case BuyBoxAuditStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (b *BuyBoxAudit) MoveTo(next BuyBoxAuditStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box audit %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BuyBoxAudit) Label() string {
	return fmt.Sprintf("%v %v", "buy box audit", b.Code)
}

func (b *BuyBoxAudit) EffectiveLoad() float64 {
	return math.Round(b.Ceiling*b.Minimum*100) / 100
}

func (b *BuyBoxAudit) Copy() *BuyBoxAudit {
	return &BuyBoxAudit{
		Code:         b.Code,
		Name:         b.Name,
		Source:       b.Source,
		Checksum:     b.Checksum,
		Ceiling:      b.Ceiling,
		ContactEmail: b.ContactEmail,
		Locale:       b.Locale,
		Brand:        b.Brand,
		Notes:        b.Notes,
		Minimum:      b.Minimum,
		Status:       b.Status,
	}
}

func (b *BuyBoxAudit) GroupKey() string {
	return text.Normalize(b.Source)
}

// NewBuyBoxAudit starts a buy box audit in status draft.
func NewBuyBoxAudit(code string, name string) *BuyBoxAudit {
	return &BuyBoxAudit{
		Code:         code,
		Name:         name,
		Source:       "",
		Checksum:     "",
		Ceiling:      0.0,
		ContactEmail: "",
		Locale:       "",
		Brand:        "",
		Notes:        "",
		Minimum:      0.0,
		Status:       BuyBoxAuditStatusDraft,
	}
}

// BuyBoxAuditRule is a rule a buy box audit must pass. Check returns its problems, or none.
type BuyBoxAuditRule interface {
	Check(item *BuyBoxAudit) []string
}

type BuyBoxAuditCodeLengthRule struct {
	MaxLength int
}

var _ BuyBoxAuditRule = (*BuyBoxAuditCodeLengthRule)(nil)

func (b *BuyBoxAuditCodeLengthRule) Check(item *BuyBoxAudit) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxAuditNameLengthRule struct {
	MaxLength int
}

var _ BuyBoxAuditRule = (*BuyBoxAuditNameLengthRule)(nil)

func (b *BuyBoxAuditNameLengthRule) Check(item *BuyBoxAudit) []string {
	size := len(item.Name)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxAuditRequiredChecksumRule struct {
	Message string
}

var _ BuyBoxAuditRule = (*BuyBoxAuditRequiredChecksumRule)(nil)

func (b *BuyBoxAuditRequiredChecksumRule) Check(item *BuyBoxAudit) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxAuditRequiredCodeRule struct {
	Message string
}

var _ BuyBoxAuditRule = (*BuyBoxAuditRequiredCodeRule)(nil)

func (b *BuyBoxAuditRequiredCodeRule) Check(item *BuyBoxAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BuyBoxAuditValidator runs every rule of a buy box audit.
type BuyBoxAuditValidator struct {
	Rules []BuyBoxAuditRule
}

func (b *BuyBoxAuditValidator) Validate(item *BuyBoxAudit) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (b *BuyBoxAuditValidator) RequireValid(item *BuyBoxAudit) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxAuditValidator) ValidateAll(items []*BuyBoxAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxAuditValidator() *BuyBoxAuditValidator {
	return &BuyBoxAuditValidator{
		Rules: []BuyBoxAuditRule{
			&BuyBoxAuditCodeLengthRule{MaxLength: 1000},
			&BuyBoxAuditNameLengthRule{MaxLength: 32},
			&BuyBoxAuditRequiredChecksumRule{Message: "buy box audit needs a value"},
			&BuyBoxAuditRequiredCodeRule{Message: "buy box audit needs a value"},
		},
	}
}

// BuyBoxAuditStore keeps buy box audits by code.
type BuyBoxAuditStore interface {
	Find(code string) (*BuyBoxAudit, bool)
	Save(item *BuyBoxAudit)
	Remove(code string) bool
	List() []*BuyBoxAudit
}

// MemoryBuyBoxAuditStore keeps records in memory, in the order they were first saved.
type MemoryBuyBoxAuditStore struct {
	Items map[string]*BuyBoxAudit
	Order []string
}

var _ BuyBoxAuditStore = (*MemoryBuyBoxAuditStore)(nil)

func (m *MemoryBuyBoxAuditStore) Find(code string) (*BuyBoxAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBuyBoxAuditStore) Save(item *BuyBoxAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBuyBoxAuditStore) Remove(code string) bool {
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

func (m *MemoryBuyBoxAuditStore) List() []*BuyBoxAudit {
	out := []*BuyBoxAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBuyBoxAuditStore() BuyBoxAuditStore {
	return &MemoryBuyBoxAuditStore{Items: map[string]*BuyBoxAudit{}, Order: []string{}}
}

// CachedBuyBoxAuditStore serves reads from a short-lived cache in front of another store.
type CachedBuyBoxAuditStore struct {
	Inner  BuyBoxAuditStore
	Cache  *cache.TTLCache[*BuyBoxAudit]
	Hits   int
	Misses int
}

var _ BuyBoxAuditStore = (*CachedBuyBoxAuditStore)(nil)

func (c *CachedBuyBoxAuditStore) Find(code string) (*BuyBoxAudit, bool) {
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

func (c *CachedBuyBoxAuditStore) Save(item *BuyBoxAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBuyBoxAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBuyBoxAuditStore) List() []*BuyBoxAudit {
	return c.Inner.List()
}

func NewCachedBuyBoxAuditStore(inner BuyBoxAuditStore, ttl int, clockValue clock.Clock) BuyBoxAuditStore {
	return &CachedBuyBoxAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BuyBoxAudit](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BuyBoxAuditQuery selects buy box audits. Empty fields match all.
type BuyBoxAuditQuery struct {
	Source     string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (b *BuyBoxAuditQuery) Matches(item *BuyBoxAudit) bool {
	if b.Source != "" && text.Normalize(item.Source) != text.Normalize(b.Source) {
		return false
	}
	if item.Minimum < b.MinMinimum {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BuyBoxAuditQuery) Apply(items []*BuyBoxAudit) []*BuyBoxAudit {
	matched := collections.Filter(items, func(candidate *BuyBoxAudit) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBuyBoxAudits(store BuyBoxAuditStore, query *BuyBoxAuditQuery) []*BuyBoxAudit {
	return query.Apply(store.List())
}

func BuyBoxAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.6
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func BuyBoxAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func MergeBuyBoxAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
