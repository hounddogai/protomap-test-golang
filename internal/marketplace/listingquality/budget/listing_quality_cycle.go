package budget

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingQualityCycleStatus where a listing quality cycle is in its life cycle.
type ListingQualityCycleStatus string

const (
	ListingQualityCycleStatusPlanned    ListingQualityCycleStatus = "planned"
	ListingQualityCycleStatusScheduled  ListingQualityCycleStatus = "scheduled"
	ListingQualityCycleStatusInProgress ListingQualityCycleStatus = "in_progress"
	ListingQualityCycleStatusCompleted  ListingQualityCycleStatus = "completed"
	ListingQualityCycleStatusCancelled  ListingQualityCycleStatus = "cancelled"
)

// ListingQualityCycle is a listing quality cycle. Its code is unique within a tenant.
type ListingQualityCycle struct {
	Code     string
	Label    string
	Archived bool
	Timezone string
	Currency string
	Approved bool
	Name     string
	Region   string
	Quantity int
	Margin   float64
	Status   ListingQualityCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityCycle) IsTerminal() bool {
	switch l.Status {
	case ListingQualityCycleStatusCancelled:
		return true
	}
	return false
}

func (l *ListingQualityCycle) CanMoveTo(next ListingQualityCycleStatus) bool {
	switch l.Status {
	case ListingQualityCycleStatusPlanned:
		return next == ListingQualityCycleStatusCompleted
	case ListingQualityCycleStatusScheduled:
		switch next {
		case ListingQualityCycleStatusInProgress, ListingQualityCycleStatusCancelled:
			return true
		}
		return false
	case ListingQualityCycleStatusInProgress:
		return next == ListingQualityCycleStatusCompleted || next == ListingQualityCycleStatusCancelled
	case ListingQualityCycleStatusCompleted:
		return next == ListingQualityCycleStatusCancelled
	}
	return false
}

func (l *ListingQualityCycle) MoveTo(next ListingQualityCycleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality cycle %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityCycle) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Label)
}

func (l *ListingQualityCycle) AdjustedVolume() float64 {
	return math.Round((l.Margin-float64(l.Quantity))*100) / 100
}

func (l *ListingQualityCycle) Copy() *ListingQualityCycle {
	return &ListingQualityCycle{
		Code:     l.Code,
		Label:    l.Label,
		Archived: l.Archived,
		Timezone: l.Timezone,
		Currency: l.Currency,
		Approved: l.Approved,
		Name:     l.Name,
		Region:   l.Region,
		Quantity: l.Quantity,
		Margin:   l.Margin,
		Status:   l.Status,
	}
}

func (l *ListingQualityCycle) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewListingQualityCycle starts a listing quality cycle in status planned.
func NewListingQualityCycle(code string, label string) *ListingQualityCycle {
	return &ListingQualityCycle{
		Code:     code,
		Label:    label,
		Archived: false,
		Timezone: "",
		Currency: "",
		Approved: false,
		Name:     "",
		Region:   "",
		Quantity: 0,
		Margin:   0.0,
		Status:   ListingQualityCycleStatusPlanned,
	}
}

// ListingQualityCycleRule is a rule a listing quality cycle must pass. Check returns its problems, or none.
type ListingQualityCycleRule interface {
	Check(item *ListingQualityCycle) []string
}

type ListingQualityCycleAllowedCurrencyRule struct {
	Allowed []string
}

var _ ListingQualityCycleRule = (*ListingQualityCycleAllowedCurrencyRule)(nil)

func (l *ListingQualityCycleAllowedCurrencyRule) Check(item *ListingQualityCycle) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Currency)) {
		return []string{fmt.Sprintf("currency %v is above maximum", item.Currency)}
	}
	return []string{}
}

type ListingQualityCycleMarginRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualityCycleRule = (*ListingQualityCycleMarginRangeRule)(nil)

