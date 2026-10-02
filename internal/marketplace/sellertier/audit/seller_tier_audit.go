// Package audit holds the seller tier audit records of marketplace's seller tier work, and the rules, stores,
// and calculations around them.
package audit

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierAuditStatus where a seller tier audit is in its life cycle.
type SellerTierAuditStatus string

const (
	SellerTierAuditStatusOpen     SellerTierAuditStatus = "open"
	SellerTierAuditStatusInReview SellerTierAuditStatus = "in_review"
	SellerTierAuditStatusResolved SellerTierAuditStatus = "resolved"
	SellerTierAuditStatusReopened SellerTierAuditStatus = "reopened"
	SellerTierAuditStatusArchived SellerTierAuditStatus = "archived"
)

// SellerTierAudit is one seller tier audit, with what the planners need to act on it.
type SellerTierAudit struct {
	Code      string
	Name      string
	Region    string
	Sequence  int
	Threshold float64
	Category  string
	ExpiresAt int
	Retries   int
	Currency  string
	Status    SellerTierAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierAudit) IsTerminal() bool {
	switch s.Status {
	case SellerTierAuditStatusArchived:
		return true
	}
	return false
}

func (s *SellerTierAudit) CanMoveTo(next SellerTierAuditStatus) bool {
	switch s.Status {
	case SellerTierAuditStatusOpen:
		return next == SellerTierAuditStatusResolved || next == SellerTierAuditStatusReopened
	case SellerTierAuditStatusInReview:
		switch next {
		case SellerTierAuditStatusResolved:
			return true
		}
		return false
	case SellerTierAuditStatusResolved:
		switch next {
		case SellerTierAuditStatusReopened, SellerTierAuditStatusArchived:
			return true
		}
		return false
	case SellerTierAuditStatusReopened:
		return next == SellerTierAuditStatusArchived
	}
	return false
}

func (s *SellerTierAudit) MoveTo(next SellerTierAuditStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier audit %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *SellerTierAudit) Label() string {
	return fmt.Sprintf("%v %v", "seller tier audit", s.Code)
}

func (s *SellerTierAudit) AdjustedTotal() float64 {
	return math.Round(s.Threshold*float64(s.ExpiresAt)*100) / 100
}

func (s *SellerTierAudit) Copy() *SellerTierAudit {
	return &SellerTierAudit{
		Code:      s.Code,
		Name:      s.Name,
		Region:    s.Region,
		Sequence:  s.Sequence,
		Threshold: s.Threshold,
		Category:  s.Category,
		ExpiresAt: s.ExpiresAt,
		Retries:   s.Retries,
		Currency:  s.Currency,
		Status:    s.Status,
	}
}

func (s *SellerTierAudit) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewSellerTierAudit starts a seller tier audit in status open.
func NewSellerTierAudit(code string, name string) *SellerTierAudit {
	return &SellerTierAudit{
		Code:      code,
		Name:      name,
		Region:    "",
		Sequence:  0,
		Threshold: 0.0,
		Category:  "",
		ExpiresAt: 0,
		Retries:   0,
		Currency:  "",
		Status:    SellerTierAuditStatusOpen,
	}
}

// SellerTierAuditRule is a rule a seller tier audit must pass. Check returns its problems, or none.
type SellerTierAuditRule interface {
	Check(item *SellerTierAudit) []string
}

type SellerTierAuditExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ SellerTierAuditRule = (*SellerTierAuditExpiresAtRangeRule)(nil)

