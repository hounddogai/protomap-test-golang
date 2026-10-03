// Package threshold holds the shrink threshold records of storeops's shrink work, and the rules, stores, and
// calculations around them.
package threshold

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

// ShrinkThresholdStatus where a shrink threshold is in its life cycle.
type ShrinkThresholdStatus string

const (
	ShrinkThresholdStatusDraft     ShrinkThresholdStatus = "draft"
	ShrinkThresholdStatusPending   ShrinkThresholdStatus = "pending"
	ShrinkThresholdStatusActive    ShrinkThresholdStatus = "active"
	ShrinkThresholdStatusSuspended ShrinkThresholdStatus = "suspended"
	ShrinkThresholdStatusClosed    ShrinkThresholdStatus = "closed"
)

// ShrinkThreshold is a shrink threshold as the shrink team keeps it.
type ShrinkThreshold struct {
	Code         string
	Name         string
	Quantity     int
	Category     string
	LeadTimeDays int
	Region       string
	Title        string
	PromoCode    string
	Minimum      float64
	Status       ShrinkThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkThreshold) IsTerminal() bool {
	switch s.Status {
	case ShrinkThresholdStatusClosed:
		return true
	}
	return false
}

func (s *ShrinkThreshold) CanMoveTo(next ShrinkThresholdStatus) bool {
	switch s.Status {
	case ShrinkThresholdStatusDraft:
		switch next {
		case ShrinkThresholdStatusPending, ShrinkThresholdStatusActive:
			return true
		}
		return false
	case ShrinkThresholdStatusPending:
		switch next {
		case ShrinkThresholdStatusActive:
			return true
		}
		return false
	case ShrinkThresholdStatusActive:
		switch next {
		case ShrinkThresholdStatusSuspended, ShrinkThresholdStatusClosed:
			return true
		}
		return false
	case ShrinkThresholdStatusSuspended:
		switch next {
		case ShrinkThresholdStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ShrinkThreshold) MoveTo(next ShrinkThresholdStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink threshold %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShrinkThreshold) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *ShrinkThreshold) WeightedLoad() float64 {
	return math.Round((float64(s.LeadTimeDays)-s.Minimum)*100) / 100
}

func (s *ShrinkThreshold) Copy() *ShrinkThreshold {
	return &ShrinkThreshold{
		Code:         s.Code,
		Name:         s.Name,
		Quantity:     s.Quantity,
		Category:     s.Category,
		LeadTimeDays: s.LeadTimeDays,
		Region:       s.Region,
		Title:        s.Title,
		PromoCode:    s.PromoCode,
		Minimum:      s.Minimum,
		Status:       s.Status,
	}
}

func (s *ShrinkThreshold) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewShrinkThreshold starts a shrink threshold in status draft.
func NewShrinkThreshold(code string, name string) *ShrinkThreshold {
	return &ShrinkThreshold{
		Code:         code,
		Name:         name,
		Quantity:     0,
		Category:     "",
		LeadTimeDays: 0,
		Region:       "",
		Title:        "",
		PromoCode:    "",
		Minimum:      0.0,
		Status:       ShrinkThresholdStatusDraft,
	}
}

// ShrinkThresholdRule is a rule a shrink threshold must pass. Check returns its problems, or none.
type ShrinkThresholdRule interface {
	Check(item *ShrinkThreshold) []string
}

type ShrinkThresholdQuantityRangeRule struct {
	Min int
	Max int
}

var _ ShrinkThresholdRule = (*ShrinkThresholdQuantityRangeRule)(nil)

func (s *ShrinkThresholdQuantityRangeRule) Check(item *ShrinkThreshold) []string {
	value := item.Quantity
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, s.Max))
	}
	return problems
}

type ShrinkThresholdCategoryLengthRule struct {
	MaxLength int
}

var _ ShrinkThresholdRule = (*ShrinkThresholdCategoryLengthRule)(nil)

