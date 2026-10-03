package quota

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

// HandoverOverrideStatus where a handover override is in its life cycle.
type HandoverOverrideStatus string

const (
	HandoverOverrideStatusPlanned    HandoverOverrideStatus = "planned"
	HandoverOverrideStatusScheduled  HandoverOverrideStatus = "scheduled"
	HandoverOverrideStatusInProgress HandoverOverrideStatus = "in_progress"
	HandoverOverrideStatusCompleted  HandoverOverrideStatus = "completed"
	HandoverOverrideStatusCancelled  HandoverOverrideStatus = "cancelled"
)

// HandoverOverride is a handover override. Its code is unique within a tenant.
type HandoverOverride struct {
	Code        string
	Title       string
	Source      string
	Priority    int
	Tags        []string
	Checksum    string
	Reviewer    string
	ExternalRef string
	EndsAt      int
	Archived    bool
	Category    string
	Status      HandoverOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverOverride) IsTerminal() bool {
	switch h.Status {
	case HandoverOverrideStatusCancelled:
		return true
	}
	return false
}

func (h *HandoverOverride) CanMoveTo(next HandoverOverrideStatus) bool {
	switch h.Status {
	case HandoverOverrideStatusPlanned:
		switch next {
		case HandoverOverrideStatusScheduled:
			return true
		}
		return false
	case HandoverOverrideStatusScheduled:
		return next == HandoverOverrideStatusInProgress
	case HandoverOverrideStatusInProgress:
		switch next {
		case HandoverOverrideStatusCancelled:
			return true
		}
		return false
	case HandoverOverrideStatusCompleted:
		return next == HandoverOverrideStatusCancelled
	}
	return false
}

func (h *HandoverOverride) MoveTo(next HandoverOverrideStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover override %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.EndsAt = int(time.Now().Unix())
	return nil
}

func (h *HandoverOverride) Label() string {
	return fmt.Sprintf("%v (%v)", h.Code, h.Title)
}

func (h *HandoverOverride) HasTag(tag string) bool {
	for _, candidate := range h.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (h *HandoverOverride) ProjectedTotal() float64 {
	return math.Round((float64(h.EndsAt)-float64(h.Priority))*100) / 100
}

func (h *HandoverOverride) Copy() *HandoverOverride {
	return &HandoverOverride{
		Code:        h.Code,
		Title:       h.Title,
		Source:      h.Source,
		Priority:    h.Priority,
		Tags:        h.Tags,
		Checksum:    h.Checksum,
		Reviewer:    h.Reviewer,
		ExternalRef: h.ExternalRef,
		EndsAt:      h.EndsAt,
		Archived:    h.Archived,
		Category:    h.Category,
		Status:      h.Status,
	}
}

func (h *HandoverOverride) GroupKey() string {
	return text.Normalize(h.Source)
}

// NewHandoverOverride starts a handover override in status planned.
func NewHandoverOverride(code string, title string) *HandoverOverride {
	return &HandoverOverride{
		Code:        code,
		Title:       title,
		Source:      "",
		Priority:    0,
		Tags:        []string{},
		Checksum:    "",
		Reviewer:    "",
		ExternalRef: "",
		EndsAt:      0,
		Archived:    false,
		Category:    "",
		Status:      HandoverOverrideStatusPlanned,
	}
}

// HandoverOverrideRule is a rule a handover override must pass. Check returns its problems, or none.
type HandoverOverrideRule interface {
	Check(item *HandoverOverride) []string
}

type HandoverOverrideRequiredCodeRule struct {
	Message string
}

var _ HandoverOverrideRule = (*HandoverOverrideRequiredCodeRule)(nil)

func (h *HandoverOverrideRequiredCodeRule) Check(item *HandoverOverride) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverOverrideRequiredChecksumRule struct {
	Message string
}

var _ HandoverOverrideRule = (*HandoverOverrideRequiredChecksumRule)(nil)

func (h *HandoverOverrideRequiredChecksumRule) Check(item *HandoverOverride) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverOverrideEndsAtRangeRule struct {
	Min int
	Max int
}

var _ HandoverOverrideRule = (*HandoverOverrideEndsAtRangeRule)(nil)

func (h *HandoverOverrideEndsAtRangeRule) Check(item *HandoverOverride) []string {
	value := item.EndsAt
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, h.Max))
	}
	return problems
}