func (s *SellerTierAuditExpiresAtRangeRule) Check(item *SellerTierAudit) []string {
	value := item.ExpiresAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SellerTierAuditRequiredRegionRule struct {
	Message string
}

var _ SellerTierAuditRule = (*SellerTierAuditRequiredRegionRule)(nil)

func (s *SellerTierAuditRequiredRegionRule) Check(item *SellerTierAudit) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierAuditRetriesRangeRule struct {
	Min int
	Max int
}

var _ SellerTierAuditRule = (*SellerTierAuditRetriesRangeRule)(nil)

func (s *SellerTierAuditRetriesRangeRule) Check(item *SellerTierAudit) []string {
	value := item.Retries
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SellerTierAuditThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ SellerTierAuditRule = (*SellerTierAuditThresholdRangeRule)(nil)

func (s *SellerTierAuditThresholdRangeRule) Check(item *SellerTierAudit) []string {
	value := item.Threshold
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SellerTierAuditCodeLengthRule struct {
	MaxLength int
}

var _ SellerTierAuditRule = (*SellerTierAuditCodeLengthRule)(nil)

func (s *SellerTierAuditCodeLengthRule) Check(item *SellerTierAudit) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierAuditRequiredNameRule struct {
	Message string
}

var _ SellerTierAuditRule = (*SellerTierAuditRequiredNameRule)(nil)

func (s *SellerTierAuditRequiredNameRule) Check(item *SellerTierAudit) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SellerTierAuditValidator runs every rule of a seller tier audit.
type SellerTierAuditValidator struct {
	Rules []SellerTierAuditRule
}

func (s *SellerTierAuditValidator) Validate(item *SellerTierAudit) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SellerTierAuditValidator) RequireValid(item *SellerTierAudit) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierAuditValidator) ValidateAll(items []*SellerTierAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierAuditValidator() *SellerTierAuditValidator {
	return &SellerTierAuditValidator{
		Rules: []SellerTierAuditRule{
			&SellerTierAuditExpiresAtRangeRule{Min: 255, Max: 86400},
			&SellerTierAuditRequiredRegionRule{Message: "seller tier audit needs this field"},
			&SellerTierAuditRetriesRangeRule{Min: 64, Max: 120},
			&SellerTierAuditThresholdRangeRule{Min: 6.5, Max: 2118.0},
			&SellerTierAuditCodeLengthRule{MaxLength: 1000},
			&SellerTierAuditRequiredNameRule{Message: "seller tier audit needs a value"},
		},
	}
}

// SellerTierAuditStore keeps seller tier audits by code.
type SellerTierAuditStore interface {
	Find(code string) (*SellerTierAudit, bool)
	Save(item *SellerTierAudit)
	Remove(code string) bool
	List() []*SellerTierAudit
}

// MemorySellerTierAuditStore keeps records in memory, in the order they were first saved.
type MemorySellerTierAuditStore struct {
	Items map[string]*SellerTierAudit
	Order []string
}

var _ SellerTierAuditStore = (*MemorySellerTierAuditStore)(nil)

func (m *MemorySellerTierAuditStore) Find(code string) (*SellerTierAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierAuditStore) Save(item *SellerTierAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierAuditStore) Remove(code string) bool {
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

func (m *MemorySellerTierAuditStore) List() []*SellerTierAudit {
	out := []*SellerTierAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierAuditStore() SellerTierAuditStore {
	return &MemorySellerTierAuditStore{Items: map[string]*SellerTierAudit{}, Order: []string{}}
}

// CachedSellerTierAuditStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierAuditStore struct {
	Inner  SellerTierAuditStore
	Cache  *cache.TTLCache[*SellerTierAudit]
	Hits   int
	Misses int
}

var _ SellerTierAuditStore = (*CachedSellerTierAuditStore)(nil)

func (c *CachedSellerTierAuditStore) Find(code string) (*SellerTierAudit, bool) {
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

func (c *CachedSellerTierAuditStore) Save(item *SellerTierAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierAuditStore) List() []*SellerTierAudit {
	return c.Inner.List()
}

func NewCachedSellerTierAuditStore(inner SellerTierAuditStore, ttl int, clockValue clock.Clock) SellerTierAuditStore {
	return &CachedSellerTierAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierAudit](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierAuditQuery selects seller tier audits. Empty fields match all.
type SellerTierAuditQuery struct {
	Region       string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (s *SellerTierAuditQuery) Matches(item *SellerTierAudit) bool {
	if s.Region != "" && text.Normalize(item.Region) != text.Normalize(s.Region) {
		return false
	}
	if item.ExpiresAt < s.MinExpiresAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierAuditQuery) Apply(items []*SellerTierAudit) []*SellerTierAudit {
	matched := collections.Filter(items, func(candidate *SellerTierAudit) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierAudits(store SellerTierAuditStore, query *SellerTierAuditQuery) []*SellerTierAudit {
	return query.Apply(store.List())
}

// NormalizeSellerTierAuditCode puts a seller tier audit code in its canonical STA- form.
func NormalizeSellerTierAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "STA-") {
		return clean
	}
	return fmt.Sprintf("STA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeSellerTierAudit runs the default retry policy against a probe that succeeds late.
func ProbeSellerTierAudit() int {
	policy := retry.DefaultPolicy("seller-tier-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// SellerTierAuditBudgetFit counts how many amounts fit in a budget of 64747.0, in order.
func SellerTierAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 64747.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SellerTierAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.41
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
