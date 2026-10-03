package entry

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

// ListingQualitySegmentStatus where a listing quality segment is in its life cycle.
type ListingQualitySegmentStatus string

const (
	ListingQualitySegmentStatusOpen     ListingQualitySegmentStatus = "open"
	ListingQualitySegmentStatusInReview ListingQualitySegmentStatus = "in_review"
	ListingQualitySegmentStatusResolved ListingQualitySegmentStatus = "resolved"
	ListingQualitySegmentStatusReopened ListingQualitySegmentStatus = "reopened"
	ListingQualitySegmentStatusArchived ListingQualitySegmentStatus = "archived"
)

// ListingQualitySegment is one listing quality segment, with what the planners need to act on it.
type ListingQualitySegment struct {
	Code       string
	Title      string
	Aisle      string
	MarginRate float64
	BasketSize int
	Status     ListingQualitySegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualitySegment) IsTerminal() bool {
	switch l.Status {
	case ListingQualitySegmentStatusArchived:
		return true
	}
	return false
}

func (l *ListingQualitySegment) CanMoveTo(next ListingQualitySegmentStatus) bool {
	switch l.Status {
	case ListingQualitySegmentStatusOpen:
		return next == ListingQualitySegmentStatusInReview
	case ListingQualitySegmentStatusInReview:
		switch next {
		case ListingQualitySegmentStatusReopened:
			return true
		}
		return false
	case ListingQualitySegmentStatusResolved:
		switch next {
		case ListingQualitySegmentStatusReopened:
			return true
		}
		return false
	case ListingQualitySegmentStatusReopened:
		switch next {
		case ListingQualitySegmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualitySegment) MoveTo(next ListingQualitySegmentStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality segment %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualitySegment) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Title)
}

func (l *ListingQualitySegment) NetVolume() float64 {
	return math.Round(l.MarginRate*float64(l.BasketSize)*100) / 100
}

func (l *ListingQualitySegment) Copy() *ListingQualitySegment {
	return &ListingQualitySegment{
		Code:       l.Code,
		Title:      l.Title,
		Aisle:      l.Aisle,
		MarginRate: l.MarginRate,
		BasketSize: l.BasketSize,
		Status:     l.Status,
	}
}

func (l *ListingQualitySegment) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewListingQualitySegment starts a listing quality segment in status open.
func NewListingQualitySegment(code string, title string) *ListingQualitySegment {
	return &ListingQualitySegment{
		Code:       code,
		Title:      title,
		Aisle:      "",
		MarginRate: 0.0,
		BasketSize: 0,
		Status:     ListingQualitySegmentStatusOpen,
	}
}

// ListingQualitySegmentRule is a rule a listing quality segment must pass. Check returns its problems, or
// none.
type ListingQualitySegmentRule interface {
	Check(item *ListingQualitySegment) []string
}

type ListingQualitySegmentCodeLengthRule struct {
	MaxLength int
}

var _ ListingQualitySegmentRule = (*ListingQualitySegmentCodeLengthRule)(nil)

func (l *ListingQualitySegmentCodeLengthRule) Check(item *ListingQualitySegment) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualitySegmentBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ ListingQualitySegmentRule = (*ListingQualitySegmentBasketSizeRangeRule)(nil)

func (l *ListingQualitySegmentBasketSizeRangeRule) Check(item *ListingQualitySegment) []string {
	value := item.BasketSize
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, l.Max))
	}
	return problems
}

type ListingQualitySegmentRequiredAisleRule struct {
	Message string
}

var _ ListingQualitySegmentRule = (*ListingQualitySegmentRequiredAisleRule)(nil)

func (l *ListingQualitySegmentRequiredAisleRule) Check(item *ListingQualitySegment) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualitySegmentCodePrefixRule struct {
	Prefix string
}

var _ ListingQualitySegmentRule = (*ListingQualitySegmentCodePrefixRule)(nil)

func (l *ListingQualitySegmentCodePrefixRule) Check(item *ListingQualitySegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingQualitySegmentMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualitySegmentRule = (*ListingQualitySegmentMarginRateRangeRule)(nil)

func (l *ListingQualitySegmentMarginRateRangeRule) Check(item *ListingQualitySegment) []string {
	value := item.MarginRate
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, l.Max))
	}
	return problems
}

// ListingQualitySegmentValidator runs every rule of a listing quality segment.
type ListingQualitySegmentValidator struct {
	Rules []ListingQualitySegmentRule
}

