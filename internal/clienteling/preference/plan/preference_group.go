package plan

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

// PreferenceGroupStatus where a preference group is in its life cycle.
type PreferenceGroupStatus string

const (
	PreferenceGroupStatusPlanned    PreferenceGroupStatus = "planned"
	PreferenceGroupStatusScheduled  PreferenceGroupStatus = "scheduled"
	PreferenceGroupStatusInProgress PreferenceGroupStatus = "in_progress"
	PreferenceGroupStatusCompleted  PreferenceGroupStatus = "completed"
	PreferenceGroupStatusCancelled  PreferenceGroupStatus = "cancelled"
)

// PreferenceGroup is one preference group, with what the planners need to act on it.
type PreferenceGroup struct {
	Code            string
	Title           string
	ListPrice       float64
	Revision        int
	Label           string
	Region          string
	DurationMinutes int
	Country         string
	Tags            []string
	Channel         string
	Status          PreferenceGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceGroup) IsTerminal() bool {
	switch p.Status {
	case PreferenceGroupStatusCancelled:
		return true
	}
	return false
}

func (p *PreferenceGroup) CanMoveTo(next PreferenceGroupStatus) bool {
	switch p.Status {
	case PreferenceGroupStatusPlanned:
		switch next {
		case PreferenceGroupStatusInProgress, PreferenceGroupStatusCancelled:
			return true
		}
		return false
	case PreferenceGroupStatusScheduled:
		switch next {
		case PreferenceGroupStatusInProgress, PreferenceGroupStatusCancelled:
			return true
		}
		return false
	case PreferenceGroupStatusInProgress:
		return next == PreferenceGroupStatusCancelled
	case PreferenceGroupStatusCompleted:
		return next == PreferenceGroupStatusCancelled
	}
	return false
}

func (p *PreferenceGroup) MoveTo(next PreferenceGroupStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference group %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PreferenceGroup) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PreferenceGroup) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PreferenceGroup) AdjustedExposure() float64 {
	return math.Round((p.ListPrice+float64(p.Revision))*100) / 100
}

func (p *PreferenceGroup) Copy() *PreferenceGroup {
	return &PreferenceGroup{
		Code:            p.Code,
		Title:           p.Title,
		ListPrice:       p.ListPrice,
		Revision:        p.Revision,
		Label:           p.Label,
		Region:          p.Region,
		DurationMinutes: p.DurationMinutes,
		Country:         p.Country,
		Tags:            p.Tags,
		Channel:         p.Channel,
		Status:          p.Status,
	}
}

func (p *PreferenceGroup) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPreferenceGroup starts a preference group in status planned.
func NewPreferenceGroup(code string, title string) *PreferenceGroup {
	return &PreferenceGroup{
		Code:            code,
		Title:           title,
		ListPrice:       0.0,
		Revision:        0,
		Label:           "",
		Region:          "",
		DurationMinutes: 0,
		Country:         "",
		Tags:            []string{},
		Channel:         "",
		Status:          PreferenceGroupStatusPlanned,
	}
}

// PreferenceGroupRule is a rule a preference group must pass. Check returns its problems, or none.
type PreferenceGroupRule interface {
	Check(item *PreferenceGroup) []string
}

type PreferenceGroupDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ PreferenceGroupRule = (*PreferenceGroupDurationMinutesRangeRule)(nil)

