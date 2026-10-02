// Package milestone holds the handoff milestone records of omnichannel's handoff work, and the rules, stores,
// and calculations around them.
package milestone

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffMilestoneStatus where a handoff milestone is in its life cycle.
type HandoffMilestoneStatus string

const (
	HandoffMilestoneStatusProposed  HandoffMilestoneStatus = "proposed"
	HandoffMilestoneStatusApproved  HandoffMilestoneStatus = "approved"
	HandoffMilestoneStatusRejected  HandoffMilestoneStatus = "rejected"
	HandoffMilestoneStatusWithdrawn HandoffMilestoneStatus = "withdrawn"
)

// HandoffMilestone is the record of a handoff milestone and its current status.
type HandoffMilestone struct {
	Code         string
	Name         string
	Reviewer     string
	Threshold    float64
	ContactEmail string
	Source       string
	Status       HandoffMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffMilestone) IsTerminal() bool {
	switch h.Status {
	case HandoffMilestoneStatusWithdrawn:
		return true
	}
	return false
}

func (h *HandoffMilestone) CanMoveTo(next HandoffMilestoneStatus) bool {
	switch h.Status {
	case HandoffMilestoneStatusProposed:
		switch next {
		case HandoffMilestoneStatusApproved, HandoffMilestoneStatusWithdrawn:
			return true
		}
		return false
	case HandoffMilestoneStatusApproved:
		return next == HandoffMilestoneStatusRejected || next == HandoffMilestoneStatusWithdrawn
	case HandoffMilestoneStatusRejected:
		return next == HandoffMilestoneStatusWithdrawn
	}
	return false
}

func (h *HandoffMilestone) MoveTo(next HandoffMilestoneStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff milestone %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoffMilestone) Label() string {
	return fmt.Sprintf("%v [%v]", h.Code, h.Name)
}

func (h *HandoffMilestone) MeasuredValue() float64 {
	return h.Threshold
}

func (h *HandoffMilestone) Copy() *HandoffMilestone {
	return &HandoffMilestone{
		Code:         h.Code,
		Name:         h.Name,
		Reviewer:     h.Reviewer,
		Threshold:    h.Threshold,
		ContactEmail: h.ContactEmail,
		Source:       h.Source,
		Status:       h.Status,
	}
}

func (h *HandoffMilestone) GroupKey() string {
	return text.Normalize(h.Source)
}

// NewHandoffMilestone starts a handoff milestone in status proposed.
func NewHandoffMilestone(code string, name string) *HandoffMilestone {
	return &HandoffMilestone{
		Code:         code,
		Name:         name,
		Reviewer:     "",
		Threshold:    0.0,
		ContactEmail: "",
		Source:       "",
		Status:       HandoffMilestoneStatusProposed,
	}
}

// HandoffMilestoneRule is a rule a handoff milestone must pass. Check returns its problems, or none.
type HandoffMilestoneRule interface {
	Check(item *HandoffMilestone) []string
}

type HandoffMilestoneRequiredCodeRule struct {
	Message string
}

var _ HandoffMilestoneRule = (*HandoffMilestoneRequiredCodeRule)(nil)

func (h *HandoffMilestoneRequiredCodeRule) Check(item *HandoffMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffMilestoneRequiredReviewerRule struct {
	Message string
}

var _ HandoffMilestoneRule = (*HandoffMilestoneRequiredReviewerRule)(nil)

func (h *HandoffMilestoneRequiredReviewerRule) Check(item *HandoffMilestone) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffMilestoneAllowedSourceRule struct {
	Allowed []string
}

var _ HandoffMilestoneRule = (*HandoffMilestoneAllowedSourceRule)(nil)

func (h *HandoffMilestoneAllowedSourceRule) Check(item *HandoffMilestone) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is inconsistent", item.Source)}
	}
	return []string{}
}

type HandoffMilestoneReviewerLengthRule struct {
	MaxLength int
}

var _ HandoffMilestoneRule = (*HandoffMilestoneReviewerLengthRule)(nil)