type HandoverOverrideAllowedReviewerRule struct {
	Allowed []string
}

var _ HandoverOverrideRule = (*HandoverOverrideAllowedReviewerRule)(nil)

func (h *HandoverOverrideAllowedReviewerRule) Check(item *HandoverOverride) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is expired", item.Reviewer)}
	}
	return []string{}
}

// HandoverOverrideValidator runs every rule of a handover override.
type HandoverOverrideValidator struct {
	Rules []HandoverOverrideRule
}

func (h *HandoverOverrideValidator) Validate(item *HandoverOverride) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoverOverrideValidator) RequireValid(item *HandoverOverride) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverOverrideValidator) ValidateAll(items []*HandoverOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverOverrideValidator() *HandoverOverrideValidator {
	return &HandoverOverrideValidator{
		Rules: []HandoverOverrideRule{
			&HandoverOverrideRequiredCodeRule{Message: "handover override needs an entry"},
			&HandoverOverrideRequiredChecksumRule{Message: "handover override needs this field"},
			&HandoverOverrideEndsAtRangeRule{Min: 1000, Max: 1000},
			&HandoverOverrideAllowedReviewerRule{Allowed: []string{"strict", "tiered"}},
		},
	}
}

// HandoverOverrideStore keeps handover overrides by code.
type HandoverOverrideStore interface {
	Find(code string) (*HandoverOverride, bool)
	Save(item *HandoverOverride)
	Remove(code string) bool
	List() []*HandoverOverride
}

// MemoryHandoverOverrideStore keeps records in memory, in the order they were first saved.
type MemoryHandoverOverrideStore struct {
	Items map[string]*HandoverOverride
	Order []string
}

var _ HandoverOverrideStore = (*MemoryHandoverOverrideStore)(nil)

func (m *MemoryHandoverOverrideStore) Find(code string) (*HandoverOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverOverrideStore) Save(item *HandoverOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverOverrideStore) Remove(code string) bool {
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

func (m *MemoryHandoverOverrideStore) List() []*HandoverOverride {
	out := []*HandoverOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverOverrideStore() HandoverOverrideStore {
	return &MemoryHandoverOverrideStore{Items: map[string]*HandoverOverride{}, Order: []string{}}
}

// CachedHandoverOverrideStore serves reads from a short-lived cache in front of another store.
type CachedHandoverOverrideStore struct {
	Inner  HandoverOverrideStore
	Cache  *cache.TTLCache[*HandoverOverride]
	Hits   int
	Misses int
}

var _ HandoverOverrideStore = (*CachedHandoverOverrideStore)(nil)

func (c *CachedHandoverOverrideStore) Find(code string) (*HandoverOverride, bool) {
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

func (c *CachedHandoverOverrideStore) Save(item *HandoverOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverOverrideStore) List() []*HandoverOverride {
	return c.Inner.List()
}

func NewCachedHandoverOverrideStore(inner HandoverOverrideStore, ttl int, clockValue clock.Clock) HandoverOverrideStore {
	return &CachedHandoverOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverOverride](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverOverrideQuery selects handover overrides. Empty fields match all.
type HandoverOverrideQuery struct {
	Source      string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (h *HandoverOverrideQuery) Matches(item *HandoverOverride) bool {
	if h.Source != "" && text.Normalize(item.Source) != text.Normalize(h.Source) {
		return false
	}
	if item.Priority < h.MinPriority {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverOverrideQuery) Apply(items []*HandoverOverride) []*HandoverOverride {
	matched := collections.Filter(items, func(candidate *HandoverOverride) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverOverrides(store HandoverOverrideStore, query *HandoverOverrideQuery) []*HandoverOverride {
	return query.Apply(store.List())
}

func HandoverOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.94
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyHandoverOverride names the band a handover override score falls in.
func ClassifyHandoverOverride(score float64) string {
	if score < 61.7 {
		return "elevated"
	}
	if score < 63.8 {
		return "critical"
	}
	if score < 71.2 {
		return "low"
	}
	return "watch"
}

func HandoverOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// HandoverOverrideBudgetFit counts how many amounts fit in a budget of 43886.0, in order.
func HandoverOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 43886.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
