package policy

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

// ClearanceSegmentStatus where a clearance segment is in its life cycle.
type ClearanceSegmentStatus string

const (
	ClearanceSegmentStatusPlanned    ClearanceSegmentStatus = "planned"
	ClearanceSegmentStatusScheduled  ClearanceSegmentStatus = "scheduled"
	ClearanceSegmentStatusInProgress ClearanceSegmentStatus = "in_progress"
	ClearanceSegmentStatusCompleted  ClearanceSegmentStatus = "completed"
	ClearanceSegmentStatusCancelled  ClearanceSegmentStatus = "cancelled"
)

// ClearanceSegment is one clearance segment, with what the planners need to act on it.
type ClearanceSegment struct {
	Code            string
	Title           string
	Timezone        string
	MarginRate      float64
	UpdatedAt       int
	UnitPrice       float64
	EndsAt          int
	DurationMinutes int
	Status          ClearanceSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceSegment) IsTerminal() bool {
	switch c.Status {
	case ClearanceSegmentStatusCancelled:
		return true
	}
	return false
}

func (c *ClearanceSegment) CanMoveTo(next ClearanceSegmentStatus) bool {
	switch c.Status {
	case ClearanceSegmentStatusPlanned:
		return next == ClearanceSegmentStatusScheduled || next == ClearanceSegmentStatusInProgress
	case ClearanceSegmentStatusScheduled:
		return next == ClearanceSegmentStatusInProgress || next == ClearanceSegmentStatusCompleted
	case ClearanceSegmentStatusInProgress:
		return next == ClearanceSegmentStatusCompleted || next == ClearanceSegmentStatusCancelled
	case ClearanceSegmentStatusCompleted:
		return next == ClearanceSegmentStatusCancelled
	}
	return false
}

func (c *ClearanceSegment) MoveTo(next ClearanceSegmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance segment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *ClearanceSegment) Label() string {
	return fmt.Sprintf("%v %v", "clearance segment", c.Code)
}

func (c *ClearanceSegment) NetVolume() float64 {
	return math.Round(float64(c.EndsAt)*c.MarginRate*100) / 100
}

func (c *ClearanceSegment) Copy() *ClearanceSegment {
	return &ClearanceSegment{
		Code:            c.Code,
		Title:           c.Title,
		Timezone:        c.Timezone,
		MarginRate:      c.MarginRate,
		UpdatedAt:       c.UpdatedAt,
		UnitPrice:       c.UnitPrice,
		EndsAt:          c.EndsAt,
		DurationMinutes: c.DurationMinutes,
		Status:          c.Status,
	}
}

func (c *ClearanceSegment) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewClearanceSegment starts a clearance segment in status planned.
func NewClearanceSegment(code string, title string) *ClearanceSegment {
	return &ClearanceSegment{
		Code:            code,
		Title:           title,
		Timezone:        "",
		MarginRate:      0.0,
		UpdatedAt:       0,
		UnitPrice:       0.0,
		EndsAt:          0,
		DurationMinutes: 0,
		Status:          ClearanceSegmentStatusPlanned,
	}
}

// ClearanceSegmentRule is a rule a clearance segment must pass. Check returns its problems, or none.
type ClearanceSegmentRule interface {
	Check(item *ClearanceSegment) []string
}

type ClearanceSegmentUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ClearanceSegmentRule = (*ClearanceSegmentUnitPriceRangeRule)(nil)

func (c *ClearanceSegmentUnitPriceRangeRule) Check(item *ClearanceSegment) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, c.Max))
	}
	return problems
}

type ClearanceSegmentRequiredCodeRule struct {
	Message string
}

var _ ClearanceSegmentRule = (*ClearanceSegmentRequiredCodeRule)(nil)

