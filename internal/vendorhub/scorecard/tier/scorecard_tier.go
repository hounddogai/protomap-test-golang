// Package tier holds the scorecard tier records of vendorhub's scorecard work, and the rules, stores, and
// calculations around them.
package tier

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScorecardTierStatus where a scorecard tier is in its life cycle.
type ScorecardTierStatus string

const (
	ScorecardTierStatusIdle     ScorecardTierStatus = "idle"
	ScorecardTierStatusWarming  ScorecardTierStatus = "warming"
	ScorecardTierStatusReady    ScorecardTierStatus = "ready"
	ScorecardTierStatusDraining ScorecardTierStatus = "draining"
	ScorecardTierStatusStopped  ScorecardTierStatus = "stopped"
)

// ScorecardTier is a scorecard tier as the scorecard team keeps it.
type ScorecardTier struct {
	Code       string
	Title      string
	Unit       string
	ShelfCode  string
	MarginRate float64
	Visible    bool
	Timezone   string
	Limit      int
	Checksum   string
	Status     ScorecardTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardTier) IsTerminal() bool {
	switch s.Status {
	case ScorecardTierStatusStopped:
		return true
	}
	return false
}

func (s *ScorecardTier) CanMoveTo(next ScorecardTierStatus) bool {
	switch s.Status {
	case ScorecardTierStatusIdle:
		return next == ScorecardTierStatusStopped
	case ScorecardTierStatusWarming:
		switch next {
		case ScorecardTierStatusReady, ScorecardTierStatusDraining:
			return true
		}
		return false
	case ScorecardTierStatusReady:
		return next == ScorecardTierStatusDraining
	case ScorecardTierStatusDraining:
		return next == ScorecardTierStatusStopped
	}
	return false
}

func (s *ScorecardTier) MoveTo(next ScorecardTierStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard tier %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardTier) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *ScorecardTier) NetValue() float64 {
	return math.Round(s.MarginRate*float64(s.Limit)*100) / 100
}

func (s *ScorecardTier) Copy() *ScorecardTier {
	return &ScorecardTier{
		Code:       s.Code,
		Title:      s.Title,
		Unit:       s.Unit,
		ShelfCode:  s.ShelfCode,
		MarginRate: s.MarginRate,
		Visible:    s.Visible,
		Timezone:   s.Timezone,
		Limit:      s.Limit,
		Checksum:   s.Checksum,
		Status:     s.Status,
	}
}

func (s *ScorecardTier) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewScorecardTier starts a scorecard tier in status idle.
func NewScorecardTier(code string, title string) *ScorecardTier {
	return &ScorecardTier{
		Code:       code,
		Title:      title,
		Unit:       "",
		ShelfCode:  "",
		MarginRate: 0.0,
		Visible:    false,
		Timezone:   "",
		Limit:      0,
		Checksum:   "",
		Status:     ScorecardTierStatusIdle,
	}
}

// ScorecardTierRule is a rule a scorecard tier must pass. Check returns its problems, or none.
type ScorecardTierRule interface {
	Check(item *ScorecardTier) []string
}

type ScorecardTierRequiredUnitRule struct {
	Message string
}

var _ ScorecardTierRule = (*ScorecardTierRequiredUnitRule)(nil)

func (s *ScorecardTierRequiredUnitRule) Check(item *ScorecardTier) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardTierCodeLengthRule struct {
	MaxLength int
}

var _ ScorecardTierRule = (*ScorecardTierCodeLengthRule)(nil)

func (s *ScorecardTierCodeLengthRule) Check(item *ScorecardTier) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardTierLimitRangeRule struct {
	Min int
	Max int
}

var _ ScorecardTierRule = (*ScorecardTierLimitRangeRule)(nil)

