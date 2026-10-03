package journalsummary

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// JournalAdjustmentStatus where a journal adjustment is in its life cycle.
type JournalAdjustmentStatus string

const (
	JournalAdjustmentStatusOpen     JournalAdjustmentStatus = "open"
	JournalAdjustmentStatusInReview JournalAdjustmentStatus = "in_review"
	JournalAdjustmentStatusResolved JournalAdjustmentStatus = "resolved"
	JournalAdjustmentStatusReopened JournalAdjustmentStatus = "reopened"
	JournalAdjustmentStatusArchived JournalAdjustmentStatus = "archived"
)

// JournalAdjustment is the record of a journal adjustment and its current status.
type JournalAdjustment struct {
	Code       string
	Label      string
	Rate       float64
	Active     bool
	Brand      string
	Attributes map[string]string
	Pinned     bool
	Sequence   int
	Margin     float64
	Weight     float64
	Status     JournalAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalAdjustment) IsTerminal() bool {
	switch j.Status {
	case JournalAdjustmentStatusArchived:
		return true
	}
	return false
}

func (j *JournalAdjustment) CanMoveTo(next JournalAdjustmentStatus) bool {
	switch j.Status {
	case JournalAdjustmentStatusOpen:
		return next == JournalAdjustmentStatusResolved
	case JournalAdjustmentStatusInReview:
		switch next {
		case JournalAdjustmentStatusResolved:
			return true
		}
		return false
	case JournalAdjustmentStatusResolved:
		switch next {
		case JournalAdjustmentStatusReopened:
			return true
		}
		return false
	case JournalAdjustmentStatusReopened:
		switch next {
		case JournalAdjustmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (j *JournalAdjustment) MoveTo(next JournalAdjustmentStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal adjustment %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	return nil
}

func (j *JournalAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", j.Code, j.Label)
}

func (j *JournalAdjustment) Attribute(key string, fallback string) string {
	found, ok := j.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (j *JournalAdjustment) EffectiveValue() float64 {
	return math.Round(j.Rate*j.Weight*100) / 100
}

func (j *JournalAdjustment) Copy() *JournalAdjustment {
	return &JournalAdjustment{
		Code:       j.Code,
		Label:      j.Label,
		Rate:       j.Rate,
		Active:     j.Active,
		Brand:      j.Brand,
		Attributes: j.Attributes,
		Pinned:     j.Pinned,
		Sequence:   j.Sequence,
		Margin:     j.Margin,
		Weight:     j.Weight,
		Status:     j.Status,
	}
}

func (j *JournalAdjustment) GroupKey() string {
	return text.Normalize(j.Label)
}

// NewJournalAdjustment starts a journal adjustment in status open.
func NewJournalAdjustment(code string, label string) *JournalAdjustment {
	return &JournalAdjustment{
		Code:       code,
		Label:      label,
		Rate:       0.0,
		Active:     false,
		Brand:      "",
		Attributes: map[string]string{},
		Pinned:     false,
		Sequence:   0,
		Margin:     0.0,
		Weight:     0.0,
		Status:     JournalAdjustmentStatusOpen,
	}
}

// JournalAdjustmentRule is a rule a journal adjustment must pass. Check returns its problems, or none.
type JournalAdjustmentRule interface {
	Check(item *JournalAdjustment) []string
}

type JournalAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ JournalAdjustmentRule = (*JournalAdjustmentCodeLengthRule)(nil)

func (j *JournalAdjustmentCodeLengthRule) Check(item *JournalAdjustment) []string {
	size := len(item.Code)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalAdjustmentBrandLengthRule struct {
	MaxLength int
}

var _ JournalAdjustmentRule = (*JournalAdjustmentBrandLengthRule)(nil)

func (j *JournalAdjustmentBrandLengthRule) Check(item *JournalAdjustment) []string {
	size := len(item.Brand)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalAdjustmentLabelLengthRule struct {
	MaxLength int
}

var _ JournalAdjustmentRule = (*JournalAdjustmentLabelLengthRule)(nil)

func (j *JournalAdjustmentLabelLengthRule) Check(item *JournalAdjustment) []string {
	size := len(item.Label)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalAdjustmentRateRangeRule struct {
	Min float64
	Max float64
}

var _ JournalAdjustmentRule = (*JournalAdjustmentRateRangeRule)(nil)

func (j *JournalAdjustmentRateRangeRule) Check(item *JournalAdjustment) []string {
	value := item.Rate
	problems := []string{}
	if value < j.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, j.Min))
	}
	if value > j.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, j.Max))
	}
	return problems
}

type JournalAdjustmentRequiredLabelRule struct {
	Message string
}

var _ JournalAdjustmentRule = (*JournalAdjustmentRequiredLabelRule)(nil)

func (j *JournalAdjustmentRequiredLabelRule) Check(item *JournalAdjustment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{j.Message}
	}
	return []string{}
}

