package template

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

// LocalizationGroupStatus where a localization group is in its life cycle.
type LocalizationGroupStatus string

const (
	LocalizationGroupStatusCreated   LocalizationGroupStatus = "created"
	LocalizationGroupStatusValidated LocalizationGroupStatus = "validated"
	LocalizationGroupStatusPublished LocalizationGroupStatus = "published"
	LocalizationGroupStatusRetired   LocalizationGroupStatus = "retired"
)

// LocalizationGroup is one localization group, with what the planners need to act on it.
type LocalizationGroup struct {
	Code         string
	Title        string
	Quantity     int
	Capacity     int
	Segment      string
	LeadTimeDays int
	Currency     string
	Status       LocalizationGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationGroup) IsTerminal() bool {
	switch l.Status {
	case LocalizationGroupStatusRetired:
		return true
	}
	return false
}

func (l *LocalizationGroup) CanMoveTo(next LocalizationGroupStatus) bool {
	switch l.Status {
	case LocalizationGroupStatusCreated:
		switch next {
		case LocalizationGroupStatusValidated:
			return true
		}
		return false
	case LocalizationGroupStatusValidated:
		switch next {
		case LocalizationGroupStatusRetired:
			return true
		}
		return false
	case LocalizationGroupStatusPublished:
		return next == LocalizationGroupStatusRetired
	}
	return false
}

func (l *LocalizationGroup) MoveTo(next LocalizationGroupStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization group %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LocalizationGroup) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Title)
}

func (l *LocalizationGroup) NetLoad() float64 {
	return math.Round((float64(l.Capacity)-float64(l.Quantity))*100) / 100
}

func (l *LocalizationGroup) Copy() *LocalizationGroup {
	return &LocalizationGroup{
		Code:         l.Code,
		Title:        l.Title,
		Quantity:     l.Quantity,
		Capacity:     l.Capacity,
		Segment:      l.Segment,
		LeadTimeDays: l.LeadTimeDays,
		Currency:     l.Currency,
		Status:       l.Status,
	}
}

func (l *LocalizationGroup) GroupKey() string {
	return text.Normalize(l.Segment)
}

// NewLocalizationGroup starts a localization group in status created.
func NewLocalizationGroup(code string, title string) *LocalizationGroup {
	return &LocalizationGroup{
		Code:         code,
		Title:        title,
		Quantity:     0,
		Capacity:     0,
		Segment:      "",
		LeadTimeDays: 0,
		Currency:     "",
		Status:       LocalizationGroupStatusCreated,
	}
}

// LocalizationGroupRule is a rule a localization group must pass. Check returns its problems, or none.
type LocalizationGroupRule interface {
	Check(item *LocalizationGroup) []string
}

type LocalizationGroupRequiredSegmentRule struct {
	Message string
}

var _ LocalizationGroupRule = (*LocalizationGroupRequiredSegmentRule)(nil)

func (l *LocalizationGroupRequiredSegmentRule) Check(item *LocalizationGroup) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationGroupRequiredCurrencyRule struct {
	Message string
}

var _ LocalizationGroupRule = (*LocalizationGroupRequiredCurrencyRule)(nil)

func (l *LocalizationGroupRequiredCurrencyRule) Check(item *LocalizationGroup) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationGroupCurrencyLengthRule struct {
	MaxLength int
}

var _ LocalizationGroupRule = (*LocalizationGroupCurrencyLengthRule)(nil)

func (l *LocalizationGroupCurrencyLengthRule) Check(item *LocalizationGroup) []string {
	size := len(item.Currency)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationGroupCapacityRangeRule struct {
	Min int
	Max int
}

var _ LocalizationGroupRule = (*LocalizationGroupCapacityRangeRule)(nil)

func (l *LocalizationGroupCapacityRangeRule) Check(item *LocalizationGroup) []string {
	value := item.Capacity
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, l.Max))
	}
	return problems
}

type LocalizationGroupQuantityRangeRule struct {
	Min int
	Max int
}

var _ LocalizationGroupRule = (*LocalizationGroupQuantityRangeRule)(nil)