func (c *ClearanceSegmentRequiredCodeRule) Check(item *ClearanceSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceSegmentCodePrefixRule struct {
	Prefix string
}

var _ ClearanceSegmentRule = (*ClearanceSegmentCodePrefixRule)(nil)

func (c *ClearanceSegmentCodePrefixRule) Check(item *ClearanceSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ClearanceSegmentRequiredTimezoneRule struct {
	Message string
}

var _ ClearanceSegmentRule = (*ClearanceSegmentRequiredTimezoneRule)(nil)

func (c *ClearanceSegmentRequiredTimezoneRule) Check(item *ClearanceSegment) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceSegmentTitleLengthRule struct {
	MaxLength int
}

var _ ClearanceSegmentRule = (*ClearanceSegmentTitleLengthRule)(nil)

func (c *ClearanceSegmentTitleLengthRule) Check(item *ClearanceSegment) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceSegmentRequiredTitleRule struct {
	Message string
}

var _ ClearanceSegmentRule = (*ClearanceSegmentRequiredTitleRule)(nil)

func (c *ClearanceSegmentRequiredTitleRule) Check(item *ClearanceSegment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ClearanceSegmentValidator runs every rule of a clearance segment.
type ClearanceSegmentValidator struct {
	Rules []ClearanceSegmentRule
}

func (c *ClearanceSegmentValidator) Validate(item *ClearanceSegment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClearanceSegmentValidator) RequireValid(item *ClearanceSegment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceSegmentValidator) ValidateAll(items []*ClearanceSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceSegmentValidator() *ClearanceSegmentValidator {
	return &ClearanceSegmentValidator{
		Rules: []ClearanceSegmentRule{
			&ClearanceSegmentUnitPriceRangeRule{Min: 4.1, Max: 1890.1},
			&ClearanceSegmentRequiredCodeRule{Message: "clearance segment needs an entry"},
			&ClearanceSegmentCodePrefixRule{Prefix: "REF"},
			&ClearanceSegmentRequiredTimezoneRule{Message: "clearance segment needs an entry"},
			&ClearanceSegmentTitleLengthRule{MaxLength: 32},
			&ClearanceSegmentRequiredTitleRule{Message: "clearance segment needs a value"},
		},
	}
}

// ClearanceSegmentStore keeps clearance segments by code.
type ClearanceSegmentStore interface {
	Find(code string) (*ClearanceSegment, bool)
	Save(item *ClearanceSegment)
	Remove(code string) bool
	List() []*ClearanceSegment
}

// MemoryClearanceSegmentStore keeps records in memory, in the order they were first saved.
type MemoryClearanceSegmentStore struct {
	Items map[string]*ClearanceSegment
	Order []string
}

var _ ClearanceSegmentStore = (*MemoryClearanceSegmentStore)(nil)

func (m *MemoryClearanceSegmentStore) Find(code string) (*ClearanceSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearanceSegmentStore) Save(item *ClearanceSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearanceSegmentStore) Remove(code string) bool {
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

func (m *MemoryClearanceSegmentStore) List() []*ClearanceSegment {
	out := []*ClearanceSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearanceSegmentStore() ClearanceSegmentStore {
	return &MemoryClearanceSegmentStore{Items: map[string]*ClearanceSegment{}, Order: []string{}}
}

// CachedClearanceSegmentStore serves reads from a short-lived cache in front of another store.
type CachedClearanceSegmentStore struct {
	Inner  ClearanceSegmentStore
	Cache  *cache.TTLCache[*ClearanceSegment]
	Hits   int
	Misses int
}

var _ ClearanceSegmentStore = (*CachedClearanceSegmentStore)(nil)

func (c *CachedClearanceSegmentStore) Find(code string) (*ClearanceSegment, bool) {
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

func (c *CachedClearanceSegmentStore) Save(item *ClearanceSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearanceSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearanceSegmentStore) List() []*ClearanceSegment {
	return c.Inner.List()
}

func NewCachedClearanceSegmentStore(inner ClearanceSegmentStore, ttl int, clockValue clock.Clock) ClearanceSegmentStore {
	return &CachedClearanceSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearanceSegment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearanceSegmentQuery selects clearance segments. Empty fields match all.
type ClearanceSegmentQuery struct {
	Title        string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (c *ClearanceSegmentQuery) Matches(item *ClearanceSegment) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.UnitPrice < c.MinUnitPrice {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClearanceSegmentQuery) Apply(items []*ClearanceSegment) []*ClearanceSegment {
	matched := collections.Filter(items, func(candidate *ClearanceSegment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearanceSegments(store ClearanceSegmentStore, query *ClearanceSegmentQuery) []*ClearanceSegment {
	return query.Apply(store.List())
}

// NormalizeClearanceSegmentCode puts a clearance segment code in its canonical CS- form.
func NormalizeClearanceSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CS-") {
		return clean
	}
	return fmt.Sprintf("CS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyClearanceSegment names the band a clearance segment score falls in.
func ClassifyClearanceSegment(score float64) string {
	if score < 10.0 {
		return "minimal"
	}
	if score < 68.2 {
		return "medium"
	}
	if score < 83.8 {
		return "low"
	}
	return "high"
}

func ClearanceSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func ClearanceSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.88
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
