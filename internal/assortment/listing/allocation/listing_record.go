package allocation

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

// ListingRecordStatus where a listing record is in its life cycle.
type ListingRecordStatus string

const (
	ListingRecordStatusPlanned    ListingRecordStatus = "planned"
	ListingRecordStatusScheduled  ListingRecordStatus = "scheduled"
	ListingRecordStatusInProgress ListingRecordStatus = "in_progress"
	ListingRecordStatusCompleted  ListingRecordStatus = "completed"
	ListingRecordStatusCancelled  ListingRecordStatus = "cancelled"
)

// ListingRecord is one listing record, with what the planners need to act on it.
type ListingRecord struct {
	Code     string
	Label    string
	Discount float64
	Segment  string
	Priority int
	Timezone string
	PackSize int
	Status   ListingRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingRecord) IsTerminal() bool {
	switch l.Status {
	case ListingRecordStatusCancelled:
		return true
	}
	return false
}

func (l *ListingRecord) CanMoveTo(next ListingRecordStatus) bool {
	switch l.Status {
	case ListingRecordStatusPlanned:
		switch next {
		case ListingRecordStatusScheduled, ListingRecordStatusInProgress:
			return true
		}
		return false
	case ListingRecordStatusScheduled:
		switch next {
		case ListingRecordStatusInProgress, ListingRecordStatusCancelled:
			return true
		}
		return false
	case ListingRecordStatusInProgress:
		return next == ListingRecordStatusCancelled
	case ListingRecordStatusCompleted:
		switch next {
		case ListingRecordStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (l *ListingRecord) MoveTo(next ListingRecordStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing record %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingRecord) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "listing record", l.Code)
}

func (l *ListingRecord) AdjustedExposure() float64 {
	return math.Round(float64(l.Priority)*float64(l.PackSize)*100) / 100
}

func (l *ListingRecord) Copy() *ListingRecord {
	return &ListingRecord{
		Code:     l.Code,
		Label:    l.Label,
		Discount: l.Discount,
		Segment:  l.Segment,
		Priority: l.Priority,
		Timezone: l.Timezone,
		PackSize: l.PackSize,
		Status:   l.Status,
	}
}

func (l *ListingRecord) GroupKey() string {
	return text.Normalize(l.Segment)
}

// NewListingRecord starts a listing record in status planned.
func NewListingRecord(code string, label string) *ListingRecord {
	return &ListingRecord{
		Code:     code,
		Label:    label,
		Discount: 0.0,
		Segment:  "",
		Priority: 0,
		Timezone: "",
		PackSize: 0,
		Status:   ListingRecordStatusPlanned,
	}
}

// ListingRecordRule is a rule a listing record must pass. Check returns its problems, or none.
type ListingRecordRule interface {
	Check(item *ListingRecord) []string
}

type ListingRecordRequiredSegmentRule struct {
	Message string
}

var _ ListingRecordRule = (*ListingRecordRequiredSegmentRule)(nil)

func (l *ListingRecordRequiredSegmentRule) Check(item *ListingRecord) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingRecordPackSizeRangeRule struct {
	Min int
	Max int
}

var _ ListingRecordRule = (*ListingRecordPackSizeRangeRule)(nil)

func (l *ListingRecordPackSizeRangeRule) Check(item *ListingRecord) []string {
	value := item.PackSize
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingRecordSegmentLengthRule struct {
	MaxLength int
}

var _ ListingRecordRule = (*ListingRecordSegmentLengthRule)(nil)

func (l *ListingRecordSegmentLengthRule) Check(item *ListingRecord) []string {
	size := len(item.Segment)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingRecordRequiredCodeRule struct {
	Message string
}

var _ ListingRecordRule = (*ListingRecordRequiredCodeRule)(nil)

func (l *ListingRecordRequiredCodeRule) Check(item *ListingRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingRecordRequiredLabelRule struct {
	Message string
}

var _ ListingRecordRule = (*ListingRecordRequiredLabelRule)(nil)

func (l *ListingRecordRequiredLabelRule) Check(item *ListingRecord) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingRecordValidator runs every rule of a listing record.
type ListingRecordValidator struct {
	Rules []ListingRecordRule
}

func (l *ListingRecordValidator) Validate(item *ListingRecord) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingRecordValidator) RequireValid(item *ListingRecord) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingRecordValidator) ValidateAll(items []*ListingRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingRecordValidator() *ListingRecordValidator {
	return &ListingRecordValidator{
		Rules: []ListingRecordRule{
			&ListingRecordRequiredSegmentRule{Message: "listing record needs an entry"},
			&ListingRecordPackSizeRangeRule{Min: 1000, Max: 86400},
			&ListingRecordSegmentLengthRule{MaxLength: 255},
			&ListingRecordRequiredCodeRule{Message: "listing record needs this field"},
			&ListingRecordRequiredLabelRule{Message: "listing record needs an entry"},
		},
	}
}

// ListingRecordStore keeps listing records by code.
type ListingRecordStore interface {
	Find(code string) (*ListingRecord, bool)
	Save(item *ListingRecord)
	Remove(code string) bool
	List() []*ListingRecord
}

// MemoryListingRecordStore keeps records in memory, in the order they were first saved.
type MemoryListingRecordStore struct {
	Items map[string]*ListingRecord
	Order []string
}

var _ ListingRecordStore = (*MemoryListingRecordStore)(nil)

func (m *MemoryListingRecordStore) Find(code string) (*ListingRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingRecordStore) Save(item *ListingRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingRecordStore) Remove(code string) bool {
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

func (m *MemoryListingRecordStore) List() []*ListingRecord {
	out := []*ListingRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingRecordStore() ListingRecordStore {
	return &MemoryListingRecordStore{Items: map[string]*ListingRecord{}, Order: []string{}}
}

// CachedListingRecordStore serves reads from a short-lived cache in front of another store.
type CachedListingRecordStore struct {
	Inner  ListingRecordStore
	Cache  *cache.TTLCache[*ListingRecord]
	Hits   int
	Misses int
}

var _ ListingRecordStore = (*CachedListingRecordStore)(nil)

func (c *CachedListingRecordStore) Find(code string) (*ListingRecord, bool) {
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

func (c *CachedListingRecordStore) Save(item *ListingRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingRecordStore) List() []*ListingRecord {
	return c.Inner.List()
}

func NewCachedListingRecordStore(inner ListingRecordStore, ttl int, clockValue clock.Clock) ListingRecordStore {
	return &CachedListingRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingRecord](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingRecordQuery selects listing records. Empty fields match all.
type ListingRecordQuery struct {
	Segment     string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (l *ListingRecordQuery) Matches(item *ListingRecord) bool {
	if l.Segment != "" && text.Normalize(item.Segment) != text.Normalize(l.Segment) {
		return false
	}
	if item.Discount < l.MinDiscount {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingRecordQuery) Apply(items []*ListingRecord) []*ListingRecord {
	matched := collections.Filter(items, func(candidate *ListingRecord) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingRecords(store ListingRecordStore, query *ListingRecordQuery) []*ListingRecord {
	return query.Apply(store.List())
}

// ListingRecordAdjuster is one step of the listing record calculation.
type ListingRecordAdjuster interface {
	Describe() string
	Adjust(item *ListingRecord, value float64) float64
}

type MinimumListingRecordAdjuster struct {
	Minimum float64
}

var _ ListingRecordAdjuster = (*MinimumListingRecordAdjuster)(nil)

func (m *MinimumListingRecordAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumListingRecordAdjuster) Adjust(item *ListingRecord, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingListingRecordAdjuster struct {
	Step float64
}

var _ ListingRecordAdjuster = (*RoundingListingRecordAdjuster)(nil)

func (r *RoundingListingRecordAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingRecordAdjuster) Adjust(item *ListingRecord, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type SegmentListingRecordAdjuster struct {
	Factors map[string]float64
}

var _ ListingRecordAdjuster = (*SegmentListingRecordAdjuster)(nil)

func (s *SegmentListingRecordAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentListingRecordAdjuster) Adjust(item *ListingRecord, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ListingRecordEngine runs the listing record steps in order and keeps a trace of each.
type ListingRecordEngine struct {
	Steps   []ListingRecordAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingRecordEngine) Run(item *ListingRecord) float64 {
	current := item.AdjustedExposure()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingRecordEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingRecordEngine) EvaluateAll(items []*ListingRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultListingRecordEngine() *ListingRecordEngine {
	return &ListingRecordEngine{
		Steps: []ListingRecordAdjuster{
			&MinimumListingRecordAdjuster{Minimum: 35.1},
			&RoundingListingRecordAdjuster{Step: 0.05},
			&SegmentListingRecordAdjuster{Factors: map[string]float64{"north": 0.83, "south": 0.86}},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 9134.7,
	}
}

// ListingRecordWorkflow moves listing records through their life cycle and keeps a journal of what it did.
type ListingRecordWorkflow struct {
	Store     ListingRecordStore
	Validator *ListingRecordValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingRecordEngine
}

func (l *ListingRecordWorkflow) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingRecordWorkflow) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing record %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingRecordStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (l *ListingRecordWorkflow) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing record %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingRecordStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (l *ListingRecordWorkflow) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing record %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingRecordWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewListingRecordWorkflow(store ListingRecordStore, clockValue clock.Clock) *ListingRecordWorkflow {
	return &ListingRecordWorkflow{
		Store:     store,
		Validator: DefaultListingRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingRecordEngine(),
	}
}

func ListingRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.82
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeListingRecordLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