func (h *HandoffMilestoneReviewerLengthRule) Check(item *HandoffMilestone) []string {
	size := len(item.Reviewer)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

// HandoffMilestoneValidator runs every rule of a handoff milestone.
type HandoffMilestoneValidator struct {
	Rules []HandoffMilestoneRule
}

func (h *HandoffMilestoneValidator) Validate(item *HandoffMilestone) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffMilestoneValidator) RequireValid(item *HandoffMilestone) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffMilestoneValidator) ValidateAll(items []*HandoffMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffMilestoneValidator() *HandoffMilestoneValidator {
	return &HandoffMilestoneValidator{
		Rules: []HandoffMilestoneRule{
			&HandoffMilestoneRequiredCodeRule{Message: "handoff milestone needs this field"},
			&HandoffMilestoneRequiredReviewerRule{Message: "handoff milestone needs an entry"},
			&HandoffMilestoneAllowedSourceRule{Allowed: []string{"regional", "strict"}},
			&HandoffMilestoneReviewerLengthRule{MaxLength: 86400},
		},
	}
}

// HandoffMilestoneStore keeps handoff milestones by code.
type HandoffMilestoneStore interface {
	Find(code string) (*HandoffMilestone, bool)
	Save(item *HandoffMilestone)
	Remove(code string) bool
	List() []*HandoffMilestone
}

// MemoryHandoffMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryHandoffMilestoneStore struct {
	Items map[string]*HandoffMilestone
	Order []string
}

var _ HandoffMilestoneStore = (*MemoryHandoffMilestoneStore)(nil)

