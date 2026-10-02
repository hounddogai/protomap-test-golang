package preference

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

// RangeReviewRuleStatus where a range review rule is in its life cycle.
type RangeReviewRuleStatus string

const (
	RangeReviewRuleStatusCreated   RangeReviewRuleStatus = "created"
	RangeReviewRuleStatusValidated RangeReviewRuleStatus = "validated"
	RangeReviewRuleStatusPublished RangeReviewRuleStatus = "published"
	RangeReviewRuleStatusRetired   RangeReviewRuleStatus = "retired"
)

// RangeReviewRule is a range review rule as the range review team keeps it.
type RangeReviewRule struct {
	Code            string
	Name            string
	Margin          float64
	ReorderPoint    int
	DurationMinutes int
	Attempts        int
	Weight          float64
	Label           string
	Status          RangeReviewRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewRule) IsTerminal() bool {
	switch r.Status {
	case RangeReviewRuleStatusRetired:
		return true
	}
	return false
}

func (r *RangeReviewRule) CanMoveTo(next RangeReviewRuleStatus) bool {
	switch r.Status {
	case RangeReviewRuleStatusCreated:
		return next == RangeReviewRuleStatusValidated || next == RangeReviewRuleStatusPublished
	case RangeReviewRuleStatusValidated:
		return next == RangeReviewRuleStatusPublished || next == RangeReviewRuleStatusRetired
	case RangeReviewRuleStatusPublished:
		return next == RangeReviewRuleStatusRetired
	}
	return false
}

func (r *RangeReviewRule) MoveTo(next RangeReviewRuleStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review rule %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewRule) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Name)
}

func (r *RangeReviewRule) WeightedValue() float64 {
	return math.Round((float64(r.Attempts)+r.Margin)*100) / 100
}

func (r *RangeReviewRule) Copy() *RangeReviewRule {
	return &RangeReviewRule{
		Code:            r.Code,
		Name:            r.Name,
		Margin:          r.Margin,
		ReorderPoint:    r.ReorderPoint,
		DurationMinutes: r.DurationMinutes,
		Attempts:        r.Attempts,
		Weight:          r.Weight,
		Label:           r.Label,
		Status:          r.Status,
	}
}

func (r *RangeReviewRule) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRangeReviewRule starts a range review rule in status created.
func NewRangeReviewRule(code string, name string) *RangeReviewRule {
	return &RangeReviewRule{
		Code:            code,
		Name:            name,
		Margin:          0.0,
		ReorderPoint:    0,
		DurationMinutes: 0,
		Attempts:        0,
		Weight:          0.0,
		Label:           "",
		Status:          RangeReviewRuleStatusCreated,
	}
}

// RangeReviewRuleRule is a rule a range review rule must pass. Check returns its problems, or none.
type RangeReviewRuleRule interface {
	Check(item *RangeReviewRule) []string
}

type RangeReviewRuleCodePrefixRule struct {
	Prefix string
}

var _ RangeReviewRuleRule = (*RangeReviewRuleCodePrefixRule)(nil)

func (r *RangeReviewRuleCodePrefixRule) Check(item *RangeReviewRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RangeReviewRuleRequiredLabelRule struct {
	Message string
}

var _ RangeReviewRuleRule = (*RangeReviewRuleRequiredLabelRule)(nil)

func (r *RangeReviewRuleRequiredLabelRule) Check(item *RangeReviewRule) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewRuleMarginRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewRuleRule = (*RangeReviewRuleMarginRangeRule)(nil)

func (r *RangeReviewRuleMarginRangeRule) Check(item *RangeReviewRule) []string {
	value := item.Margin
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RangeReviewRuleNameLengthRule struct {
	MaxLength int
}

var _ RangeReviewRuleRule = (*RangeReviewRuleNameLengthRule)(nil)

func (r *RangeReviewRuleNameLengthRule) Check(item *RangeReviewRule) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewRuleLabelLengthRule struct {
	MaxLength int
}

var _ RangeReviewRuleRule = (*RangeReviewRuleLabelLengthRule)(nil)

func (r *RangeReviewRuleLabelLengthRule) Check(item *RangeReviewRule) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RangeReviewRuleValidator runs every rule of a range review rule.
type RangeReviewRuleValidator struct {
	Rules []RangeReviewRuleRule
}

func (r *RangeReviewRuleValidator) Validate(item *RangeReviewRule) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewRuleValidator) RequireValid(item *RangeReviewRule) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewRuleValidator) ValidateAll(items []*RangeReviewRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewRuleValidator() *RangeReviewRuleValidator {
	return &RangeReviewRuleValidator{
		Rules: []RangeReviewRuleRule{
			&RangeReviewRuleCodePrefixRule{Prefix: "Q"},
			&RangeReviewRuleRequiredLabelRule{Message: "range review rule needs an entry"},
			&RangeReviewRuleMarginRangeRule{Min: 0.4, Max: 999.8},
			&RangeReviewRuleNameLengthRule{MaxLength: 32},
			&RangeReviewRuleLabelLengthRule{MaxLength: 86400},
		},
	}
}

// RangeReviewRuleStore keeps range review rules by code.
type RangeReviewRuleStore interface {
	Find(code string) (*RangeReviewRule, bool)
	Save(item *RangeReviewRule)
	Remove(code string) bool
	List() []*RangeReviewRule
}

// MemoryRangeReviewRuleStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewRuleStore struct {
	Items map[string]*RangeReviewRule
	Order []string
}

var _ RangeReviewRuleStore = (*MemoryRangeReviewRuleStore)(nil)

func (m *MemoryRangeReviewRuleStore) Find(code string) (*RangeReviewRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewRuleStore) Save(item *RangeReviewRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewRuleStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewRuleStore) List() []*RangeReviewRule {
	out := []*RangeReviewRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewRuleStore() RangeReviewRuleStore {
	return &MemoryRangeReviewRuleStore{Items: map[string]*RangeReviewRule{}, Order: []string{}}
}

// CachedRangeReviewRuleStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewRuleStore struct {
	Inner  RangeReviewRuleStore
	Cache  *cache.TTLCache[*RangeReviewRule]
	Hits   int
	Misses int
}

var _ RangeReviewRuleStore = (*CachedRangeReviewRuleStore)(nil)

func (c *CachedRangeReviewRuleStore) Find(code string) (*RangeReviewRule, bool) {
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

func (c *CachedRangeReviewRuleStore) Save(item *RangeReviewRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewRuleStore) List() []*RangeReviewRule {
	return c.Inner.List()
}

func NewCachedRangeReviewRuleStore(inner RangeReviewRuleStore, ttl int, clockValue clock.Clock) RangeReviewRuleStore {
	return &CachedRangeReviewRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewRule](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewRuleQuery selects range review rules. Empty fields match all.
type RangeReviewRuleQuery struct {
	Name               string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (r *RangeReviewRuleQuery) Matches(item *RangeReviewRule) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.DurationMinutes < r.MinDurationMinutes {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewRuleQuery) Apply(items []*RangeReviewRule) []*RangeReviewRule {
	matched := collections.Filter(items, func(candidate *RangeReviewRule) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewRules(store RangeReviewRuleStore, query *RangeReviewRuleQuery) []*RangeReviewRule {
	return query.Apply(store.List())
}

func RangeReviewRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ClassifyRangeReviewRule names the band a range review rule score falls in.
func ClassifyRangeReviewRule(score float64) string {
	if score < 62.7 {
		return "critical"
	}
	if score < 98.7 {
		return "ok"
	}
	return "watch"
}
