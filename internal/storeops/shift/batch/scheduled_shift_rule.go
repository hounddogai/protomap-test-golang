package batch

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledShiftRuleStatus where a scheduled shift rule is in its life cycle.
type ScheduledShiftRuleStatus string

const (
	ScheduledShiftRuleStatusCreated   ScheduledShiftRuleStatus = "created"
	ScheduledShiftRuleStatusValidated ScheduledShiftRuleStatus = "validated"
	ScheduledShiftRuleStatusPublished ScheduledShiftRuleStatus = "published"
	ScheduledShiftRuleStatusRetired   ScheduledShiftRuleStatus = "retired"
)

// ScheduledShiftRule is a scheduled shift rule as the shift team keeps it.
type ScheduledShiftRule struct {
	Code       string
	Title      string
	Source     string
	Visible    bool
	ExpiresAt  int
	Label      string
	OwnerID    string
	Attributes map[string]string
	Brand      string
	Status     ScheduledShiftRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledShiftRule) IsTerminal() bool {
	switch s.Status {
	case ScheduledShiftRuleStatusRetired:
		return true
	}
	return false
}

func (s *ScheduledShiftRule) CanMoveTo(next ScheduledShiftRuleStatus) bool {
	switch s.Status {
	case ScheduledShiftRuleStatusCreated:
		return next == ScheduledShiftRuleStatusValidated
	case ScheduledShiftRuleStatusValidated:
		return next == ScheduledShiftRuleStatusPublished || next == ScheduledShiftRuleStatusRetired
	case ScheduledShiftRuleStatusPublished:
		switch next {
		case ScheduledShiftRuleStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledShiftRule) MoveTo(next ScheduledShiftRuleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled shift rule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *ScheduledShiftRule) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *ScheduledShiftRule) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *ScheduledShiftRule) MeasuredValue() float64 {
	return float64(s.ExpiresAt)
}

func (s *ScheduledShiftRule) Copy() *ScheduledShiftRule {
	return &ScheduledShiftRule{
		Code:       s.Code,
		Title:      s.Title,
		Source:     s.Source,
		Visible:    s.Visible,
		ExpiresAt:  s.ExpiresAt,
		Label:      s.Label,
		OwnerID:    s.OwnerID,
		Attributes: s.Attributes,
		Brand:      s.Brand,
		Status:     s.Status,
	}
}

func (s *ScheduledShiftRule) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewScheduledShiftRule starts a scheduled shift rule in status created.
func NewScheduledShiftRule(code string, title string) *ScheduledShiftRule {
	return &ScheduledShiftRule{
		Code:       code,
		Title:      title,
		Source:     "",
		Visible:    false,
		ExpiresAt:  0,
		Label:      "",
		OwnerID:    "",
		Attributes: map[string]string{},
		Brand:      "",
		Status:     ScheduledShiftRuleStatusCreated,
	}
}

// ScheduledShiftRuleRule is a rule a scheduled shift rule must pass. Check returns its problems, or none.
type ScheduledShiftRuleRule interface {
	Check(item *ScheduledShiftRule) []string
}

type ScheduledShiftRuleAllowedCodeRule struct {
	Allowed []string
}

var _ ScheduledShiftRuleRule = (*ScheduledShiftRuleAllowedCodeRule)(nil)

func (s *ScheduledShiftRuleAllowedCodeRule) Check(item *ScheduledShiftRule) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is above maximum", item.Code)}
	}
	return []string{}
}

type ScheduledShiftRuleLabelLengthRule struct {
	MaxLength int
}

var _ ScheduledShiftRuleRule = (*ScheduledShiftRuleLabelLengthRule)(nil)

func (s *ScheduledShiftRuleLabelLengthRule) Check(item *ScheduledShiftRule) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledShiftRuleRequiredTitleRule struct {
	Message string
}

var _ ScheduledShiftRuleRule = (*ScheduledShiftRuleRequiredTitleRule)(nil)

func (s *ScheduledShiftRuleRequiredTitleRule) Check(item *ScheduledShiftRule) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledShiftRuleSourceLengthRule struct {
	MaxLength int
}

var _ ScheduledShiftRuleRule = (*ScheduledShiftRuleSourceLengthRule)(nil)

