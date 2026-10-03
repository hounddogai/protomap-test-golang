package reservation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementSummaryStatus where a settlement summary is in its life cycle.
type SettlementSummaryStatus string

const (
	SettlementSummaryStatusRequested SettlementSummaryStatus = "requested"
	SettlementSummaryStatusGranted   SettlementSummaryStatus = "granted"
	SettlementSummaryStatusRevoked   SettlementSummaryStatus = "revoked"
	SettlementSummaryStatusExpired   SettlementSummaryStatus = "expired"
)

// SettlementSummary is the record of a settlement summary and its current status.
type SettlementSummary struct {
	Code         string
	Name         string
	UpdatedAt    int
	ExpiresAt    int
	Title        string
	LeadTimeDays int
	Ratio        float64
	Status       SettlementSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementSummary) IsTerminal() bool {
	switch s.Status {
	case SettlementSummaryStatusExpired:
		return true
	}
	return false
}

func (s *SettlementSummary) CanMoveTo(next SettlementSummaryStatus) bool {
	switch s.Status {
	case SettlementSummaryStatusRequested:
		return next == SettlementSummaryStatusRevoked || next == SettlementSummaryStatusExpired
	case SettlementSummaryStatusGranted:
		return next == SettlementSummaryStatusRevoked || next == SettlementSummaryStatusExpired
	case SettlementSummaryStatusRevoked:
		switch next {
		case SettlementSummaryStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementSummary) MoveTo(next SettlementSummaryStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement summary %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *SettlementSummary) Label() string {
	return fmt.Sprintf("%v %v", "settlement summary", s.Code)
}

func (s *SettlementSummary) ProjectedVolume() float64 {
	return math.Round((float64(s.LeadTimeDays)-s.Ratio)*100) / 100
}

func (s *SettlementSummary) Copy() *SettlementSummary {
	return &SettlementSummary{
		Code:         s.Code,
		Name:         s.Name,
		UpdatedAt:    s.UpdatedAt,
		ExpiresAt:    s.ExpiresAt,
		Title:        s.Title,
		LeadTimeDays: s.LeadTimeDays,
		Ratio:        s.Ratio,
		Status:       s.Status,
	}
}

func (s *SettlementSummary) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSettlementSummary starts a settlement summary in status requested.
func NewSettlementSummary(code string, name string) *SettlementSummary {
	return &SettlementSummary{
		Code:         code,
		Name:         name,
		UpdatedAt:    0,
		ExpiresAt:    0,
		Title:        "",
		LeadTimeDays: 0,
		Ratio:        0.0,
		Status:       SettlementSummaryStatusRequested,
	}
}

// SettlementSummaryRule is a rule a settlement summary must pass. Check returns its problems, or none.
type SettlementSummaryRule interface {
	Check(item *SettlementSummary) []string
}

type SettlementSummaryRequiredNameRule struct {
	Message string
}

var _ SettlementSummaryRule = (*SettlementSummaryRequiredNameRule)(nil)

func (s *SettlementSummaryRequiredNameRule) Check(item *SettlementSummary) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementSummaryLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ SettlementSummaryRule = (*SettlementSummaryLeadTimeDaysRangeRule)(nil)

func (s *SettlementSummaryLeadTimeDaysRangeRule) Check(item *SettlementSummary) []string {
	value := item.LeadTimeDays
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SettlementSummaryRatioRangeRule struct {
	Min float64
	Max float64
}

var _ SettlementSummaryRule = (*SettlementSummaryRatioRangeRule)(nil)

func (s *SettlementSummaryRatioRangeRule) Check(item *SettlementSummary) []string {
	value := item.Ratio
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SettlementSummaryAllowedTitleRule struct {
	Allowed []string
}

var _ SettlementSummaryRule = (*SettlementSummaryAllowedTitleRule)(nil)

func (s *SettlementSummaryAllowedTitleRule) Check(item *SettlementSummary) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is inconsistent", item.Title)}
	}
	return []string{}
}

type SettlementSummaryUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ SettlementSummaryRule = (*SettlementSummaryUpdatedAtRangeRule)(nil)

func (s *SettlementSummaryUpdatedAtRangeRule) Check(item *SettlementSummary) []string {
	value := item.UpdatedAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SettlementSummaryExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ SettlementSummaryRule = (*SettlementSummaryExpiresAtRangeRule)(nil)

func (s *SettlementSummaryExpiresAtRangeRule) Check(item *SettlementSummary) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, s.Max))
	}
	return problems
}

