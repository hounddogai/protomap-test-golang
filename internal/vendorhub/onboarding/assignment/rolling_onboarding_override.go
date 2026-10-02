package assignment

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingOnboardingOverrideStatus where a rolling onboarding override is in its life cycle.
type RollingOnboardingOverrideStatus string

const (
	RollingOnboardingOverrideStatusProposed  RollingOnboardingOverrideStatus = "proposed"
	RollingOnboardingOverrideStatusApproved  RollingOnboardingOverrideStatus = "approved"
	RollingOnboardingOverrideStatusRejected  RollingOnboardingOverrideStatus = "rejected"
	RollingOnboardingOverrideStatusWithdrawn RollingOnboardingOverrideStatus = "withdrawn"
)

// RollingOnboardingOverride is one rolling onboarding override, with what the planners need to act on it.
type RollingOnboardingOverride struct {
	Code      string
	Title     string
	BatchSize int
	Tags      []string
	Summary   string
	Status    RollingOnboardingOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingOnboardingOverride) IsTerminal() bool {
	switch r.Status {
	case RollingOnboardingOverrideStatusWithdrawn:
		return true
	}
	return false
}

func (r *RollingOnboardingOverride) CanMoveTo(next RollingOnboardingOverrideStatus) bool {
	switch r.Status {
	case RollingOnboardingOverrideStatusProposed:
		return next == RollingOnboardingOverrideStatusApproved
	case RollingOnboardingOverrideStatusApproved:
		switch next {
		case RollingOnboardingOverrideStatusWithdrawn:
			return true
		}
		return false
	case RollingOnboardingOverrideStatusRejected:
		switch next {
		case RollingOnboardingOverrideStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RollingOnboardingOverride) MoveTo(next RollingOnboardingOverrideStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling onboarding override %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingOnboardingOverride) Label() string {
	return fmt.Sprintf("%v %v", "rolling onboarding override", r.Code)
}

func (r *RollingOnboardingOverride) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RollingOnboardingOverride) MeasuredValue() float64 {
	return float64(r.BatchSize)
}

func (r *RollingOnboardingOverride) Copy() *RollingOnboardingOverride {
	return &RollingOnboardingOverride{
		Code:      r.Code,
		Title:     r.Title,
		BatchSize: r.BatchSize,
		Tags:      r.Tags,
		Summary:   r.Summary,
		Status:    r.Status,
	}
}

func (r *RollingOnboardingOverride) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRollingOnboardingOverride starts a rolling onboarding override in status proposed.
func NewRollingOnboardingOverride(code string, title string) *RollingOnboardingOverride {
	return &RollingOnboardingOverride{
		Code:      code,
		Title:     title,
		BatchSize: 0,
		Tags:      []string{},
		Summary:   "",
		Status:    RollingOnboardingOverrideStatusProposed,
	}
}

// RollingOnboardingOverrideRule is a rule a rolling onboarding override must pass. Check returns its
// problems, or none.
type RollingOnboardingOverrideRule interface {
	Check(item *RollingOnboardingOverride) []string
}

type RollingOnboardingOverrideRequiredTitleRule struct {
	Message string
}

var _ RollingOnboardingOverrideRule = (*RollingOnboardingOverrideRequiredTitleRule)(nil)

func (r *RollingOnboardingOverrideRequiredTitleRule) Check(item *RollingOnboardingOverride) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingOnboardingOverrideCodeLengthRule struct {
	MaxLength int
}

var _ RollingOnboardingOverrideRule = (*RollingOnboardingOverrideCodeLengthRule)(nil)

func (r *RollingOnboardingOverrideCodeLengthRule) Check(item *RollingOnboardingOverride) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingOnboardingOverrideRequiredCodeRule struct {
	Message string
}

var _ RollingOnboardingOverrideRule = (*RollingOnboardingOverrideRequiredCodeRule)(nil)

func (r *RollingOnboardingOverrideRequiredCodeRule) Check(item *RollingOnboardingOverride) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingOnboardingOverrideTitleLengthRule struct {
	MaxLength int
}

var _ RollingOnboardingOverrideRule = (*RollingOnboardingOverrideTitleLengthRule)(nil)

func (r *RollingOnboardingOverrideTitleLengthRule) Check(item *RollingOnboardingOverride) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingOnboardingOverrideTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ RollingOnboardingOverrideRule = (*RollingOnboardingOverrideTagsLimitRule)(nil)

func (r *RollingOnboardingOverrideTagsLimitRule) Check(item *RollingOnboardingOverride) []string {
	problems := []string{}
	if len(item.Tags) > r.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), r.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(r.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

// RollingOnboardingOverrideValidator runs every rule of a rolling onboarding override.
type RollingOnboardingOverrideValidator struct {
	Rules []RollingOnboardingOverrideRule
}

func (r *RollingOnboardingOverrideValidator) Validate(item *RollingOnboardingOverride) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingOnboardingOverrideValidator) RequireValid(item *RollingOnboardingOverride) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingOnboardingOverrideValidator) ValidateAll(items []*RollingOnboardingOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingOnboardingOverrideValidator() *RollingOnboardingOverrideValidator {
	return &RollingOnboardingOverrideValidator{
		Rules: []RollingOnboardingOverrideRule{
			&RollingOnboardingOverrideRequiredTitleRule{Message: "rolling onboarding override needs a value"},
			&RollingOnboardingOverrideCodeLengthRule{MaxLength: 255},
			&RollingOnboardingOverrideRequiredCodeRule{Message: "rolling onboarding override needs an entry"},
			&RollingOnboardingOverrideTitleLengthRule{MaxLength: 120},
			&RollingOnboardingOverrideTagsLimitRule{MaxCount: 64, Banned: []string{"tiered", "capped"}},
		},
	}
}

// RollingOnboardingOverrideStore keeps rolling onboarding overrides by code.
type RollingOnboardingOverrideStore interface {
	Find(code string) (*RollingOnboardingOverride, bool)
	Save(item *RollingOnboardingOverride)
	Remove(code string) bool
	List() []*RollingOnboardingOverride
}

// MemoryRollingOnboardingOverrideStore keeps records in memory, in the order they were first saved.
type MemoryRollingOnboardingOverrideStore struct {
	Items map[string]*RollingOnboardingOverride
	Order []string
}

var _ RollingOnboardingOverrideStore = (*MemoryRollingOnboardingOverrideStore)(nil)

func (m *MemoryRollingOnboardingOverrideStore) Find(code string) (*RollingOnboardingOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingOnboardingOverrideStore) Save(item *RollingOnboardingOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingOnboardingOverrideStore) Remove(code string) bool {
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

func (m *MemoryRollingOnboardingOverrideStore) List() []*RollingOnboardingOverride {
	out := []*RollingOnboardingOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingOnboardingOverrideStore() RollingOnboardingOverrideStore {
	return &MemoryRollingOnboardingOverrideStore{
		Items: map[string]*RollingOnboardingOverride{},
		Order: []string{},
	}
}

// CachedRollingOnboardingOverrideStore serves reads from a short-lived cache in front of another store.
type CachedRollingOnboardingOverrideStore struct {
	Inner  RollingOnboardingOverrideStore
	Cache  *cache.TTLCache[*RollingOnboardingOverride]
	Hits   int
	Misses int
}

var _ RollingOnboardingOverrideStore = (*CachedRollingOnboardingOverrideStore)(nil)

func (c *CachedRollingOnboardingOverrideStore) Find(code string) (*RollingOnboardingOverride, bool) {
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

func (c *CachedRollingOnboardingOverrideStore) Save(item *RollingOnboardingOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingOnboardingOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingOnboardingOverrideStore) List() []*RollingOnboardingOverride {
	return c.Inner.List()
}

func NewCachedRollingOnboardingOverrideStore(inner RollingOnboardingOverrideStore, ttl int, clockValue clock.Clock) RollingOnboardingOverrideStore {
	return &CachedRollingOnboardingOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingOnboardingOverride](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingOnboardingOverrideQuery selects rolling onboarding overrides. Empty fields match all.
type RollingOnboardingOverrideQuery struct {
	Title        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (r *RollingOnboardingOverrideQuery) Matches(item *RollingOnboardingOverride) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.BatchSize < r.MinBatchSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingOnboardingOverrideQuery) Apply(items []*RollingOnboardingOverride) []*RollingOnboardingOverride {
	matched := collections.Filter(items, func(candidate *RollingOnboardingOverride) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingOnboardingOverrides(store RollingOnboardingOverrideStore, query *RollingOnboardingOverrideQuery) []*RollingOnboardingOverride {
	return query.Apply(store.List())
}

func RollingOnboardingOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// NormalizeRollingOnboardingOverrideCode puts a rolling onboarding override code in its canonical ROO- form.
func NormalizeRollingOnboardingOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ROO-") {
		return clean
	}
	return fmt.Sprintf("ROO-%v", strings.ReplaceAll(clean, " ", "-"))
}
