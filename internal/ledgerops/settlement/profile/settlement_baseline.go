package profile

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementBaselineStatus where a settlement baseline is in its life cycle.
type SettlementBaselineStatus string

const (
	SettlementBaselineStatusOpen     SettlementBaselineStatus = "open"
	SettlementBaselineStatusInReview SettlementBaselineStatus = "in_review"
	SettlementBaselineStatusResolved SettlementBaselineStatus = "resolved"
	SettlementBaselineStatusReopened SettlementBaselineStatus = "reopened"
	SettlementBaselineStatusArchived SettlementBaselineStatus = "archived"
)

// SettlementBaseline is the record of a settlement baseline and its current status.
type SettlementBaseline struct {
	Code       string
	Title      string
	Maximum    float64
	Pinned     bool
	Attributes map[string]string
	Summary    string
	Status     SettlementBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementBaseline) IsTerminal() bool {
	switch s.Status {
	case SettlementBaselineStatusArchived:
		return true
	}
	return false
}

func (s *SettlementBaseline) CanMoveTo(next SettlementBaselineStatus) bool {
	switch s.Status {
	case SettlementBaselineStatusOpen:
		return next == SettlementBaselineStatusReopened || next == SettlementBaselineStatusArchived
	case SettlementBaselineStatusInReview:
		return next == SettlementBaselineStatusReopened
	case SettlementBaselineStatusResolved:
		return next == SettlementBaselineStatusArchived
	case SettlementBaselineStatusReopened:
		return next == SettlementBaselineStatusArchived
	}
	return false
}

func (s *SettlementBaseline) MoveTo(next SettlementBaselineStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement baseline %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementBaseline) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *SettlementBaseline) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *SettlementBaseline) MeasuredValue() float64 {
	return s.Maximum
}

func (s *SettlementBaseline) Copy() *SettlementBaseline {
	return &SettlementBaseline{
		Code:       s.Code,
		Title:      s.Title,
		Maximum:    s.Maximum,
		Pinned:     s.Pinned,
		Attributes: s.Attributes,
		Summary:    s.Summary,
		Status:     s.Status,
	}
}

func (s *SettlementBaseline) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSettlementBaseline starts a settlement baseline in status open.
func NewSettlementBaseline(code string, title string) *SettlementBaseline {
	return &SettlementBaseline{
		Code:       code,
		Title:      title,
		Maximum:    0.0,
		Pinned:     false,
		Attributes: map[string]string{},
		Summary:    "",
		Status:     SettlementBaselineStatusOpen,
	}
}

// SettlementBaselineRule is a rule a settlement baseline must pass. Check returns its problems, or none.
type SettlementBaselineRule interface {
	Check(item *SettlementBaseline) []string
}

type SettlementBaselinePinnedGuardRule struct {
	Limit float64
}

var _ SettlementBaselineRule = (*SettlementBaselinePinnedGuardRule)(nil)

func (s *SettlementBaselinePinnedGuardRule) Check(item *SettlementBaseline) []string {
	if item.Pinned && item.Maximum > s.Limit {
		return []string{fmt.Sprintf("maximum %v exceeds %v while pinned", item.Maximum, s.Limit)}
	}
	return []string{}
}

type SettlementBaselineSummaryLengthRule struct {
	MaxLength int
}

var _ SettlementBaselineRule = (*SettlementBaselineSummaryLengthRule)(nil)

func (s *SettlementBaselineSummaryLengthRule) Check(item *SettlementBaseline) []string {
	size := len(item.Summary)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementBaselineRequiredSummaryRule struct {
	Message string
}

var _ SettlementBaselineRule = (*SettlementBaselineRequiredSummaryRule)(nil)

func (s *SettlementBaselineRequiredSummaryRule) Check(item *SettlementBaseline) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementBaselineCodePrefixRule struct {
	Prefix string
}

var _ SettlementBaselineRule = (*SettlementBaselineCodePrefixRule)(nil)

func (s *SettlementBaselineCodePrefixRule) Check(item *SettlementBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// SettlementBaselineValidator runs every rule of a settlement baseline.
type SettlementBaselineValidator struct {
	Rules []SettlementBaselineRule
}

func (s *SettlementBaselineValidator) Validate(item *SettlementBaseline) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SettlementBaselineValidator) RequireValid(item *SettlementBaseline) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementBaselineValidator) ValidateAll(items []*SettlementBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementBaselineValidator() *SettlementBaselineValidator {
	return &SettlementBaselineValidator{
		Rules: []SettlementBaselineRule{
			&SettlementBaselinePinnedGuardRule{Limit: 6.9},
			&SettlementBaselineSummaryLengthRule{MaxLength: 1000},
			&SettlementBaselineRequiredSummaryRule{Message: "settlement baseline needs this field"},
			&SettlementBaselineCodePrefixRule{Prefix: "REF"},
		},
	}
}

// SettlementBaselineStore keeps settlement baselines by code.
type SettlementBaselineStore interface {
	Find(code string) (*SettlementBaseline, bool)
	Save(item *SettlementBaseline)
	Remove(code string) bool
	List() []*SettlementBaseline
}

// MemorySettlementBaselineStore keeps records in memory, in the order they were first saved.
type MemorySettlementBaselineStore struct {
	Items map[string]*SettlementBaseline
	Order []string
}

var _ SettlementBaselineStore = (*MemorySettlementBaselineStore)(nil)

func (m *MemorySettlementBaselineStore) Find(code string) (*SettlementBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementBaselineStore) Save(item *SettlementBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementBaselineStore) Remove(code string) bool {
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

func (m *MemorySettlementBaselineStore) List() []*SettlementBaseline {
	out := []*SettlementBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementBaselineStore() SettlementBaselineStore {
	return &MemorySettlementBaselineStore{Items: map[string]*SettlementBaseline{}, Order: []string{}}
}

// CachedSettlementBaselineStore serves reads from a short-lived cache in front of another store.
type CachedSettlementBaselineStore struct {
	Inner  SettlementBaselineStore
	Cache  *cache.TTLCache[*SettlementBaseline]
	Hits   int
	Misses int
}

var _ SettlementBaselineStore = (*CachedSettlementBaselineStore)(nil)

func (c *CachedSettlementBaselineStore) Find(code string) (*SettlementBaseline, bool) {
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

func (c *CachedSettlementBaselineStore) Save(item *SettlementBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementBaselineStore) List() []*SettlementBaseline {
	return c.Inner.List()
}

func NewCachedSettlementBaselineStore(inner SettlementBaselineStore, ttl int, clockValue clock.Clock) SettlementBaselineStore {
	return &CachedSettlementBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementBaseline](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementBaselineQuery selects settlement baselines. Empty fields match all.
type SettlementBaselineQuery struct {
	Title      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (s *SettlementBaselineQuery) Matches(item *SettlementBaseline) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Maximum < s.MinMaximum {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementBaselineQuery) Apply(items []*SettlementBaseline) []*SettlementBaseline {
	matched := collections.Filter(items, func(candidate *SettlementBaseline) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementBaselines(store SettlementBaselineStore, query *SettlementBaselineQuery) []*SettlementBaseline {
	return query.Apply(store.List())
}

func MergeSettlementBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeSettlementBaseline runs the default retry policy against a probe that succeeds late.
func ProbeSettlementBaseline() int {
	policy := retry.DefaultPolicy("settlement-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeSettlementBaselineCode puts a settlement baseline code in its canonical SB- form.
func NormalizeSettlementBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SB-") {
		return clean
	}
	return fmt.Sprintf("SB-%v", strings.ReplaceAll(clean, " ", "-"))
}