func (s *ScorecardTierLimitRangeRule) Check(item *ScorecardTier) []string {
	value := item.Limit
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScorecardTierAllowedShelfCodeRule struct {
	Allowed []string
}

var _ ScorecardTierRule = (*ScorecardTierAllowedShelfCodeRule)(nil)

func (s *ScorecardTierAllowedShelfCodeRule) Check(item *ScorecardTier) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.ShelfCode)) {
		return []string{fmt.Sprintf("shelf code %v is below minimum", item.ShelfCode)}
	}
	return []string{}
}

// ScorecardTierValidator runs every rule of a scorecard tier.
type ScorecardTierValidator struct {
	Rules []ScorecardTierRule
}

func (s *ScorecardTierValidator) Validate(item *ScorecardTier) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScorecardTierValidator) RequireValid(item *ScorecardTier) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardTierValidator) ValidateAll(items []*ScorecardTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardTierValidator() *ScorecardTierValidator {
	return &ScorecardTierValidator{
		Rules: []ScorecardTierRule{
			&ScorecardTierRequiredUnitRule{Message: "scorecard tier needs an entry"},
			&ScorecardTierCodeLengthRule{MaxLength: 3600},
			&ScorecardTierLimitRangeRule{Min: 80, Max: 3600},
			&ScorecardTierAllowedShelfCodeRule{Allowed: []string{}},
		},
	}
}

// ScorecardTierStore keeps scorecard tiers by code.
type ScorecardTierStore interface {
	Find(code string) (*ScorecardTier, bool)
	Save(item *ScorecardTier)
	Remove(code string) bool
	List() []*ScorecardTier
}

// MemoryScorecardTierStore keeps records in memory, in the order they were first saved.
type MemoryScorecardTierStore struct {
	Items map[string]*ScorecardTier
	Order []string
}

var _ ScorecardTierStore = (*MemoryScorecardTierStore)(nil)

func (m *MemoryScorecardTierStore) Find(code string) (*ScorecardTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardTierStore) Save(item *ScorecardTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardTierStore) Remove(code string) bool {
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

func (m *MemoryScorecardTierStore) List() []*ScorecardTier {
	out := []*ScorecardTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardTierStore() ScorecardTierStore {
	return &MemoryScorecardTierStore{Items: map[string]*ScorecardTier{}, Order: []string{}}
}

// CachedScorecardTierStore serves reads from a short-lived cache in front of another store.
type CachedScorecardTierStore struct {
	Inner  ScorecardTierStore
	Cache  *cache.TTLCache[*ScorecardTier]
	Hits   int
	Misses int
}

var _ ScorecardTierStore = (*CachedScorecardTierStore)(nil)

func (c *CachedScorecardTierStore) Find(code string) (*ScorecardTier, bool) {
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

func (c *CachedScorecardTierStore) Save(item *ScorecardTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardTierStore) List() []*ScorecardTier {
	return c.Inner.List()
}

func NewCachedScorecardTierStore(inner ScorecardTierStore, ttl int, clockValue clock.Clock) ScorecardTierStore {
	return &CachedScorecardTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardTier](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardTierQuery selects scorecard tiers. Empty fields match all.
type ScorecardTierQuery struct {
	Unit          string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (s *ScorecardTierQuery) Matches(item *ScorecardTier) bool {
	if s.Unit != "" && text.Normalize(item.Unit) != text.Normalize(s.Unit) {
		return false
	}
	if item.MarginRate < s.MinMarginRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardTierQuery) Apply(items []*ScorecardTier) []*ScorecardTier {
	matched := collections.Filter(items, func(candidate *ScorecardTier) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardTiers(store ScorecardTierStore, query *ScorecardTierQuery) []*ScorecardTier {
	return query.Apply(store.List())
}

// NormalizeScorecardTierCode puts a scorecard tier code in its canonical ST- form.
func NormalizeScorecardTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ST-") {
		return clean
	}
	return fmt.Sprintf("ST-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ScorecardTierBudgetFit counts how many amounts fit in a budget of 26869.0, in order.
func ScorecardTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 26869.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
