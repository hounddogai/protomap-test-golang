// Package draft holds the manual listing quality draft records of marketplace's listing quality work, and the
// rules, stores, and calculations around them.
package draft

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualListingQualityDraftStatus where a manual listing quality draft is in its life cycle.
type ManualListingQualityDraftStatus string

const (
	ManualListingQualityDraftStatusOpen     ManualListingQualityDraftStatus = "open"
	ManualListingQualityDraftStatusInReview ManualListingQualityDraftStatus = "in_review"
	ManualListingQualityDraftStatusResolved ManualListingQualityDraftStatus = "resolved"
	ManualListingQualityDraftStatusReopened ManualListingQualityDraftStatus = "reopened"
	ManualListingQualityDraftStatusArchived ManualListingQualityDraftStatus = "archived"
)

// ManualListingQualityDraft is the record of a manual listing quality draft and its current status.
type ManualListingQualityDraft struct {
	Code     string
	Label    string
	Cost     float64
	TaxCode  string
	Reviewer string
	Status   ManualListingQualityDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualListingQualityDraft) IsTerminal() bool {
	switch m.Status {
	case ManualListingQualityDraftStatusArchived:
		return true
	}
	return false
}

func (m *ManualListingQualityDraft) CanMoveTo(next ManualListingQualityDraftStatus) bool {
	switch m.Status {
	case ManualListingQualityDraftStatusOpen:
		switch next {
		case ManualListingQualityDraftStatusInReview, ManualListingQualityDraftStatusArchived:
			return true
		}
		return false
	case ManualListingQualityDraftStatusInReview:
		switch next {
		case ManualListingQualityDraftStatusResolved, ManualListingQualityDraftStatusArchived:
			return true
		}
		return false
	case ManualListingQualityDraftStatusResolved:
		return next == ManualListingQualityDraftStatusReopened || next == ManualListingQualityDraftStatusArchived
	case ManualListingQualityDraftStatusReopened:
		switch next {
		case ManualListingQualityDraftStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (m *ManualListingQualityDraft) MoveTo(next ManualListingQualityDraftStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual listing quality draft %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualListingQualityDraft) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", m.Code, m.Label)
}

func (m *ManualListingQualityDraft) MeasuredValue() float64 {
	return m.Cost
}

func (m *ManualListingQualityDraft) Copy() *ManualListingQualityDraft {
	return &ManualListingQualityDraft{
		Code:     m.Code,
		Label:    m.Label,
		Cost:     m.Cost,
		TaxCode:  m.TaxCode,
		Reviewer: m.Reviewer,
		Status:   m.Status,
	}
}

func (m *ManualListingQualityDraft) GroupKey() string {
	return text.Normalize(m.Label)
}

// NewManualListingQualityDraft starts a manual listing quality draft in status open.
func NewManualListingQualityDraft(code string, label string) *ManualListingQualityDraft {
	return &ManualListingQualityDraft{
		Code:     code,
		Label:    label,
		Cost:     0.0,
		TaxCode:  "",
		Reviewer: "",
		Status:   ManualListingQualityDraftStatusOpen,
	}
}

// ManualListingQualityDraftRule is a rule a manual listing quality draft must pass. Check returns its
// problems, or none.
type ManualListingQualityDraftRule interface {
	Check(item *ManualListingQualityDraft) []string
}

type ManualListingQualityDraftReviewerLengthRule struct {
	MaxLength int
}

var _ ManualListingQualityDraftRule = (*ManualListingQualityDraftReviewerLengthRule)(nil)

func (m *ManualListingQualityDraftReviewerLengthRule) Check(item *ManualListingQualityDraft) []string {
	size := len(item.Reviewer)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualListingQualityDraftCostRangeRule struct {
	Min float64
	Max float64
}

var _ ManualListingQualityDraftRule = (*ManualListingQualityDraftCostRangeRule)(nil)

func (m *ManualListingQualityDraftCostRangeRule) Check(item *ManualListingQualityDraft) []string {
	value := item.Cost
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, m.Max))
	}
	return problems
}

