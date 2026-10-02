package window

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

// HandoffGroupStatus where a handoff group is in its life cycle.
type HandoffGroupStatus string

const (
	HandoffGroupStatusNew     HandoffGroupStatus = "new"
	HandoffGroupStatusQueued  HandoffGroupStatus = "queued"
	HandoffGroupStatusRunning HandoffGroupStatus = "running"
	HandoffGroupStatusDone    HandoffGroupStatus = "done"
	HandoffGroupStatusFailed  HandoffGroupStatus = "failed"
)

// HandoffGroup is a handoff group. Its code is unique within a tenant.
type HandoffGroup struct {
	Code         string
	Name         string
	Notes        string
	ContactEmail string
	OwnerID      string
	WindowDays   int
	Label        string
	Ratio        float64
	Budget       float64
	Priority     int
	Status       HandoffGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffGroup) IsTerminal() bool {
	switch h.Status {
	case HandoffGroupStatusFailed:
		return true
	}
	return false
}

func (h *HandoffGroup) CanMoveTo(next HandoffGroupStatus) bool {
	switch h.Status {
	case HandoffGroupStatusNew:
		switch next {
		case HandoffGroupStatusRunning, HandoffGroupStatusDone:
			return true
		}
		return false
	case HandoffGroupStatusQueued:
		return next == HandoffGroupStatusDone || next == HandoffGroupStatusFailed
	case HandoffGroupStatusRunning:
		return next == HandoffGroupStatusDone || next == HandoffGroupStatusFailed
	case HandoffGroupStatusDone:
		switch next {
		case HandoffGroupStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffGroup) MoveTo(next HandoffGroupStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff group %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoffGroup) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", h.Code, h.Name)
}

func (h *HandoffGroup) WeightedExposure() float64 {
	return math.Round(float64(h.Priority)*h.Ratio*100) / 100
}

func (h *HandoffGroup) Copy() *HandoffGroup {
	return &HandoffGroup{
		Code:         h.Code,
		Name:         h.Name,
		Notes:        h.Notes,
		ContactEmail: h.ContactEmail,
		OwnerID:      h.OwnerID,
		WindowDays:   h.WindowDays,
		Label:        h.Label,
		Ratio:        h.Ratio,
		Budget:       h.Budget,
		Priority:     h.Priority,
		Status:       h.Status,
	}
}

func (h *HandoffGroup) GroupKey() string {
	return text.Normalize(h.Name)
}

// NewHandoffGroup starts a handoff group in status new.
func NewHandoffGroup(code string, name string) *HandoffGroup {
	return &HandoffGroup{
		Code:         code,
		Name:         name,
		Notes:        "",
		ContactEmail: "",
		OwnerID:      "",
		WindowDays:   0,
		Label:        "",
		Ratio:        0.0,
		Budget:       0.0,
		Priority:     0,
		Status:       HandoffGroupStatusNew,
	}
}

// HandoffGroupRule is a rule a handoff group must pass. Check returns its problems, or none.
type HandoffGroupRule interface {
	Check(item *HandoffGroup) []string
}

type HandoffGroupRequiredNotesRule struct {
	Message string
}

var _ HandoffGroupRule = (*HandoffGroupRequiredNotesRule)(nil)

func (h *HandoffGroupRequiredNotesRule) Check(item *HandoffGroup) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffGroupRatioRangeRule struct {
	Min float64
	Max float64
}

var _ HandoffGroupRule = (*HandoffGroupRatioRangeRule)(nil)

func (h *HandoffGroupRatioRangeRule) Check(item *HandoffGroup) []string {
	value := item.Ratio
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoffGroupPriorityRangeRule struct {
	Min int
	Max int
}

var _ HandoffGroupRule = (*HandoffGroupPriorityRangeRule)(nil)

func (h *HandoffGroupPriorityRangeRule) Check(item *HandoffGroup) []string {
	value := item.Priority
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoffGroupRequiredContactEmailRule struct {
	Message string
}

var _ HandoffGroupRule = (*HandoffGroupRequiredContactEmailRule)(nil)

func (h *HandoffGroupRequiredContactEmailRule) Check(item *HandoffGroup) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoffGroupValidator runs every rule of a handoff group.
type HandoffGroupValidator struct {
	Rules []HandoffGroupRule
}

func (h *HandoffGroupValidator) Validate(item *HandoffGroup) []string {
	problems := []string{}
	for _, rule := range h.Rules {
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

func (h *HandoffGroupValidator) RequireValid(item *HandoffGroup) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffGroupValidator) ValidateAll(items []*HandoffGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffGroupValidator() *HandoffGroupValidator {
	return &HandoffGroupValidator{
		Rules: []HandoffGroupRule{
			&HandoffGroupRequiredNotesRule{Message: "handoff group needs a value"},
			&HandoffGroupRatioRangeRule{Min: 6.5, Max: 2058.6},
			&HandoffGroupPriorityRangeRule{Min: 32, Max: 80},
			&HandoffGroupRequiredContactEmailRule{Message: "handoff group needs this field"},
		},
	}
}

// HandoffGroupStore keeps handoff groups by code.
type HandoffGroupStore interface {
	Find(code string) (*HandoffGroup, bool)
	Save(item *HandoffGroup)
	Remove(code string) bool
	List() []*HandoffGroup
}

// MemoryHandoffGroupStore keeps records in memory, in the order they were first saved.
type MemoryHandoffGroupStore struct {
	Items map[string]*HandoffGroup
	Order []string
}

var _ HandoffGroupStore = (*MemoryHandoffGroupStore)(nil)

func (m *MemoryHandoffGroupStore) Find(code string) (*HandoffGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffGroupStore) Save(item *HandoffGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffGroupStore) Remove(code string) bool {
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

func (m *MemoryHandoffGroupStore) List() []*HandoffGroup {
	out := []*HandoffGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffGroupStore() HandoffGroupStore {
	return &MemoryHandoffGroupStore{Items: map[string]*HandoffGroup{}, Order: []string{}}
}

// CachedHandoffGroupStore serves reads from a short-lived cache in front of another store.
type CachedHandoffGroupStore struct {
	Inner  HandoffGroupStore
	Cache  *cache.TTLCache[*HandoffGroup]
	Hits   int
	Misses int
}

var _ HandoffGroupStore = (*CachedHandoffGroupStore)(nil)

func (c *CachedHandoffGroupStore) Find(code string) (*HandoffGroup, bool) {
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

func (c *CachedHandoffGroupStore) Save(item *HandoffGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffGroupStore) List() []*HandoffGroup {
	return c.Inner.List()
}

func NewCachedHandoffGroupStore(inner HandoffGroupStore, ttl int, clockValue clock.Clock) HandoffGroupStore {
	return &CachedHandoffGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffGroup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffGroupQuery selects handoff groups. Empty fields match all.
type HandoffGroupQuery struct {
	Name     string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (h *HandoffGroupQuery) Matches(item *HandoffGroup) bool {
	if h.Name != "" && text.Normalize(item.Name) != text.Normalize(h.Name) {
		return false
	}
	if item.Ratio < h.MinRatio {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffGroupQuery) Apply(items []*HandoffGroup) []*HandoffGroup {
	matched := collections.Filter(items, func(candidate *HandoffGroup) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffGroups(store HandoffGroupStore, query *HandoffGroupQuery) []*HandoffGroup {
	return query.Apply(store.List())
}

// HandoffGroupFactor is one step of the handoff group calculation.
type HandoffGroupFactor interface {
	Describe() string
	Adjust(item *HandoffGroup, value float64) float64
}

type TieredHandoffGroupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffGroupFactor = (*TieredHandoffGroupAdjuster)(nil)

func (thga *TieredHandoffGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thga.Bounds))
}

func (thga *TieredHandoffGroupAdjuster) Adjust(item *HandoffGroup, value float64) float64 {
	for index := range len(thga.Bounds) {
		if value <= thga.Bounds[index] && index < len(thga.Rates) {
			return value * thga.Rates[index]
		}
	}
	return value
}

type HandoffGroupWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ HandoffGroupFactor = (*HandoffGroupWindowDaysOffsetAdjuster)(nil)

func (h *HandoffGroupWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", h.Weight)
}

func (h *HandoffGroupWindowDaysOffsetAdjuster) Adjust(item *HandoffGroup, value float64) float64 {
	return value + float64(item.WindowDays)*h.Weight
}

type MinimumHandoffGroupAdjuster struct {
	Minimum float64
}

var _ HandoffGroupFactor = (*MinimumHandoffGroupAdjuster)(nil)

func (m *MinimumHandoffGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoffGroupAdjuster) Adjust(item *HandoffGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// HandoffGroupEngine runs the handoff group steps in order and keeps a trace of each.
type HandoffGroupEngine struct {
	Steps   []HandoffGroupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffGroupEngine) Run(item *HandoffGroup) float64 {
	current := item.WeightedExposure()
	h.Trace = []string{}
	for index := range len(h.Steps) {
		step := h.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			h.Trace = append(h.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < h.Floor {
		return h.Floor
	}
	if current > h.Ceiling {
		return h.Ceiling
	}
	return current
}

func (h *HandoffGroupEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffGroupEngine) EvaluateAll(items []*HandoffGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Run(item)
	}
	return results
}

func DefaultHandoffGroupEngine() *HandoffGroupEngine {
	return &HandoffGroupEngine{
		Steps: []HandoffGroupFactor{
			&TieredHandoffGroupAdjuster{Bounds: []float64{1074.0, 5660.0}, Rates: []float64{0.86, 0.84}},
			&HandoffGroupWindowDaysOffsetAdjuster{Weight: 1.77},
			&MinimumHandoffGroupAdjuster{Minimum: 12.8},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 61577.5,
	}
}

func HandoffGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.34
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func HandoffGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func MergeHandoffGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