func (l *ListingQualitySegmentValidator) Validate(item *ListingQualitySegment) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualitySegmentValidator) RequireValid(item *ListingQualitySegment) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualitySegmentValidator) ValidateAll(items []*ListingQualitySegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualitySegmentValidator() *ListingQualitySegmentValidator {
	return &ListingQualitySegmentValidator{
		Rules: []ListingQualitySegmentRule{
			&ListingQualitySegmentCodeLengthRule{MaxLength: 86400},
			&ListingQualitySegmentBasketSizeRangeRule{Min: 32, Max: 255},
			&ListingQualitySegmentRequiredAisleRule{Message: "listing quality segment needs an entry"},
			&ListingQualitySegmentCodePrefixRule{Prefix: "X"},
			&ListingQualitySegmentMarginRateRangeRule{Min: 1.0, Max: 760.2},
		},
	}
}

// ListingQualitySegmentStore keeps listing quality segments by code.
type ListingQualitySegmentStore interface {
	Find(code string) (*ListingQualitySegment, bool)
	Save(item *ListingQualitySegment)
	Remove(code string) bool
	List() []*ListingQualitySegment
}

// MemoryListingQualitySegmentStore keeps records in memory, in the order they were first saved.
type MemoryListingQualitySegmentStore struct {
	Items map[string]*ListingQualitySegment
	Order []string
}

var _ ListingQualitySegmentStore = (*MemoryListingQualitySegmentStore)(nil)

func (m *MemoryListingQualitySegmentStore) Find(code string) (*ListingQualitySegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualitySegmentStore) Save(item *ListingQualitySegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualitySegmentStore) Remove(code string) bool {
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

func (m *MemoryListingQualitySegmentStore) List() []*ListingQualitySegment {
	out := []*ListingQualitySegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualitySegmentStore() ListingQualitySegmentStore {
	return &MemoryListingQualitySegmentStore{Items: map[string]*ListingQualitySegment{}, Order: []string{}}
}

// CachedListingQualitySegmentStore serves reads from a short-lived cache in front of another store.
type CachedListingQualitySegmentStore struct {
	Inner  ListingQualitySegmentStore
	Cache  *cache.TTLCache[*ListingQualitySegment]
	Hits   int
	Misses int
}

var _ ListingQualitySegmentStore = (*CachedListingQualitySegmentStore)(nil)

func (c *CachedListingQualitySegmentStore) Find(code string) (*ListingQualitySegment, bool) {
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

func (c *CachedListingQualitySegmentStore) Save(item *ListingQualitySegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualitySegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualitySegmentStore) List() []*ListingQualitySegment {
	return c.Inner.List()
}

func NewCachedListingQualitySegmentStore(inner ListingQualitySegmentStore, ttl int, clockValue clock.Clock) ListingQualitySegmentStore {
	return &CachedListingQualitySegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualitySegment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualitySegmentQuery selects listing quality segments. Empty fields match all.
type ListingQualitySegmentQuery struct {
	Title         string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (l *ListingQualitySegmentQuery) Matches(item *ListingQualitySegment) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.BasketSize < l.MinBasketSize {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualitySegmentQuery) Apply(items []*ListingQualitySegment) []*ListingQualitySegment {
	matched := collections.Filter(items, func(candidate *ListingQualitySegment) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualitySegments(store ListingQualitySegmentStore, query *ListingQualitySegmentQuery) []*ListingQualitySegment {
	return query.Apply(store.List())
}

// ListingQualitySegmentFactor is one step of the listing quality segment calculation.
type ListingQualitySegmentFactor interface {
	Describe() string
	Adjust(item *ListingQualitySegment, value float64) float64
}

type TitleListingQualitySegmentAdjuster struct {
	Factors map[string]float64
}

var _ ListingQualitySegmentFactor = (*TitleListingQualitySegmentAdjuster)(nil)

func (tlqsa *TitleListingQualitySegmentAdjuster) Describe() string {
	return "by title"
}

func (tlqsa *TitleListingQualitySegmentAdjuster) Adjust(item *ListingQualitySegment, value float64) float64 {
	factor, ok := tlqsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentListingQualitySegmentAdjuster struct {
	Percent float64
}

var _ ListingQualitySegmentFactor = (*PercentListingQualitySegmentAdjuster)(nil)

func (p *PercentListingQualitySegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingQualitySegmentAdjuster) Adjust(item *ListingQualitySegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapListingQualitySegmentAdjuster struct {
	Cap float64
}

var _ ListingQualitySegmentFactor = (*CapListingQualitySegmentAdjuster)(nil)

func (c *CapListingQualitySegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingQualitySegmentAdjuster) Adjust(item *ListingQualitySegment, value float64) float64 {
	return min(value, c.Cap)
}

// ListingQualitySegmentEngine runs the listing quality segment steps in order and keeps a trace of each.
type ListingQualitySegmentEngine struct {
	Steps   []ListingQualitySegmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualitySegmentEngine) Evaluate(item *ListingQualitySegment) float64 {
	current := item.NetVolume()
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

func (l *ListingQualitySegmentEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualitySegmentEngine) EvaluateAll(items []*ListingQualitySegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultListingQualitySegmentEngine() *ListingQualitySegmentEngine {
	return &ListingQualitySegmentEngine{
		Steps: []ListingQualitySegmentFactor{
			&TitleListingQualitySegmentAdjuster{Factors: map[string]float64{"online": 0.77}},
			&PercentListingQualitySegmentAdjuster{Percent: 23.3},
			&CapListingQualitySegmentAdjuster{Cap: 20451.0},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 94339.6,
	}
}

// ListingQualitySegmentManager moves listing quality segments through their life cycle and keeps a journal of
// what it did.
type ListingQualitySegmentManager struct {
	Store     ListingQualitySegmentStore
	Validator *ListingQualitySegmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingQualitySegmentEngine
}

func (l *ListingQualitySegmentManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingQualitySegmentManager) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality segment %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingQualitySegmentStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *ListingQualitySegmentManager) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality segment %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingQualitySegmentStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *ListingQualitySegmentManager) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing quality segment %v not found", code)
	}
	result := l.Engine.Evaluate(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingQualitySegmentManager) Audit(cutoff int) int {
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

func NewListingQualitySegmentManager(store ListingQualitySegmentStore, clockValue clock.Clock) *ListingQualitySegmentManager {
	return &ListingQualitySegmentManager{
		Store:     store,
		Validator: DefaultListingQualitySegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingQualitySegmentEngine(),
	}
}

func ListingQualitySegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.93
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ListingQualitySegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeListingQualitySegmentCode puts a listing quality segment code in its canonical LQS- form.
func NormalizeListingQualitySegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LQS-") {
		return clean
	}
	return fmt.Sprintf("LQS-%v", strings.ReplaceAll(clean, " ", "-"))
}
