package exception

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

// ListingQualityRecordStatus where a listing quality record is in its life cycle.
type ListingQualityRecordStatus string

const (
	ListingQualityRecordStatusPlanned    ListingQualityRecordStatus = "planned"
	ListingQualityRecordStatusScheduled  ListingQualityRecordStatus = "scheduled"
	ListingQualityRecordStatusInProgress ListingQualityRecordStatus = "in_progress"
	ListingQualityRecordStatusCompleted  ListingQualityRecordStatus = "completed"
	ListingQualityRecordStatusCancelled  ListingQualityRecordStatus = "cancelled"
)

// ListingQualityRecord is one listing quality record, with what the planners need to act on it.
type ListingQualityRecord struct {
	Code            string
	Label           string
	Country         string
	Phone           string
	Summary         string
	DurationMinutes int
	CreatedAt       int
	Status          ListingQualityRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityRecord) IsTerminal() bool {
	switch l.Status {
	case ListingQualityRecordStatusCancelled:
		return true
	}
	return false
}

func (l *ListingQualityRecord) CanMoveTo(next ListingQualityRecordStatus) bool {
	switch l.Status {
	case ListingQualityRecordStatusPlanned:
		switch next {
		case ListingQualityRecordStatusInProgress:
			return true
		}
		return false
	case ListingQualityRecordStatusScheduled:
		return next == ListingQualityRecordStatusCancelled
	case ListingQualityRecordStatusInProgress:
		switch next {
		case ListingQualityRecordStatusCompleted, ListingQualityRecordStatusCancelled:
			return true
		}
		return false
	case ListingQualityRecordStatusCompleted:
		return next == ListingQualityRecordStatusCancelled
	}
	return false
}

func (l *ListingQualityRecord) MoveTo(next ListingQualityRecordStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality record %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	return nil
}

func (l *ListingQualityRecord) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Label)
}

func (l *ListingQualityRecord) WeightedLoad() float64 {
	return math.Round((float64(l.CreatedAt)-float64(l.DurationMinutes))*100) / 100
}

func (l *ListingQualityRecord) Copy() *ListingQualityRecord {
	return &ListingQualityRecord{
		Code:            l.Code,
		Label:           l.Label,
		Country:         l.Country,
		Phone:           l.Phone,
		Summary:         l.Summary,
		DurationMinutes: l.DurationMinutes,
		CreatedAt:       l.CreatedAt,
		Status:          l.Status,
	}
}

func (l *ListingQualityRecord) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewListingQualityRecord starts a listing quality record in status planned.
func NewListingQualityRecord(code string, label string) *ListingQualityRecord {
	return &ListingQualityRecord{
		Code:            code,
		Label:           label,
		Country:         "",
		Phone:           "",
		Summary:         "",
		DurationMinutes: 0,
		CreatedAt:       0,
		Status:          ListingQualityRecordStatusPlanned,
	}
}

// ListingQualityRecordRule is a rule a listing quality record must pass. Check returns its problems, or none.
type ListingQualityRecordRule interface {
	Check(item *ListingQualityRecord) []string
}

type ListingQualityRecordRequiredCountryRule struct {
	Message string
}

var _ ListingQualityRecordRule = (*ListingQualityRecordRequiredCountryRule)(nil)

func (l *ListingQualityRecordRequiredCountryRule) Check(item *ListingQualityRecord) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityRecordLabelLengthRule struct {
	MaxLength int
}

var _ ListingQualityRecordRule = (*ListingQualityRecordLabelLengthRule)(nil)

func (l *ListingQualityRecordLabelLengthRule) Check(item *ListingQualityRecord) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityRecordDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ ListingQualityRecordRule = (*ListingQualityRecordDurationMinutesRangeRule)(nil)

func (l *ListingQualityRecordDurationMinutesRangeRule) Check(item *ListingQualityRecord) []string {
	value := item.DurationMinutes
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingQualityRecordAllowedPhoneRule struct {
	Allowed []string
}

var _ ListingQualityRecordRule = (*ListingQualityRecordAllowedPhoneRule)(nil)

func (l *ListingQualityRecordAllowedPhoneRule) Check(item *ListingQualityRecord) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Phone)) {
		return []string{fmt.Sprintf("phone %v is below minimum", item.Phone)}
	}
	return []string{}
}

