package tier

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClickReserveAssignmentStatus where a click reserve assignment is in its life cycle.
type ClickReserveAssignmentStatus string

const (
	ClickReserveAssignmentStatusIdle     ClickReserveAssignmentStatus = "idle"
	ClickReserveAssignmentStatusWarming  ClickReserveAssignmentStatus = "warming"
	ClickReserveAssignmentStatusReady    ClickReserveAssignmentStatus = "ready"
	ClickReserveAssignmentStatusDraining ClickReserveAssignmentStatus = "draining"
	ClickReserveAssignmentStatusStopped  ClickReserveAssignmentStatus = "stopped"
)

// ClickReserveAssignment is one click reserve assignment, with what the planners need to act on it.
type ClickReserveAssignment struct {
	Code       string
	Name       string
	Attributes map[string]string
	Source     string
	Region     string
	Retries    int
	Quantity   int
	Archived   bool
	Summary    string
	Status     ClickReserveAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveAssignment) IsTerminal() bool {
	switch c.Status {
	case ClickReserveAssignmentStatusStopped:
		return true
	}
	return false
}

func (c *ClickReserveAssignment) CanMoveTo(next ClickReserveAssignmentStatus) bool {
	switch c.Status {
	case ClickReserveAssignmentStatusIdle:
		switch next {
		case ClickReserveAssignmentStatusWarming, ClickReserveAssignmentStatusDraining:
			return true
		}
		return false
	case ClickReserveAssignmentStatusWarming:
		return next == ClickReserveAssignmentStatusReady
	case ClickReserveAssignmentStatusReady:
		return next == ClickReserveAssignmentStatusDraining
	case ClickReserveAssignmentStatusDraining:
		switch next {
		case ClickReserveAssignmentStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (c *ClickReserveAssignment) MoveTo(next ClickReserveAssignmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve assignment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClickReserveAssignment) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *ClickReserveAssignment) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *ClickReserveAssignment) NetVolume() float64 {
	return math.Round((float64(c.Retries)+float64(c.Quantity))*100) / 100
}

func (c *ClickReserveAssignment) Copy() *ClickReserveAssignment {
	return &ClickReserveAssignment{
		Code:       c.Code,
		Name:       c.Name,
		Attributes: c.Attributes,
		Source:     c.Source,
		Region:     c.Region,
		Retries:    c.Retries,
		Quantity:   c.Quantity,
		Archived:   c.Archived,
		Summary:    c.Summary,
		Status:     c.Status,
	}
}

func (c *ClickReserveAssignment) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewClickReserveAssignment starts a click reserve assignment in status idle.
func NewClickReserveAssignment(code string, name string) *ClickReserveAssignment {
	return &ClickReserveAssignment{
		Code:       code,
		Name:       name,
		Attributes: map[string]string{},
		Source:     "",
		Region:     "",
		Retries:    0,
		Quantity:   0,
		Archived:   false,
		Summary:    "",
		Status:     ClickReserveAssignmentStatusIdle,
	}
}

// ClickReserveAssignmentRule is a rule a click reserve assignment must pass. Check returns its problems, or
// none.
type ClickReserveAssignmentRule interface {
	Check(item *ClickReserveAssignment) []string
}

type ClickReserveAssignmentArchivedGuardRule struct {
	Limit int
}

var _ ClickReserveAssignmentRule = (*ClickReserveAssignmentArchivedGuardRule)(nil)

func (c *ClickReserveAssignmentArchivedGuardRule) Check(item *ClickReserveAssignment) []string {
	if item.Archived && item.Retries > c.Limit {
		return []string{fmt.Sprintf("retries %v exceeds %v while archived", item.Retries, c.Limit)}
	}
	return []string{}
}

type ClickReserveAssignmentRequiredNameRule struct {
	Message string
}

var _ ClickReserveAssignmentRule = (*ClickReserveAssignmentRequiredNameRule)(nil)

func (c *ClickReserveAssignmentRequiredNameRule) Check(item *ClickReserveAssignment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveAssignmentRequiredRegionRule struct {
	Message string
}

var _ ClickReserveAssignmentRule = (*ClickReserveAssignmentRequiredRegionRule)(nil)

func (c *ClickReserveAssignmentRequiredRegionRule) Check(item *ClickReserveAssignment) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveAssignmentCodePrefixRule struct {
	Prefix string
}

var _ ClickReserveAssignmentRule = (*ClickReserveAssignmentCodePrefixRule)(nil)

func (c *ClickReserveAssignmentCodePrefixRule) Check(item *ClickReserveAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// ClickReserveAssignmentValidator runs every rule of a click reserve assignment.
type ClickReserveAssignmentValidator struct {
	Rules []ClickReserveAssignmentRule
}

func (c *ClickReserveAssignmentValidator) Validate(item *ClickReserveAssignment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *ClickReserveAssignmentValidator) RequireValid(item *ClickReserveAssignment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveAssignmentValidator) ValidateAll(items []*ClickReserveAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveAssignmentValidator() *ClickReserveAssignmentValidator {
	return &ClickReserveAssignmentValidator{
		Rules: []ClickReserveAssignmentRule{
			&ClickReserveAssignmentArchivedGuardRule{Limit: 32},
			&ClickReserveAssignmentRequiredNameRule{Message: "click reserve assignment needs an entry"},
			&ClickReserveAssignmentRequiredRegionRule{Message: "click reserve assignment needs an entry"},
			&ClickReserveAssignmentCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// ClickReserveAssignmentStore keeps click reserve assignments by code.
type ClickReserveAssignmentStore interface {
	Find(code string) (*ClickReserveAssignment, bool)
	Save(item *ClickReserveAssignment)
	Remove(code string) bool
	List() []*ClickReserveAssignment
}

// MemoryClickReserveAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveAssignmentStore struct {
	Items map[string]*ClickReserveAssignment
	Order []string
}

var _ ClickReserveAssignmentStore = (*MemoryClickReserveAssignmentStore)(nil)

func (m *MemoryClickReserveAssignmentStore) Find(code string) (*ClickReserveAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveAssignmentStore) Save(item *ClickReserveAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveAssignmentStore) Remove(code string) bool {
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

func (m *MemoryClickReserveAssignmentStore) List() []*ClickReserveAssignment {
	out := []*ClickReserveAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveAssignmentStore() ClickReserveAssignmentStore {
	return &MemoryClickReserveAssignmentStore{Items: map[string]*ClickReserveAssignment{}, Order: []string{}}
}

// CachedClickReserveAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveAssignmentStore struct {
	Inner  ClickReserveAssignmentStore
	Cache  *cache.TTLCache[*ClickReserveAssignment]
	Hits   int
	Misses int
}

var _ ClickReserveAssignmentStore = (*CachedClickReserveAssignmentStore)(nil)

func (c *CachedClickReserveAssignmentStore) Find(code string) (*ClickReserveAssignment, bool) {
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

func (c *CachedClickReserveAssignmentStore) Save(item *ClickReserveAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveAssignmentStore) List() []*ClickReserveAssignment {
	return c.Inner.List()
}

func NewCachedClickReserveAssignmentStore(inner ClickReserveAssignmentStore, ttl int, clockValue clock.Clock) ClickReserveAssignmentStore {
	return &CachedClickReserveAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveAssignment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveAssignmentQuery selects click reserve assignments. Empty fields match all.
type ClickReserveAssignmentQuery struct {
	Source      string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (c *ClickReserveAssignmentQuery) Matches(item *ClickReserveAssignment) bool {
	if c.Source != "" && text.Normalize(item.Source) != text.Normalize(c.Source) {
		return false
	}
	if item.Quantity < c.MinQuantity {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveAssignmentQuery) Apply(items []*ClickReserveAssignment) []*ClickReserveAssignment {
	matched := collections.Filter(items, func(candidate *ClickReserveAssignment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveAssignments(store ClickReserveAssignmentStore, query *ClickReserveAssignmentQuery) []*ClickReserveAssignment {
	return query.Apply(store.List())
}

func ClickReserveAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeClickReserveAssignment runs the default retry policy against a probe that succeeds late.
func ProbeClickReserveAssignment() int {
	policy := retry.DefaultPolicy("click-reserve-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ClickReserveAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.91
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClickReserveAssignmentBudgetFit counts how many amounts fit in a budget of 89510.0, in order.
func ClickReserveAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 89510.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
