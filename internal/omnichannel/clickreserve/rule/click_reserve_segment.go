package rule

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClickReserveSegmentStatus where a click reserve segment is in its life cycle.
type ClickReserveSegmentStatus string

const (
	ClickReserveSegmentStatusOpen     ClickReserveSegmentStatus = "open"
	ClickReserveSegmentStatusInReview ClickReserveSegmentStatus = "in_review"
	ClickReserveSegmentStatusResolved ClickReserveSegmentStatus = "resolved"
	ClickReserveSegmentStatusReopened ClickReserveSegmentStatus = "reopened"
	ClickReserveSegmentStatusArchived ClickReserveSegmentStatus = "archived"
)

// ClickReserveSegment is a click reserve segment as the click reserve team keeps it.
type ClickReserveSegment struct {
	Code     string
	Title    string
	Maximum  float64
	Phone    string
	Name     string
	Version  int
	Checksum string
	Limit    int
	Status   ClickReserveSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveSegment) IsTerminal() bool {
	switch c.Status {
	case ClickReserveSegmentStatusArchived:
		return true
	}
	return false
}

func (c *ClickReserveSegment) CanMoveTo(next ClickReserveSegmentStatus) bool {
	switch c.Status {
	case ClickReserveSegmentStatusOpen:
		switch next {
		case ClickReserveSegmentStatusResolved:
			return true
		}
		return false
	case ClickReserveSegmentStatusInReview:
		switch next {
		case ClickReserveSegmentStatusReopened, ClickReserveSegmentStatusArchived:
			return true
		}
		return false
	case ClickReserveSegmentStatusResolved:
		return next == ClickReserveSegmentStatusReopened || next == ClickReserveSegmentStatusArchived
	case ClickReserveSegmentStatusReopened:
		switch next {
		case ClickReserveSegmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *ClickReserveSegment) MoveTo(next ClickReserveSegmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve segment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Version += 1
	return nil
}

func (c *ClickReserveSegment) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *ClickReserveSegment) EffectiveVolume() float64 {
	return math.Round(c.Maximum*float64(c.Version)*100) / 100
}

func (c *ClickReserveSegment) Copy() *ClickReserveSegment {
	return &ClickReserveSegment{
		Code:     c.Code,
		Title:    c.Title,
		Maximum:  c.Maximum,
		Phone:    c.Phone,
		Name:     c.Name,
		Version:  c.Version,
		Checksum: c.Checksum,
		Limit:    c.Limit,
		Status:   c.Status,
	}
}

func (c *ClickReserveSegment) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewClickReserveSegment starts a click reserve segment in status open.
func NewClickReserveSegment(code string, title string) *ClickReserveSegment {
	return &ClickReserveSegment{
		Code:     code,
		Title:    title,
		Maximum:  0.0,
		Phone:    "",
		Name:     "",
		Version:  0,
		Checksum: "",
		Limit:    0,
		Status:   ClickReserveSegmentStatusOpen,
	}
}

// ClickReserveSegmentRule is a rule a click reserve segment must pass. Check returns its problems, or none.
type ClickReserveSegmentRule interface {
	Check(item *ClickReserveSegment) []string
}

type ClickReserveSegmentRequiredPhoneRule struct {
	Message string
}

var _ ClickReserveSegmentRule = (*ClickReserveSegmentRequiredPhoneRule)(nil)

func (c *ClickReserveSegmentRequiredPhoneRule) Check(item *ClickReserveSegment) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveSegmentAllowedPhoneRule struct {
	Allowed []string
}

var _ ClickReserveSegmentRule = (*ClickReserveSegmentAllowedPhoneRule)(nil)

func (c *ClickReserveSegmentAllowedPhoneRule) Check(item *ClickReserveSegment) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Phone)) {
		return []string{fmt.Sprintf("phone %v is too long", item.Phone)}
	}
	return []string{}
}

type ClickReserveSegmentRequiredCodeRule struct {
	Message string
}

var _ ClickReserveSegmentRule = (*ClickReserveSegmentRequiredCodeRule)(nil)