type ListingQualityRecordRequiredCodeRule struct {
	Message string
}

var _ ListingQualityRecordRule = (*ListingQualityRecordRequiredCodeRule)(nil)

func (l *ListingQualityRecordRequiredCodeRule) Check(item *ListingQualityRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingQualityRecordValidator runs every rule of a listing quality record.
type ListingQualityRecordValidator struct {
	Rules []ListingQualityRecordRule
}

func (l *ListingQualityRecordValidator) Validate(item *ListingQualityRecord) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *ListingQualityRecordValidator) RequireValid(item *ListingQualityRecord) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityRecordValidator) ValidateAll(items []*ListingQualityRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityRecordValidator() *ListingQualityRecordValidator {
	return &ListingQualityRecordValidator{
		Rules: []ListingQualityRecordRule{
			&ListingQualityRecordRequiredCountryRule{Message: "listing quality record needs a value"},
			&ListingQualityRecordLabelLengthRule{MaxLength: 64},
			&ListingQualityRecordDurationMinutesRangeRule{Min: 1000, Max: 3600},
			&ListingQualityRecordAllowedPhoneRule{Allowed: []string{"manual", "default"}},
			&ListingQualityRecordRequiredCodeRule{Message: "listing quality record needs a value"},
		},
	}
}

// ListingQualityRecordStore keeps listing quality records by code.
type ListingQualityRecordStore interface {
	Find(code string) (*ListingQualityRecord, bool)
	Save(item *ListingQualityRecord)
	Remove(code string) bool
	List() []*ListingQualityRecord
}

// MemoryListingQualityRecordStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityRecordStore struct {
	Items map[string]*ListingQualityRecord
	Order []string
}

var _ ListingQualityRecordStore = (*MemoryListingQualityRecordStore)(nil)