func (l *ListingQualityCycleMarginRangeRule) Check(item *ListingQualityCycle) []string {
	value := item.Margin
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingQualityCycleRequiredLabelRule struct {
	Message string
}

var _ ListingQualityCycleRule = (*ListingQualityCycleRequiredLabelRule)(nil)

func (l *ListingQualityCycleRequiredLabelRule) Check(item *ListingQualityCycle) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingQualityCycleValidator runs every rule of a listing quality cycle.
type ListingQualityCycleValidator struct {
	Rules []ListingQualityCycleRule
}

func (l *ListingQualityCycleValidator) Validate(item *ListingQualityCycle) []string {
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

func (l *ListingQualityCycleValidator) RequireValid(item *ListingQualityCycle) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityCycleValidator) ValidateAll(items []*ListingQualityCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityCycleValidator() *ListingQualityCycleValidator {
	return &ListingQualityCycleValidator{
		Rules: []ListingQualityCycleRule{
			&ListingQualityCycleAllowedCurrencyRule{Allowed: []string{"seasonal", "seasonal"}},
			&ListingQualityCycleMarginRangeRule{Min: 5.8, Max: 4786.2},
			&ListingQualityCycleRequiredLabelRule{Message: "listing quality cycle needs a value"},
		},
	}
}

// ListingQualityCycleStore keeps listing quality cycles by code.
type ListingQualityCycleStore interface {
	Find(code string) (*ListingQualityCycle, bool)
	Save(item *ListingQualityCycle)
	Remove(code string) bool
	List() []*ListingQualityCycle
}

// MemoryListingQualityCycleStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityCycleStore struct {
	Items map[string]*ListingQualityCycle
	Order []string
}

var _ ListingQualityCycleStore = (*MemoryListingQualityCycleStore)(nil)

func (m *MemoryListingQualityCycleStore) Find(code string) (*ListingQualityCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityCycleStore) Save(item *ListingQualityCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityCycleStore) Remove(code string) bool {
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

func (m *MemoryListingQualityCycleStore) List() []*ListingQualityCycle {
	out := []*ListingQualityCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityCycleStore() ListingQualityCycleStore {
	return &MemoryListingQualityCycleStore{Items: map[string]*ListingQualityCycle{}, Order: []string{}}
}

// CachedListingQualityCycleStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityCycleStore struct {
	Inner  ListingQualityCycleStore
	Cache  *cache.TTLCache[*ListingQualityCycle]
	Hits   int
	Misses int
}

var _ ListingQualityCycleStore = (*CachedListingQualityCycleStore)(nil)

func (c *CachedListingQualityCycleStore) Find(code string) (*ListingQualityCycle, bool) {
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

func (c *CachedListingQualityCycleStore) Save(item *ListingQualityCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityCycleStore) List() []*ListingQualityCycle {
	return c.Inner.List()
}

func NewCachedListingQualityCycleStore(inner ListingQualityCycleStore, ttl int, clockValue clock.Clock) ListingQualityCycleStore {
	return &CachedListingQualityCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityCycle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityCycleQuery selects listing quality cycles. Empty fields match all.
type ListingQualityCycleQuery struct {
	Region    string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (l *ListingQualityCycleQuery) Matches(item *ListingQualityCycle) bool {
	if l.Region != "" && text.Normalize(item.Region) != text.Normalize(l.Region) {
		return false
	}
	if item.Margin < l.MinMargin {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityCycleQuery) Apply(items []*ListingQualityCycle) []*ListingQualityCycle {
	matched := collections.Filter(items, func(candidate *ListingQualityCycle) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityCycles(store ListingQualityCycleStore, query *ListingQualityCycleQuery) []*ListingQualityCycle {
	return query.Apply(store.List())
}

// ListingQualityCycleAdjuster is one step of the listing quality cycle calculation.
type ListingQualityCycleAdjuster interface {
	Describe() string
	Adjust(item *ListingQualityCycle, value float64) float64
}

type FlaggedListingQualityCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ListingQualityCycleAdjuster = (*FlaggedListingQualityCycleAdjuster)(nil)

func (f *FlaggedListingQualityCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedListingQualityCycleAdjuster) Adjust(item *ListingQualityCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingListingQualityCycleAdjuster struct {
	Step float64
}

var _ ListingQualityCycleAdjuster = (*RoundingListingQualityCycleAdjuster)(nil)

func (r *RoundingListingQualityCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingQualityCycleAdjuster) Adjust(item *ListingQualityCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredListingQualityCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingQualityCycleAdjuster = (*TieredListingQualityCycleAdjuster)(nil)

func (tlqca *TieredListingQualityCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlqca.Bounds))
}

func (tlqca *TieredListingQualityCycleAdjuster) Adjust(item *ListingQualityCycle, value float64) float64 {
	for index := range len(tlqca.Bounds) {
		if value <= tlqca.Bounds[index] && index < len(tlqca.Rates) {
			return value * tlqca.Rates[index]
		}
	}
	return value
}

type ListingQualityCycleQuantityOffsetAdjuster struct {
	Weight float64
}

var _ ListingQualityCycleAdjuster = (*ListingQualityCycleQuantityOffsetAdjuster)(nil)

func (l *ListingQualityCycleQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", l.Weight)
}

func (l *ListingQualityCycleQuantityOffsetAdjuster) Adjust(item *ListingQualityCycle, value float64) float64 {
	return value + float64(item.Quantity)*l.Weight
}

type RegionListingQualityCycleAdjuster struct {
	Factors map[string]float64
}

var _ ListingQualityCycleAdjuster = (*RegionListingQualityCycleAdjuster)(nil)

func (r *RegionListingQualityCycleAdjuster) Describe() string {
	return "by region"
}

func (r *RegionListingQualityCycleAdjuster) Adjust(item *ListingQualityCycle, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapListingQualityCycleAdjuster struct {
	Cap float64
}

var _ ListingQualityCycleAdjuster = (*CapListingQualityCycleAdjuster)(nil)

func (c *CapListingQualityCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingQualityCycleAdjuster) Adjust(item *ListingQualityCycle, value float64) float64 {
	return min(value, c.Cap)
}

// ListingQualityCycleEngine runs the listing quality cycle steps in order and keeps a trace of each.
type ListingQualityCycleEngine struct {
	Steps   []ListingQualityCycleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityCycleEngine) Run(item *ListingQualityCycle) float64 {
	current := item.AdjustedVolume()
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

func (l *ListingQualityCycleEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityCycleEngine) EvaluateAll(items []*ListingQualityCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultListingQualityCycleEngine(flagsValue *flags.Registry) *ListingQualityCycleEngine {
	return &ListingQualityCycleEngine{
		Steps: []ListingQualityCycleAdjuster{
			&FlaggedListingQualityCycleAdjuster{
				Flags:   flagsValue,
				Flag:    "listing-quality-cycle-global",
				Percent: 8.7,
			},
			&RoundingListingQualityCycleAdjuster{Step: 0.25},
			&TieredListingQualityCycleAdjuster{
				Bounds: []float64{449.0, 2307.0, 2377.0, 6655.0},
				Rates:  []float64{0.9, 1.1, 0.89, 1.08},
			},
			&ListingQualityCycleQuantityOffsetAdjuster{Weight: 1.19},
			&RegionListingQualityCycleAdjuster{Factors: map[string]float64{"retail": 0.84}},
			&CapListingQualityCycleAdjuster{Cap: 36420.0},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 44238.9,
	}
}

// ListingQualityCycleWorkflow moves listing quality cycles through their life cycle and keeps a journal of
// what it did.
type ListingQualityCycleWorkflow struct {
	Store     ListingQualityCycleStore
	Validator *ListingQualityCycleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingQualityCycleEngine
}

func (l *ListingQualityCycleWorkflow) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingQualityCycleWorkflow) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality cycle %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingQualityCycleStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (l *ListingQualityCycleWorkflow) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality cycle %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingQualityCycleStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (l *ListingQualityCycleWorkflow) Estimate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing quality cycle %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingQualityCycleWorkflow) ReviewStale(cutoff int) int {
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

func NewListingQualityCycleWorkflow(store ListingQualityCycleStore, clockValue clock.Clock, flagsValue *flags.Registry) *ListingQualityCycleWorkflow {
	return &ListingQualityCycleWorkflow{
		Store:     store,
		Validator: DefaultListingQualityCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingQualityCycleEngine(flagsValue),
	}
}

// NormalizeListingQualityCycleCode puts a listing quality cycle code in its canonical LQC- form.
func NormalizeListingQualityCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LQC-") {
		return clean
	}
	return fmt.Sprintf("LQC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ListingQualityCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