func (c *ClickReserveSegmentRequiredCodeRule) Check(item *ClickReserveSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveSegmentCodeLengthRule struct {
	MaxLength int
}

var _ ClickReserveSegmentRule = (*ClickReserveSegmentCodeLengthRule)(nil)

func (c *ClickReserveSegmentCodeLengthRule) Check(item *ClickReserveSegment) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClickReserveSegmentValidator runs every rule of a click reserve segment.
type ClickReserveSegmentValidator struct {
	Rules []ClickReserveSegmentRule
}

func (c *ClickReserveSegmentValidator) Validate(item *ClickReserveSegment) []string {
	problems := []string{}
	for _, ruleValue := range c.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (c *ClickReserveSegmentValidator) RequireValid(item *ClickReserveSegment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveSegmentValidator) ValidateAll(items []*ClickReserveSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveSegmentValidator() *ClickReserveSegmentValidator {
	return &ClickReserveSegmentValidator{
		Rules: []ClickReserveSegmentRule{
			&ClickReserveSegmentRequiredPhoneRule{Message: "click reserve segment needs an entry"},
			&ClickReserveSegmentAllowedPhoneRule{Allowed: []string{"adaptive", "tiered"}},
			&ClickReserveSegmentRequiredCodeRule{Message: "click reserve segment needs an entry"},
			&ClickReserveSegmentCodeLengthRule{MaxLength: 80},
		},
	}
}

// ClickReserveSegmentStore keeps click reserve segments by code.
type ClickReserveSegmentStore interface {
	Find(code string) (*ClickReserveSegment, bool)
	Save(item *ClickReserveSegment)
	Remove(code string) bool
	List() []*ClickReserveSegment
}

// MemoryClickReserveSegmentStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveSegmentStore struct {
	Items map[string]*ClickReserveSegment
	Order []string
}

var _ ClickReserveSegmentStore = (*MemoryClickReserveSegmentStore)(nil)

func (m *MemoryClickReserveSegmentStore) Find(code string) (*ClickReserveSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveSegmentStore) Save(item *ClickReserveSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveSegmentStore) Remove(code string) bool {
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

func (m *MemoryClickReserveSegmentStore) List() []*ClickReserveSegment {
	out := []*ClickReserveSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveSegmentStore() ClickReserveSegmentStore {
	return &MemoryClickReserveSegmentStore{Items: map[string]*ClickReserveSegment{}, Order: []string{}}
}

// CachedClickReserveSegmentStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveSegmentStore struct {
	Inner  ClickReserveSegmentStore
	Cache  *cache.TTLCache[*ClickReserveSegment]
	Hits   int
	Misses int
}

var _ ClickReserveSegmentStore = (*CachedClickReserveSegmentStore)(nil)

func (c *CachedClickReserveSegmentStore) Find(code string) (*ClickReserveSegment, bool) {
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

func (c *CachedClickReserveSegmentStore) Save(item *ClickReserveSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveSegmentStore) List() []*ClickReserveSegment {
	return c.Inner.List()
}

func NewCachedClickReserveSegmentStore(inner ClickReserveSegmentStore, ttl int, clockValue clock.Clock) ClickReserveSegmentStore {
	return &CachedClickReserveSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveSegment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveSegmentQuery selects click reserve segments. Empty fields match all.
type ClickReserveSegmentQuery struct {
	Title      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (c *ClickReserveSegmentQuery) Matches(item *ClickReserveSegment) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Maximum < c.MinMaximum {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveSegmentQuery) Apply(items []*ClickReserveSegment) []*ClickReserveSegment {
	matched := collections.Filter(items, func(candidate *ClickReserveSegment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveSegments(store ClickReserveSegmentStore, query *ClickReserveSegmentQuery) []*ClickReserveSegment {
	return query.Apply(store.List())
}

// ClickReserveSegmentFactor is one step of the click reserve segment calculation.
type ClickReserveSegmentFactor interface {
	Describe() string
	Adjust(item *ClickReserveSegment, value float64) float64
}

type CapClickReserveSegmentAdjuster struct {
	Cap float64
}

var _ ClickReserveSegmentFactor = (*CapClickReserveSegmentAdjuster)(nil)

func (c *CapClickReserveSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClickReserveSegmentAdjuster) Adjust(item *ClickReserveSegment, value float64) float64 {
	return min(value, c.Cap)
}

type PercentClickReserveSegmentAdjuster struct {
	Percent float64
}

var _ ClickReserveSegmentFactor = (*PercentClickReserveSegmentAdjuster)(nil)

func (p *PercentClickReserveSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClickReserveSegmentAdjuster) Adjust(item *ClickReserveSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedClickReserveSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClickReserveSegmentFactor = (*FlaggedClickReserveSegmentAdjuster)(nil)

func (f *FlaggedClickReserveSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClickReserveSegmentAdjuster) Adjust(item *ClickReserveSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumClickReserveSegmentAdjuster struct {
	Minimum float64
}

var _ ClickReserveSegmentFactor = (*MinimumClickReserveSegmentAdjuster)(nil)

func (m *MinimumClickReserveSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClickReserveSegmentAdjuster) Adjust(item *ClickReserveSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ClickReserveSegmentEngine runs the click reserve segment steps in order and keeps a trace of each.
type ClickReserveSegmentEngine struct {
	Steps   []ClickReserveSegmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveSegmentEngine) Compute(item *ClickReserveSegment) float64 {
	current := item.EffectiveVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClickReserveSegmentEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveSegmentEngine) EvaluateAll(items []*ClickReserveSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultClickReserveSegmentEngine(flagsValue *flags.Registry) *ClickReserveSegmentEngine {
	return &ClickReserveSegmentEngine{
		Steps: []ClickReserveSegmentFactor{
			&CapClickReserveSegmentAdjuster{Cap: 13572.0},
			&PercentClickReserveSegmentAdjuster{Percent: 6.2},
			&FlaggedClickReserveSegmentAdjuster{
				Flags:   flagsValue,
				Flag:    "click-reserve-segment-batched",
				Percent: -4.2,
			},
			&MinimumClickReserveSegmentAdjuster{Minimum: 35.2},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 48013.6,
	}
}

// ProbeClickReserveSegment runs the default retry policy against a probe that succeeds late.
func ProbeClickReserveSegment() int {
	policy := retry.DefaultPolicy("click-reserve-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyClickReserveSegment names the band a click reserve segment score falls in.
func ClassifyClickReserveSegment(score float64) string {
	if score < 12.7 {
		return "minimal"
	}
	if score < 59.0 {
		return "watch"
	}
	if score < 98.1 {
		return "elevated"
	}
	return "critical"
}