// JournalAdjustmentValidator runs every rule of a journal adjustment.
type JournalAdjustmentValidator struct {
	Rules []JournalAdjustmentRule
}

func (j *JournalAdjustmentValidator) Validate(item *JournalAdjustment) []string {
	problems := []string{}
	for _, rule := range j.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (j *JournalAdjustmentValidator) RequireValid(item *JournalAdjustment) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalAdjustmentValidator) ValidateAll(items []*JournalAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalAdjustmentValidator() *JournalAdjustmentValidator {
	return &JournalAdjustmentValidator{
		Rules: []JournalAdjustmentRule{
			&JournalAdjustmentCodeLengthRule{MaxLength: 1000},
			&JournalAdjustmentBrandLengthRule{MaxLength: 255},
			&JournalAdjustmentLabelLengthRule{MaxLength: 64},
			&JournalAdjustmentRateRangeRule{Min: 9.5, Max: 720.6},
			&JournalAdjustmentRequiredLabelRule{Message: "journal adjustment needs a value"},
		},
	}
}

// JournalAdjustmentStore keeps journal adjustments by code.
type JournalAdjustmentStore interface {
	Find(code string) (*JournalAdjustment, bool)
	Save(item *JournalAdjustment)
	Remove(code string) bool
	List() []*JournalAdjustment
}

// MemoryJournalAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryJournalAdjustmentStore struct {
	Items map[string]*JournalAdjustment
	Order []string
}

var _ JournalAdjustmentStore = (*MemoryJournalAdjustmentStore)(nil)

func (m *MemoryJournalAdjustmentStore) Find(code string) (*JournalAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalAdjustmentStore) Save(item *JournalAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryJournalAdjustmentStore) List() []*JournalAdjustment {
	out := []*JournalAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalAdjustmentStore() JournalAdjustmentStore {
	return &MemoryJournalAdjustmentStore{Items: map[string]*JournalAdjustment{}, Order: []string{}}
}

// CachedJournalAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedJournalAdjustmentStore struct {
	Inner  JournalAdjustmentStore
	Cache  *cache.TTLCache[*JournalAdjustment]
	Hits   int
	Misses int
}

var _ JournalAdjustmentStore = (*CachedJournalAdjustmentStore)(nil)

func (c *CachedJournalAdjustmentStore) Find(code string) (*JournalAdjustment, bool) {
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

func (c *CachedJournalAdjustmentStore) Save(item *JournalAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalAdjustmentStore) List() []*JournalAdjustment {
	return c.Inner.List()
}

func NewCachedJournalAdjustmentStore(inner JournalAdjustmentStore, ttl int, clockValue clock.Clock) JournalAdjustmentStore {
	return &CachedJournalAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalAdjustment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalAdjustmentQuery selects journal adjustments. Empty fields match all.
type JournalAdjustmentQuery struct {
	Label     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (j *JournalAdjustmentQuery) Matches(item *JournalAdjustment) bool {
	if j.Label != "" && text.Normalize(item.Label) != text.Normalize(j.Label) {
		return false
	}
	if item.Margin < j.MinMargin {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalAdjustmentQuery) Apply(items []*JournalAdjustment) []*JournalAdjustment {
	matched := collections.Filter(items, func(candidate *JournalAdjustment) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalAdjustments(store JournalAdjustmentStore, query *JournalAdjustmentQuery) []*JournalAdjustment {
	return query.Apply(store.List())
}

// JournalAdjustmentWorkflow moves journal adjustments through their life cycle and keeps a journal of what it
// did.
type JournalAdjustmentWorkflow struct {
	Store     JournalAdjustmentStore
	Validator *JournalAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (j *JournalAdjustmentWorkflow) note(message string) {
	j.Journal = append(j.Journal, fmt.Sprintf("%v %v", j.Clock.Now(), message))
}

func (j *JournalAdjustmentWorkflow) Open(code string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal adjustment %v not found", code)
	}
	if err := j.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(JournalAdjustmentStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (j *JournalAdjustmentWorkflow) Close(code string, reason string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal adjustment %v not found", code)
	}
	if item.IsTerminal() {
		j.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(JournalAdjustmentStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (j *JournalAdjustmentWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range j.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := j.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		j.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewJournalAdjustmentWorkflow(store JournalAdjustmentStore, clockValue clock.Clock) *JournalAdjustmentWorkflow {
	return &JournalAdjustmentWorkflow{
		Store:     store,
		Validator: DefaultJournalAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyJournalAdjustment names the band a journal adjustment score falls in.
func ClassifyJournalAdjustment(score float64) string {
	if score < 89.7 {
		return "minimal"
	}
	if score < 91.9 {
		return "medium"
	}
	return "ok"
}

func MergeJournalAdjustmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