func (m *MemoryHandoffMilestoneStore) Find(code string) (*HandoffMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffMilestoneStore) Save(item *HandoffMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffMilestoneStore) Remove(code string) bool {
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

func (m *MemoryHandoffMilestoneStore) List() []*HandoffMilestone {
	out := []*HandoffMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffMilestoneStore() HandoffMilestoneStore {
	return &MemoryHandoffMilestoneStore{Items: map[string]*HandoffMilestone{}, Order: []string{}}
}

// CachedHandoffMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedHandoffMilestoneStore struct {
	Inner  HandoffMilestoneStore
	Cache  *cache.TTLCache[*HandoffMilestone]
	Hits   int
	Misses int
}

var _ HandoffMilestoneStore = (*CachedHandoffMilestoneStore)(nil)

func (c *CachedHandoffMilestoneStore) Find(code string) (*HandoffMilestone, bool) {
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

func (c *CachedHandoffMilestoneStore) Save(item *HandoffMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffMilestoneStore) List() []*HandoffMilestone {
	return c.Inner.List()
}

func NewCachedHandoffMilestoneStore(inner HandoffMilestoneStore, ttl int, clockValue clock.Clock) HandoffMilestoneStore {
	return &CachedHandoffMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffMilestoneQuery selects handoff milestones. Empty fields match all.
type HandoffMilestoneQuery struct {
	Source       string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (h *HandoffMilestoneQuery) Matches(item *HandoffMilestone) bool {
	if h.Source != "" && text.Normalize(item.Source) != text.Normalize(h.Source) {
		return false
	}
	if item.Threshold < h.MinThreshold {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffMilestoneQuery) Apply(items []*HandoffMilestone) []*HandoffMilestone {
	matched := collections.Filter(items, func(candidate *HandoffMilestone) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffMilestones(store HandoffMilestoneStore, query *HandoffMilestoneQuery) []*HandoffMilestone {
	return query.Apply(store.List())
}

// HandoffMilestoneAdjuster is one step of the handoff milestone calculation.
type HandoffMilestoneAdjuster interface {
	Describe() string
	Adjust(item *HandoffMilestone, value float64) float64
}

type HandoffMilestoneThresholdOffsetAdjuster struct {
	Weight float64
}

var _ HandoffMilestoneAdjuster = (*HandoffMilestoneThresholdOffsetAdjuster)(nil)

func (h *HandoffMilestoneThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", h.Weight)
}

func (h *HandoffMilestoneThresholdOffsetAdjuster) Adjust(item *HandoffMilestone, value float64) float64 {
	return value + item.Threshold*h.Weight
}

type SourceHandoffMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ HandoffMilestoneAdjuster = (*SourceHandoffMilestoneAdjuster)(nil)

func (s *SourceHandoffMilestoneAdjuster) Describe() string {
	return "by source"
}

func (s *SourceHandoffMilestoneAdjuster) Adjust(item *HandoffMilestone, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapHandoffMilestoneAdjuster struct {
	Cap float64
}

var _ HandoffMilestoneAdjuster = (*CapHandoffMilestoneAdjuster)(nil)

func (c *CapHandoffMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoffMilestoneAdjuster) Adjust(item *HandoffMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type TieredHandoffMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffMilestoneAdjuster = (*TieredHandoffMilestoneAdjuster)(nil)

func (thma *TieredHandoffMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thma.Bounds))
}

func (thma *TieredHandoffMilestoneAdjuster) Adjust(item *HandoffMilestone, value float64) float64 {
	for index := range len(thma.Bounds) {
		if value <= thma.Bounds[index] && index < len(thma.Rates) {
			return value * thma.Rates[index]
		}
	}
	return value
}

type PercentHandoffMilestoneAdjuster struct {
	Percent float64
}

var _ HandoffMilestoneAdjuster = (*PercentHandoffMilestoneAdjuster)(nil)

func (p *PercentHandoffMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoffMilestoneAdjuster) Adjust(item *HandoffMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumHandoffMilestoneAdjuster struct {
	Minimum float64
}

var _ HandoffMilestoneAdjuster = (*MinimumHandoffMilestoneAdjuster)(nil)

func (m *MinimumHandoffMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoffMilestoneAdjuster) Adjust(item *HandoffMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// HandoffMilestoneEngine runs the handoff milestone steps in order and keeps a trace of each.
type HandoffMilestoneEngine struct {
	Steps   []HandoffMilestoneAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffMilestoneEngine) Price(item *HandoffMilestone) float64 {
	current := item.MeasuredValue()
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

func (h *HandoffMilestoneEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffMilestoneEngine) EvaluateAll(items []*HandoffMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Price(item)
	}
	return results
}

func DefaultHandoffMilestoneEngine() *HandoffMilestoneEngine {
	return &HandoffMilestoneEngine{
		Steps: []HandoffMilestoneAdjuster{
			&HandoffMilestoneThresholdOffsetAdjuster{Weight: 1.27},
			&SourceHandoffMilestoneAdjuster{Factors: map[string]float64{"north": 0.72}},
			&CapHandoffMilestoneAdjuster{Cap: 10390.0},
			&TieredHandoffMilestoneAdjuster{
				Bounds: []float64{1663.0, 2160.0, 7016.0},
				Rates:  []float64{1.12, 1.03, 0.92},
			},
			&PercentHandoffMilestoneAdjuster{Percent: -21.7},
			&MinimumHandoffMilestoneAdjuster{Minimum: 21.9},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 50946.4,
	}
}

// HandoffMilestoneView how screens and exports show a handoff milestone.
type HandoffMilestoneView struct {
	Code          string
	Name          string
	Reviewer      string
	ThresholdText string
	ContactEmail  string
	Source        string
	StatusLabel   string
}

func ToHandoffMilestoneView(item *HandoffMilestone) *HandoffMilestoneView {
	return &HandoffMilestoneView{
		Code:          item.Code,
		Name:          item.Name,
		Reviewer:      item.Reviewer,
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		ContactEmail:  item.ContactEmail,
		Source:        item.Source,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffMilestoneViews(items []*HandoffMilestone) []*HandoffMilestoneView {
	views := []*HandoffMilestoneView{}
	for _, item := range items {
		views = append(views, ToHandoffMilestoneView(item))
	}
	return views
}

func SumHandoffMilestoneView(view *HandoffMilestoneView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedThreshold, nil
}

// HandoffMilestoneManager moves handoff milestones through their life cycle and keeps a journal of what it
// did.
type HandoffMilestoneManager struct {
	Store     HandoffMilestoneStore
	Validator *HandoffMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoffMilestoneEngine
}

func (h *HandoffMilestoneManager) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoffMilestoneManager) Start(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff milestone %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoffMilestoneStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (h *HandoffMilestoneManager) Close(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff milestone %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoffMilestoneStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (h *HandoffMilestoneManager) Quote(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handoff milestone %v not found", code)
	}
	result := h.Engine.Price(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoffMilestoneManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := h.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		h.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewHandoffMilestoneManager(store HandoffMilestoneStore, clockValue clock.Clock) *HandoffMilestoneManager {
	return &HandoffMilestoneManager{
		Store:     store,
		Validator: DefaultHandoffMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoffMilestoneEngine(),
	}
}

func HandoffMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func HandoffMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.62
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