type ManualListingQualityDraftRequiredCodeRule struct {
	Message string
}

var _ ManualListingQualityDraftRule = (*ManualListingQualityDraftRequiredCodeRule)(nil)

func (m *ManualListingQualityDraftRequiredCodeRule) Check(item *ManualListingQualityDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualListingQualityDraftRequiredLabelRule struct {
	Message string
}

var _ ManualListingQualityDraftRule = (*ManualListingQualityDraftRequiredLabelRule)(nil)

func (m *ManualListingQualityDraftRequiredLabelRule) Check(item *ManualListingQualityDraft) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualListingQualityDraftValidator runs every rule of a manual listing quality draft.
type ManualListingQualityDraftValidator struct {
	Rules []ManualListingQualityDraftRule
}

func (m *ManualListingQualityDraftValidator) Validate(item *ManualListingQualityDraft) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualListingQualityDraftValidator) RequireValid(item *ManualListingQualityDraft) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualListingQualityDraftValidator) ValidateAll(items []*ManualListingQualityDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualListingQualityDraftValidator() *ManualListingQualityDraftValidator {
	return &ManualListingQualityDraftValidator{
		Rules: []ManualListingQualityDraftRule{
			&ManualListingQualityDraftReviewerLengthRule{MaxLength: 255},
			&ManualListingQualityDraftCostRangeRule{Min: 1.4, Max: 2189.5},
			&ManualListingQualityDraftRequiredCodeRule{Message: "manual listing quality draft needs an entry"},
			&ManualListingQualityDraftRequiredLabelRule{Message: "manual listing quality draft needs a value"},
		},
	}
}

// ManualListingQualityDraftStore keeps manual listing quality drafts by code.
type ManualListingQualityDraftStore interface {
	Find(code string) (*ManualListingQualityDraft, bool)
	Save(item *ManualListingQualityDraft)
	Remove(code string) bool
	List() []*ManualListingQualityDraft
}

// MemoryManualListingQualityDraftStore keeps records in memory, in the order they were first saved.
type MemoryManualListingQualityDraftStore struct {
	Items map[string]*ManualListingQualityDraft
	Order []string
}

var _ ManualListingQualityDraftStore = (*MemoryManualListingQualityDraftStore)(nil)

func (m *MemoryManualListingQualityDraftStore) Find(code string) (*ManualListingQualityDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualListingQualityDraftStore) Save(item *ManualListingQualityDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualListingQualityDraftStore) Remove(code string) bool {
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

func (m *MemoryManualListingQualityDraftStore) List() []*ManualListingQualityDraft {
	out := []*ManualListingQualityDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualListingQualityDraftStore() ManualListingQualityDraftStore {
	return &MemoryManualListingQualityDraftStore{
		Items: map[string]*ManualListingQualityDraft{},
		Order: []string{},
	}
}

// CachedManualListingQualityDraftStore serves reads from a short-lived cache in front of another store.
type CachedManualListingQualityDraftStore struct {
	Inner  ManualListingQualityDraftStore
	Cache  *cache.TTLCache[*ManualListingQualityDraft]
	Hits   int
	Misses int
}

var _ ManualListingQualityDraftStore = (*CachedManualListingQualityDraftStore)(nil)

func (c *CachedManualListingQualityDraftStore) Find(code string) (*ManualListingQualityDraft, bool) {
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

func (c *CachedManualListingQualityDraftStore) Save(item *ManualListingQualityDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualListingQualityDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualListingQualityDraftStore) List() []*ManualListingQualityDraft {
	return c.Inner.List()
}

func NewCachedManualListingQualityDraftStore(inner ManualListingQualityDraftStore, ttl int, clockValue clock.Clock) ManualListingQualityDraftStore {
	return &CachedManualListingQualityDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualListingQualityDraft](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualListingQualityDraftQuery selects manual listing quality drafts. Empty fields match all.
type ManualListingQualityDraftQuery struct {
	Label    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (m *ManualListingQualityDraftQuery) Matches(item *ManualListingQualityDraft) bool {
	if m.Label != "" && text.Normalize(item.Label) != text.Normalize(m.Label) {
		return false
	}
	if item.Cost < m.MinCost {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualListingQualityDraftQuery) Apply(items []*ManualListingQualityDraft) []*ManualListingQualityDraft {
	matched := collections.Filter(items, func(candidate *ManualListingQualityDraft) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualListingQualityDrafts(store ManualListingQualityDraftStore, query *ManualListingQualityDraftQuery) []*ManualListingQualityDraft {
	return query.Apply(store.List())
}

// ManualListingQualityDraftModifier is one step of the manual listing quality draft calculation.
type ManualListingQualityDraftModifier interface {
	Describe() string
	Adjust(item *ManualListingQualityDraft, value float64) float64
}

type ManualListingQualityDraftCostOffsetAdjuster struct {
	Weight float64
}

var _ ManualListingQualityDraftModifier = (*ManualListingQualityDraftCostOffsetAdjuster)(nil)

func (m *ManualListingQualityDraftCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", m.Weight)
}

func (m *ManualListingQualityDraftCostOffsetAdjuster) Adjust(item *ManualListingQualityDraft, value float64) float64 {
	return value + item.Cost*m.Weight
}

type LabelManualListingQualityDraftAdjuster struct {
	Factors map[string]float64
}

var _ ManualListingQualityDraftModifier = (*LabelManualListingQualityDraftAdjuster)(nil)

func (l *LabelManualListingQualityDraftAdjuster) Describe() string {
	return "by label"
}

func (l *LabelManualListingQualityDraftAdjuster) Adjust(item *ManualListingQualityDraft, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumManualListingQualityDraftAdjuster struct {
	Minimum float64
}

var _ ManualListingQualityDraftModifier = (*MinimumManualListingQualityDraftAdjuster)(nil)

func (m *MinimumManualListingQualityDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumManualListingQualityDraftAdjuster) Adjust(item *ManualListingQualityDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ManualListingQualityDraftEngine runs the manual listing quality draft steps in order and keeps a trace of
// each.
type ManualListingQualityDraftEngine struct {
	Steps   []ManualListingQualityDraftModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualListingQualityDraftEngine) Run(item *ManualListingQualityDraft) float64 {
	current := item.MeasuredValue()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *ManualListingQualityDraftEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualListingQualityDraftEngine) EvaluateAll(items []*ManualListingQualityDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultManualListingQualityDraftEngine() *ManualListingQualityDraftEngine {
	return &ManualListingQualityDraftEngine{
		Steps: []ManualListingQualityDraftModifier{
			&ManualListingQualityDraftCostOffsetAdjuster{Weight: 1.04},
			&LabelManualListingQualityDraftAdjuster{Factors: map[string]float64{"retail": 1.18}},
			&MinimumManualListingQualityDraftAdjuster{Minimum: 26.1},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 67157.1,
	}
}

// ManualListingQualityDraftManager moves manual listing quality drafts through their life cycle and keeps a
// journal of what it did.
type ManualListingQualityDraftManager struct {
	Store     ManualListingQualityDraftStore
	Validator *ManualListingQualityDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualListingQualityDraftEngine
}

func (m *ManualListingQualityDraftManager) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualListingQualityDraftManager) Open(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual listing quality draft %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualListingQualityDraftStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (m *ManualListingQualityDraftManager) Close(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual listing quality draft %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualListingQualityDraftStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (m *ManualListingQualityDraftManager) Quote(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual listing quality draft %v not found", code)
	}
	result := m.Engine.Run(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualListingQualityDraftManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualListingQualityDraftManager(store ManualListingQualityDraftStore, clockValue clock.Clock) *ManualListingQualityDraftManager {
	return &ManualListingQualityDraftManager{
		Store:     store,
		Validator: DefaultManualListingQualityDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualListingQualityDraftEngine(),
	}
}

// ProbeManualListingQualityDraft runs the default retry policy against a probe that succeeds late.
func ProbeManualListingQualityDraft() int {
	policy := retry.DefaultPolicy("manual-listing-quality-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ManualListingQualityDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func ManualListingQualityDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