func (l *LocalizationGroupQuantityRangeRule) Check(item *LocalizationGroup) []string {
	value := item.Quantity
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LocalizationGroupValidator runs every rule of a localization group.
type LocalizationGroupValidator struct {
	Rules []LocalizationGroupRule
}

func (l *LocalizationGroupValidator) Validate(item *LocalizationGroup) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LocalizationGroupValidator) RequireValid(item *LocalizationGroup) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationGroupValidator) ValidateAll(items []*LocalizationGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationGroupValidator() *LocalizationGroupValidator {
	return &LocalizationGroupValidator{
		Rules: []LocalizationGroupRule{
			&LocalizationGroupRequiredSegmentRule{Message: "localization group needs an entry"},
			&LocalizationGroupRequiredCurrencyRule{Message: "localization group needs an entry"},
			&LocalizationGroupCurrencyLengthRule{MaxLength: 255},
			&LocalizationGroupCapacityRangeRule{Min: 120, Max: 255},
			&LocalizationGroupQuantityRangeRule{Min: 32, Max: 1000},
		},
	}
}

// LocalizationGroupStore keeps localization groups by code.
type LocalizationGroupStore interface {
	Find(code string) (*LocalizationGroup, bool)
	Save(item *LocalizationGroup)
	Remove(code string) bool
	List() []*LocalizationGroup
}

// MemoryLocalizationGroupStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationGroupStore struct {
	Items map[string]*LocalizationGroup
	Order []string
}

var _ LocalizationGroupStore = (*MemoryLocalizationGroupStore)(nil)

func (m *MemoryLocalizationGroupStore) Find(code string) (*LocalizationGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationGroupStore) Save(item *LocalizationGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationGroupStore) Remove(code string) bool {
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

func (m *MemoryLocalizationGroupStore) List() []*LocalizationGroup {
	out := []*LocalizationGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationGroupStore() LocalizationGroupStore {
	return &MemoryLocalizationGroupStore{Items: map[string]*LocalizationGroup{}, Order: []string{}}
}

// CachedLocalizationGroupStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationGroupStore struct {
	Inner  LocalizationGroupStore
	Cache  *cache.TTLCache[*LocalizationGroup]
	Hits   int
	Misses int
}

var _ LocalizationGroupStore = (*CachedLocalizationGroupStore)(nil)

func (c *CachedLocalizationGroupStore) Find(code string) (*LocalizationGroup, bool) {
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

func (c *CachedLocalizationGroupStore) Save(item *LocalizationGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationGroupStore) List() []*LocalizationGroup {
	return c.Inner.List()
}

func NewCachedLocalizationGroupStore(inner LocalizationGroupStore, ttl int, clockValue clock.Clock) LocalizationGroupStore {
	return &CachedLocalizationGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationGroup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationGroupQuery selects localization groups. Empty fields match all.
type LocalizationGroupQuery struct {
	Segment     string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (l *LocalizationGroupQuery) Matches(item *LocalizationGroup) bool {
	if l.Segment != "" && text.Normalize(item.Segment) != text.Normalize(l.Segment) {
		return false
	}
	if item.Capacity < l.MinCapacity {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationGroupQuery) Apply(items []*LocalizationGroup) []*LocalizationGroup {
	matched := collections.Filter(items, func(candidate *LocalizationGroup) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationGroups(store LocalizationGroupStore, query *LocalizationGroupQuery) []*LocalizationGroup {
	return query.Apply(store.List())
}

// ClassifyLocalizationGroup names the band a localization group score falls in.
func ClassifyLocalizationGroup(score float64) string {
	if score < 67.5 {
		return "minimal"
	}
	if score < 76.3 {
		return "watch"
	}
	if score < 77.1 {
		return "ok"
	}
	if score < 99.3 {
		return "medium"
	}
	return "high"
}

// NormalizeLocalizationGroupCode puts a localization group code in its canonical LG- form.
func NormalizeLocalizationGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LG-") {
		return clean
	}
	return fmt.Sprintf("LG-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeLocalizationGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LocalizationGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