func (s *ShrinkThresholdCategoryLengthRule) Check(item *ShrinkThreshold) []string {
	size := len(item.Category)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkThresholdCodeLengthRule struct {
	MaxLength int
}

var _ ShrinkThresholdRule = (*ShrinkThresholdCodeLengthRule)(nil)

func (s *ShrinkThresholdCodeLengthRule) Check(item *ShrinkThreshold) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShrinkThresholdValidator runs every rule of a shrink threshold.
type ShrinkThresholdValidator struct {
	Rules []ShrinkThresholdRule
}

func (s *ShrinkThresholdValidator) Validate(item *ShrinkThreshold) []string {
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

func (s *ShrinkThresholdValidator) RequireValid(item *ShrinkThreshold) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkThresholdValidator) ValidateAll(items []*ShrinkThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkThresholdValidator() *ShrinkThresholdValidator {
	return &ShrinkThresholdValidator{
		Rules: []ShrinkThresholdRule{
			&ShrinkThresholdQuantityRangeRule{Min: 64, Max: 80},
			&ShrinkThresholdCategoryLengthRule{MaxLength: 86400},
			&ShrinkThresholdCodeLengthRule{MaxLength: 86400},
		},
	}
}

// ShrinkThresholdStore keeps shrink thresholds by code.
type ShrinkThresholdStore interface {
	Find(code string) (*ShrinkThreshold, bool)
	Save(item *ShrinkThreshold)
	Remove(code string) bool
	List() []*ShrinkThreshold
}

// MemoryShrinkThresholdStore keeps records in memory, in the order they were first saved.
type MemoryShrinkThresholdStore struct {
	Items map[string]*ShrinkThreshold
	Order []string
}

var _ ShrinkThresholdStore = (*MemoryShrinkThresholdStore)(nil)

func (m *MemoryShrinkThresholdStore) Find(code string) (*ShrinkThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkThresholdStore) Save(item *ShrinkThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkThresholdStore) Remove(code string) bool {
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

func (m *MemoryShrinkThresholdStore) List() []*ShrinkThreshold {
	out := []*ShrinkThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkThresholdStore() ShrinkThresholdStore {
	return &MemoryShrinkThresholdStore{Items: map[string]*ShrinkThreshold{}, Order: []string{}}
}

// CachedShrinkThresholdStore serves reads from a short-lived cache in front of another store.
type CachedShrinkThresholdStore struct {
	Inner  ShrinkThresholdStore
	Cache  *cache.TTLCache[*ShrinkThreshold]
	Hits   int
	Misses int
}

var _ ShrinkThresholdStore = (*CachedShrinkThresholdStore)(nil)

func (c *CachedShrinkThresholdStore) Find(code string) (*ShrinkThreshold, bool) {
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

func (c *CachedShrinkThresholdStore) Save(item *ShrinkThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkThresholdStore) List() []*ShrinkThreshold {
	return c.Inner.List()
}

func NewCachedShrinkThresholdStore(inner ShrinkThresholdStore, ttl int, clockValue clock.Clock) ShrinkThresholdStore {
	return &CachedShrinkThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkThreshold](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkThresholdQuery selects shrink thresholds. Empty fields match all.
type ShrinkThresholdQuery struct {
	Category   string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (s *ShrinkThresholdQuery) Matches(item *ShrinkThreshold) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.Minimum < s.MinMinimum {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkThresholdQuery) Apply(items []*ShrinkThreshold) []*ShrinkThreshold {
	matched := collections.Filter(items, func(candidate *ShrinkThreshold) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkThresholds(store ShrinkThresholdStore, query *ShrinkThresholdQuery) []*ShrinkThreshold {
	return query.Apply(store.List())
}

func ShrinkThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeShrinkThresholdCode puts a shrink threshold code in its canonical ST- form.
func NormalizeShrinkThresholdCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ST-") {
		return clean
	}
	return fmt.Sprintf("ST-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeShrinkThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyShrinkThreshold names the band a shrink threshold score falls in.
func ClassifyShrinkThreshold(score float64) string {
	if score < 40.6 {
		return "critical"
	}
	if score < 43.7 {
		return "medium"
	}
	if score < 60.9 {
		return "minimal"
	}
	if score < 76.8 {
		return "high"
	}
	return "ok"
}