func (m *MemoryListingQualityRecordStore) Find(code string) (*ListingQualityRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityRecordStore) Save(item *ListingQualityRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityRecordStore) Remove(code string) bool {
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

func (m *MemoryListingQualityRecordStore) List() []*ListingQualityRecord {
	out := []*ListingQualityRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityRecordStore() ListingQualityRecordStore {
	return &MemoryListingQualityRecordStore{Items: map[string]*ListingQualityRecord{}, Order: []string{}}
}

// CachedListingQualityRecordStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityRecordStore struct {
	Inner  ListingQualityRecordStore
	Cache  *cache.TTLCache[*ListingQualityRecord]
	Hits   int
	Misses int
}

var _ ListingQualityRecordStore = (*CachedListingQualityRecordStore)(nil)

func (c *CachedListingQualityRecordStore) Find(code string) (*ListingQualityRecord, bool) {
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

func (c *CachedListingQualityRecordStore) Save(item *ListingQualityRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityRecordStore) List() []*ListingQualityRecord {
	return c.Inner.List()
}

func NewCachedListingQualityRecordStore(inner ListingQualityRecordStore, ttl int, clockValue clock.Clock) ListingQualityRecordStore {
	return &CachedListingQualityRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityRecord](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityRecordQuery selects listing quality records. Empty fields match all.
type ListingQualityRecordQuery struct {
	Country            string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (l *ListingQualityRecordQuery) Matches(item *ListingQualityRecord) bool {
	if l.Country != "" && text.Normalize(item.Country) != text.Normalize(l.Country) {
		return false
	}
	if item.DurationMinutes < l.MinDurationMinutes {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityRecordQuery) Apply(items []*ListingQualityRecord) []*ListingQualityRecord {
	matched := collections.Filter(items, func(candidate *ListingQualityRecord) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityRecords(store ListingQualityRecordStore, query *ListingQualityRecordQuery) []*ListingQualityRecord {
	return query.Apply(store.List())
}

// ListingQualityRecordFactor is one step of the listing quality record calculation.
type ListingQualityRecordFactor interface {
	Describe() string
	Adjust(item *ListingQualityRecord, value float64) float64
}

type ListingQualityRecordCreatedAtOffsetAdjuster struct {
	Weight float64
}

var _ ListingQualityRecordFactor = (*ListingQualityRecordCreatedAtOffsetAdjuster)(nil)

func (l *ListingQualityRecordCreatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus created at times %v", l.Weight)
}

func (l *ListingQualityRecordCreatedAtOffsetAdjuster) Adjust(item *ListingQualityRecord, value float64) float64 {
	return value + float64(item.CreatedAt)*l.Weight
}

type CapListingQualityRecordAdjuster struct {
	Cap float64
}

var _ ListingQualityRecordFactor = (*CapListingQualityRecordAdjuster)(nil)

func (c *CapListingQualityRecordAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingQualityRecordAdjuster) Adjust(item *ListingQualityRecord, value float64) float64 {
	return min(value, c.Cap)
}

type PercentListingQualityRecordAdjuster struct {
	Percent float64
}

var _ ListingQualityRecordFactor = (*PercentListingQualityRecordAdjuster)(nil)

func (p *PercentListingQualityRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingQualityRecordAdjuster) Adjust(item *ListingQualityRecord, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingListingQualityRecordAdjuster struct {
	Step float64
}

var _ ListingQualityRecordFactor = (*RoundingListingQualityRecordAdjuster)(nil)

func (r *RoundingListingQualityRecordAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingQualityRecordAdjuster) Adjust(item *ListingQualityRecord, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredListingQualityRecordAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingQualityRecordFactor = (*TieredListingQualityRecordAdjuster)(nil)

func (tlqra *TieredListingQualityRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlqra.Bounds))
}

func (tlqra *TieredListingQualityRecordAdjuster) Adjust(item *ListingQualityRecord, value float64) float64 {
	for index := range len(tlqra.Bounds) {
		if value <= tlqra.Bounds[index] && index < len(tlqra.Rates) {
			return value * tlqra.Rates[index]
		}
	}
	return value
}

// ListingQualityRecordEngine runs the listing quality record steps in order and keeps a trace of each.
type ListingQualityRecordEngine struct {
	Steps   []ListingQualityRecordFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityRecordEngine) Evaluate(item *ListingQualityRecord) float64 {
	current := item.WeightedLoad()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *ListingQualityRecordEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityRecordEngine) EvaluateAll(items []*ListingQualityRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultListingQualityRecordEngine() *ListingQualityRecordEngine {
	return &ListingQualityRecordEngine{
		Steps: []ListingQualityRecordFactor{
			&ListingQualityRecordCreatedAtOffsetAdjuster{Weight: 0.3},
			&CapListingQualityRecordAdjuster{Cap: 35839.0},
			&PercentListingQualityRecordAdjuster{Percent: 24.1},
			&RoundingListingQualityRecordAdjuster{Step: 1.0},
			&TieredListingQualityRecordAdjuster{Bounds: []float64{5239.0, 6378.0}, Rates: []float64{0.85, 0.87}},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 22671.7,
	}
}

// ListingQualityRecordCoordinator moves listing quality records through their life cycle and keeps a journal
// of what it did.
type ListingQualityRecordCoordinator struct {
	Store     ListingQualityRecordStore
	Validator *ListingQualityRecordValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingQualityRecordEngine
}

func (l *ListingQualityRecordCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingQualityRecordCoordinator) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality record %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingQualityRecordStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (l *ListingQualityRecordCoordinator) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality record %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingQualityRecordStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (l *ListingQualityRecordCoordinator) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing quality record %v not found", code)
	}
	result := l.Engine.Evaluate(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingQualityRecordCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewListingQualityRecordCoordinator(store ListingQualityRecordStore, clockValue clock.Clock) *ListingQualityRecordCoordinator {
	return &ListingQualityRecordCoordinator{
		Store:     store,
		Validator: DefaultListingQualityRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingQualityRecordEngine(),
	}
}

func ListingQualityRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.9
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyListingQualityRecord names the band a listing quality record score falls in.
func ClassifyListingQualityRecord(score float64) string {
	if score < 1.6 {
		return "elevated"
	}
	if score < 18.4 {
		return "watch"
	}
	if score < 75.0 {
		return "low"
	}
	return "ok"
}

func MergeListingQualityRecordLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ListingQualityRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