func (s *ScheduledShiftRuleSourceLengthRule) Check(item *ScheduledShiftRule) []string {
	size := len(item.Source)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScheduledShiftRuleValidator runs every rule of a scheduled shift rule.
type ScheduledShiftRuleValidator struct {
	Rules []ScheduledShiftRuleRule
}

func (s *ScheduledShiftRuleValidator) Validate(item *ScheduledShiftRule) []string {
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

func (s *ScheduledShiftRuleValidator) RequireValid(item *ScheduledShiftRule) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledShiftRuleValidator) ValidateAll(items []*ScheduledShiftRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledShiftRuleValidator() *ScheduledShiftRuleValidator {
	return &ScheduledShiftRuleValidator{
		Rules: []ScheduledShiftRuleRule{
			&ScheduledShiftRuleAllowedCodeRule{Allowed: []string{"scheduled", "default"}},
			&ScheduledShiftRuleLabelLengthRule{MaxLength: 64},
			&ScheduledShiftRuleRequiredTitleRule{Message: "scheduled shift rule needs this field"},
			&ScheduledShiftRuleSourceLengthRule{MaxLength: 86400},
		},
	}
}

// ScheduledShiftRuleStore keeps scheduled shift rules by code.
type ScheduledShiftRuleStore interface {
	Find(code string) (*ScheduledShiftRule, bool)
	Save(item *ScheduledShiftRule)
	Remove(code string) bool
	List() []*ScheduledShiftRule
}

// MemoryScheduledShiftRuleStore keeps records in memory, in the order they were first saved.
type MemoryScheduledShiftRuleStore struct {
	Items map[string]*ScheduledShiftRule
	Order []string
}

var _ ScheduledShiftRuleStore = (*MemoryScheduledShiftRuleStore)(nil)

func (m *MemoryScheduledShiftRuleStore) Find(code string) (*ScheduledShiftRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledShiftRuleStore) Save(item *ScheduledShiftRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledShiftRuleStore) Remove(code string) bool {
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

func (m *MemoryScheduledShiftRuleStore) List() []*ScheduledShiftRule {
	out := []*ScheduledShiftRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledShiftRuleStore() ScheduledShiftRuleStore {
	return &MemoryScheduledShiftRuleStore{Items: map[string]*ScheduledShiftRule{}, Order: []string{}}
}

// CachedScheduledShiftRuleStore serves reads from a short-lived cache in front of another store.
type CachedScheduledShiftRuleStore struct {
	Inner  ScheduledShiftRuleStore
	Cache  *cache.TTLCache[*ScheduledShiftRule]
	Hits   int
	Misses int
}

var _ ScheduledShiftRuleStore = (*CachedScheduledShiftRuleStore)(nil)

func (c *CachedScheduledShiftRuleStore) Find(code string) (*ScheduledShiftRule, bool) {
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

func (c *CachedScheduledShiftRuleStore) Save(item *ScheduledShiftRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledShiftRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledShiftRuleStore) List() []*ScheduledShiftRule {
	return c.Inner.List()
}

func NewCachedScheduledShiftRuleStore(inner ScheduledShiftRuleStore, ttl int, clockValue clock.Clock) ScheduledShiftRuleStore {
	return &CachedScheduledShiftRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledShiftRule](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledShiftRuleQuery selects scheduled shift rules. Empty fields match all.
type ScheduledShiftRuleQuery struct {
	Source       string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (s *ScheduledShiftRuleQuery) Matches(item *ScheduledShiftRule) bool {
	if s.Source != "" && text.Normalize(item.Source) != text.Normalize(s.Source) {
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

func (s *ScheduledShiftRuleQuery) Apply(items []*ScheduledShiftRule) []*ScheduledShiftRule {
	matched := collections.Filter(items, func(candidate *ScheduledShiftRule) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledShiftRules(store ScheduledShiftRuleStore, query *ScheduledShiftRuleQuery) []*ScheduledShiftRule {
	return query.Apply(store.List())
}

// ScheduledShiftRuleReport totals of scheduled shift rules by source.
type ScheduledShiftRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledShiftRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledShiftRuleReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildScheduledShiftRuleReport(title string, items []*ScheduledShiftRule, clockValue clock.Clock) *ScheduledShiftRuleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ScheduledShiftRuleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeScheduledShiftRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ScheduledShiftRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