func (p *PreferenceGroupDurationMinutesRangeRule) Check(item *PreferenceGroup) []string {
	value := item.DurationMinutes
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PreferenceGroupRequiredCodeRule struct {
	Message string
}

var _ PreferenceGroupRule = (*PreferenceGroupRequiredCodeRule)(nil)

func (p *PreferenceGroupRequiredCodeRule) Check(item *PreferenceGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceGroupCodeLengthRule struct {
	MaxLength int
}

var _ PreferenceGroupRule = (*PreferenceGroupCodeLengthRule)(nil)

func (p *PreferenceGroupCodeLengthRule) Check(item *PreferenceGroup) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceGroupRequiredRegionRule struct {
	Message string
}

var _ PreferenceGroupRule = (*PreferenceGroupRequiredRegionRule)(nil)

func (p *PreferenceGroupRequiredRegionRule) Check(item *PreferenceGroup) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceGroupTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ PreferenceGroupRule = (*PreferenceGroupTagsLimitRule)(nil)

func (p *PreferenceGroupTagsLimitRule) Check(item *PreferenceGroup) []string {
	problems := []string{}
	if len(item.Tags) > p.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), p.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(p.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type PreferenceGroupListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ PreferenceGroupRule = (*PreferenceGroupListPriceRangeRule)(nil)

func (p *PreferenceGroupListPriceRangeRule) Check(item *PreferenceGroup) []string {
	value := item.ListPrice
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PreferenceGroupValidator runs every rule of a preference group.
type PreferenceGroupValidator struct {
	Rules []PreferenceGroupRule
}

func (p *PreferenceGroupValidator) Validate(item *PreferenceGroup) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PreferenceGroupValidator) RequireValid(item *PreferenceGroup) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceGroupValidator) ValidateAll(items []*PreferenceGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceGroupValidator() *PreferenceGroupValidator {
	return &PreferenceGroupValidator{
		Rules: []PreferenceGroupRule{
			&PreferenceGroupDurationMinutesRangeRule{Min: 80, Max: 86400},
			&PreferenceGroupRequiredCodeRule{Message: "preference group needs a value"},
			&PreferenceGroupCodeLengthRule{MaxLength: 16},
			&PreferenceGroupRequiredRegionRule{Message: "preference group needs this field"},
			&PreferenceGroupTagsLimitRule{MaxCount: 32, Banned: []string{"fallback"}},
			&PreferenceGroupListPriceRangeRule{Min: 0.8, Max: 3726.8},
		},
	}
}

// PreferenceGroupStore keeps preference groups by code.
type PreferenceGroupStore interface {
	Find(code string) (*PreferenceGroup, bool)
	Save(item *PreferenceGroup)
	Remove(code string) bool
	List() []*PreferenceGroup
}

// MemoryPreferenceGroupStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceGroupStore struct {
	Items map[string]*PreferenceGroup
	Order []string
}

var _ PreferenceGroupStore = (*MemoryPreferenceGroupStore)(nil)

func (m *MemoryPreferenceGroupStore) Find(code string) (*PreferenceGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceGroupStore) Save(item *PreferenceGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceGroupStore) Remove(code string) bool {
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

func (m *MemoryPreferenceGroupStore) List() []*PreferenceGroup {
	out := []*PreferenceGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceGroupStore() PreferenceGroupStore {
	return &MemoryPreferenceGroupStore{Items: map[string]*PreferenceGroup{}, Order: []string{}}
}

// CachedPreferenceGroupStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceGroupStore struct {
	Inner  PreferenceGroupStore
	Cache  *cache.TTLCache[*PreferenceGroup]
	Hits   int
	Misses int
}

var _ PreferenceGroupStore = (*CachedPreferenceGroupStore)(nil)

func (c *CachedPreferenceGroupStore) Find(code string) (*PreferenceGroup, bool) {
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

func (c *CachedPreferenceGroupStore) Save(item *PreferenceGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceGroupStore) List() []*PreferenceGroup {
	return c.Inner.List()
}

func NewCachedPreferenceGroupStore(inner PreferenceGroupStore, ttl int, clockValue clock.Clock) PreferenceGroupStore {
	return &CachedPreferenceGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceGroup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceGroupQuery selects preference groups. Empty fields match all.
type PreferenceGroupQuery struct {
	Region       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (p *PreferenceGroupQuery) Matches(item *PreferenceGroup) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.ListPrice < p.MinListPrice {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceGroupQuery) Apply(items []*PreferenceGroup) []*PreferenceGroup {
	matched := collections.Filter(items, func(candidate *PreferenceGroup) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceGroups(store PreferenceGroupStore, query *PreferenceGroupQuery) []*PreferenceGroup {
	return query.Apply(store.List())
}

// NormalizePreferenceGroupCode puts a preference group code in its canonical PG- form.
func NormalizePreferenceGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PG-") {
		return clean
	}
	return fmt.Sprintf("PG-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PreferenceGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.96
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergePreferenceGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PreferenceGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