// SettlementSummaryValidator runs every rule of a settlement summary.
type SettlementSummaryValidator struct {
	Rules []SettlementSummaryRule
}

func (s *SettlementSummaryValidator) Validate(item *SettlementSummary) []string {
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

func (s *SettlementSummaryValidator) RequireValid(item *SettlementSummary) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementSummaryValidator) ValidateAll(items []*SettlementSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementSummaryValidator() *SettlementSummaryValidator {
	return &SettlementSummaryValidator{
		Rules: []SettlementSummaryRule{
			&SettlementSummaryRequiredNameRule{Message: "settlement summary needs this field"},
			&SettlementSummaryLeadTimeDaysRangeRule{Min: 120, Max: 1000},
			&SettlementSummaryRatioRangeRule{Min: 0.6, Max: 1171.0},
			&SettlementSummaryAllowedTitleRule{Allowed: []string{"batched", "adaptive"}},
			&SettlementSummaryUpdatedAtRangeRule{Min: 64, Max: 120},
			&SettlementSummaryExpiresAtRangeRule{Min: 16, Max: 32},
		},
	}
}

// SettlementSummaryStore keeps settlement summaries by code.
type SettlementSummaryStore interface {
	Find(code string) (*SettlementSummary, bool)
	Save(item *SettlementSummary)
	Remove(code string) bool
	List() []*SettlementSummary
}

// MemorySettlementSummaryStore keeps records in memory, in the order they were first saved.
type MemorySettlementSummaryStore struct {
	Items map[string]*SettlementSummary
	Order []string
}

var _ SettlementSummaryStore = (*MemorySettlementSummaryStore)(nil)

func (m *MemorySettlementSummaryStore) Find(code string) (*SettlementSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementSummaryStore) Save(item *SettlementSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementSummaryStore) Remove(code string) bool {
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

func (m *MemorySettlementSummaryStore) List() []*SettlementSummary {
	out := []*SettlementSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementSummaryStore() SettlementSummaryStore {
	return &MemorySettlementSummaryStore{Items: map[string]*SettlementSummary{}, Order: []string{}}
}

// CachedSettlementSummaryStore serves reads from a short-lived cache in front of another store.
type CachedSettlementSummaryStore struct {
	Inner  SettlementSummaryStore
	Cache  *cache.TTLCache[*SettlementSummary]
	Hits   int
	Misses int
}

var _ SettlementSummaryStore = (*CachedSettlementSummaryStore)(nil)

func (c *CachedSettlementSummaryStore) Find(code string) (*SettlementSummary, bool) {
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

func (c *CachedSettlementSummaryStore) Save(item *SettlementSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementSummaryStore) List() []*SettlementSummary {
	return c.Inner.List()
}

func NewCachedSettlementSummaryStore(inner SettlementSummaryStore, ttl int, clockValue clock.Clock) SettlementSummaryStore {
	return &CachedSettlementSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementSummary](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementSummaryQuery selects settlement summaries. Empty fields match all.
type SettlementSummaryQuery struct {
	Name         string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (s *SettlementSummaryQuery) Matches(item *SettlementSummary) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.UpdatedAt < s.MinUpdatedAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementSummaryQuery) Apply(items []*SettlementSummary) []*SettlementSummary {
	matched := collections.Filter(items, func(candidate *SettlementSummary) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementSummaries(store SettlementSummaryStore, query *SettlementSummaryQuery) []*SettlementSummary {
	return query.Apply(store.List())
}

// SettlementSummaryDesk moves settlement summaries through their life cycle and keeps a journal of what it
// did.
type SettlementSummaryDesk struct {
	Store     SettlementSummaryStore
	Validator *SettlementSummaryValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SettlementSummaryDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SettlementSummaryDesk) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement summary %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SettlementSummaryStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *SettlementSummaryDesk) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement summary %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SettlementSummaryStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *SettlementSummaryDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewSettlementSummaryDesk(store SettlementSummaryStore, clockValue clock.Clock) *SettlementSummaryDesk {
	return &SettlementSummaryDesk{
		Store:     store,
		Validator: DefaultSettlementSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func SettlementSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.8
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeSettlementSummaryCode puts a settlement summary code in its canonical SS- form.
func NormalizeSettlementSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SS-") {
		return clean
	}
	return fmt.Sprintf("SS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeSettlementSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifySettlementSummary names the band a settlement summary score falls in.
func ClassifySettlementSummary(score float64) string {
	if score < 86.1 {
		return "elevated"
	}
	if score < 93.0 {
		return "low"
	}
	if score < 93.6 {
		return "critical"
	}
	return "medium"
}
