package proposal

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

// ListingQualityNoticeStatus where a listing quality notice is in its life cycle.
type ListingQualityNoticeStatus string

const (
	ListingQualityNoticeStatusPlanned    ListingQualityNoticeStatus = "planned"
	ListingQualityNoticeStatusScheduled  ListingQualityNoticeStatus = "scheduled"
	ListingQualityNoticeStatusInProgress ListingQualityNoticeStatus = "in_progress"
	ListingQualityNoticeStatusCompleted  ListingQualityNoticeStatus = "completed"
	ListingQualityNoticeStatusCancelled  ListingQualityNoticeStatus = "cancelled"
)

// ListingQualityNotice is a listing quality notice as the listing quality team keeps it.
type ListingQualityNotice struct {
	Code        string
	Title       string
	SKU         string
	ExternalRef string
	ShelfCode   string
	Locale      string
	Visible     bool
	Brand       string
	Retries     int
	Status      ListingQualityNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityNotice) IsTerminal() bool {
	switch l.Status {
	case ListingQualityNoticeStatusCancelled:
		return true
	}
	return false
}

func (l *ListingQualityNotice) CanMoveTo(next ListingQualityNoticeStatus) bool {
	switch l.Status {
	case ListingQualityNoticeStatusPlanned:
		return next == ListingQualityNoticeStatusCancelled
	case ListingQualityNoticeStatusScheduled:
		return next == ListingQualityNoticeStatusInProgress
	case ListingQualityNoticeStatusInProgress:
		switch next {
		case ListingQualityNoticeStatusCompleted, ListingQualityNoticeStatusCancelled:
			return true
		}
		return false
	case ListingQualityNoticeStatusCompleted:
		switch next {
		case ListingQualityNoticeStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualityNotice) MoveTo(next ListingQualityNoticeStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality notice %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityNotice) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Title)
}

func (l *ListingQualityNotice) MeasuredValue() float64 {
	return float64(l.Retries)
}

func (l *ListingQualityNotice) Copy() *ListingQualityNotice {
	return &ListingQualityNotice{
		Code:        l.Code,
		Title:       l.Title,
		SKU:         l.SKU,
		ExternalRef: l.ExternalRef,
		ShelfCode:   l.ShelfCode,
		Locale:      l.Locale,
		Visible:     l.Visible,
		Brand:       l.Brand,
		Retries:     l.Retries,
		Status:      l.Status,
	}
}

func (l *ListingQualityNotice) GroupKey() string {
	return text.Normalize(l.Locale)
}

// NewListingQualityNotice starts a listing quality notice in status planned.
func NewListingQualityNotice(code string, title string) *ListingQualityNotice {
	return &ListingQualityNotice{
		Code:        code,
		Title:       title,
		SKU:         "",
		ExternalRef: "",
		ShelfCode:   "",
		Locale:      "",
		Visible:     false,
		Brand:       "",
		Retries:     0,
		Status:      ListingQualityNoticeStatusPlanned,
	}
}

// ListingQualityNoticeRule is a rule a listing quality notice must pass. Check returns its problems, or none.
type ListingQualityNoticeRule interface {
	Check(item *ListingQualityNotice) []string
}

type ListingQualityNoticeCodeLengthRule struct {
	MaxLength int
}

var _ ListingQualityNoticeRule = (*ListingQualityNoticeCodeLengthRule)(nil)

func (l *ListingQualityNoticeCodeLengthRule) Check(item *ListingQualityNotice) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityNoticeCodePrefixRule struct {
	Prefix string
}

var _ ListingQualityNoticeRule = (*ListingQualityNoticeCodePrefixRule)(nil)

func (l *ListingQualityNoticeCodePrefixRule) Check(item *ListingQualityNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingQualityNoticeRequiredCodeRule struct {
	Message string
}

var _ ListingQualityNoticeRule = (*ListingQualityNoticeRequiredCodeRule)(nil)

func (l *ListingQualityNoticeRequiredCodeRule) Check(item *ListingQualityNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingQualityNoticeValidator runs every rule of a listing quality notice.
type ListingQualityNoticeValidator struct {
	Rules []ListingQualityNoticeRule
}

func (l *ListingQualityNoticeValidator) Validate(item *ListingQualityNotice) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualityNoticeValidator) RequireValid(item *ListingQualityNotice) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityNoticeValidator) ValidateAll(items []*ListingQualityNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityNoticeValidator() *ListingQualityNoticeValidator {
	return &ListingQualityNoticeValidator{
		Rules: []ListingQualityNoticeRule{
			&ListingQualityNoticeCodeLengthRule{MaxLength: 1000},
			&ListingQualityNoticeCodePrefixRule{Prefix: "X"},
			&ListingQualityNoticeRequiredCodeRule{Message: "listing quality notice needs this field"},
		},
	}
}

// ListingQualityNoticeStore keeps listing quality notices by code.
type ListingQualityNoticeStore interface {
	Find(code string) (*ListingQualityNotice, bool)
	Save(item *ListingQualityNotice)
	Remove(code string) bool
	List() []*ListingQualityNotice
}

// MemoryListingQualityNoticeStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityNoticeStore struct {
	Items map[string]*ListingQualityNotice
	Order []string
}

var _ ListingQualityNoticeStore = (*MemoryListingQualityNoticeStore)(nil)

func (m *MemoryListingQualityNoticeStore) Find(code string) (*ListingQualityNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityNoticeStore) Save(item *ListingQualityNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityNoticeStore) Remove(code string) bool {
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

func (m *MemoryListingQualityNoticeStore) List() []*ListingQualityNotice {
	out := []*ListingQualityNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityNoticeStore() ListingQualityNoticeStore {
	return &MemoryListingQualityNoticeStore{Items: map[string]*ListingQualityNotice{}, Order: []string{}}
}

// CachedListingQualityNoticeStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityNoticeStore struct {
	Inner  ListingQualityNoticeStore
	Cache  *cache.TTLCache[*ListingQualityNotice]
	Hits   int
	Misses int
}

var _ ListingQualityNoticeStore = (*CachedListingQualityNoticeStore)(nil)

func (c *CachedListingQualityNoticeStore) Find(code string) (*ListingQualityNotice, bool) {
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

func (c *CachedListingQualityNoticeStore) Save(item *ListingQualityNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityNoticeStore) List() []*ListingQualityNotice {
	return c.Inner.List()
}

func NewCachedListingQualityNoticeStore(inner ListingQualityNoticeStore, ttl int, clockValue clock.Clock) ListingQualityNoticeStore {
	return &CachedListingQualityNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityNotice](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityNoticeQuery selects listing quality notices. Empty fields match all.
type ListingQualityNoticeQuery struct {
	Locale     string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (l *ListingQualityNoticeQuery) Matches(item *ListingQualityNotice) bool {
	if l.Locale != "" && text.Normalize(item.Locale) != text.Normalize(l.Locale) {
		return false
	}
	if item.Retries < l.MinRetries {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityNoticeQuery) Apply(items []*ListingQualityNotice) []*ListingQualityNotice {
	matched := collections.Filter(items, func(candidate *ListingQualityNotice) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityNotices(store ListingQualityNoticeStore, query *ListingQualityNoticeQuery) []*ListingQualityNotice {
	return query.Apply(store.List())
}

// ListingQualityNoticeAdjuster is one step of the listing quality notice calculation.
type ListingQualityNoticeAdjuster interface {
	Describe() string
	Adjust(item *ListingQualityNotice, value float64) float64
}

type MinimumListingQualityNoticeAdjuster struct {
	Minimum float64
}

var _ ListingQualityNoticeAdjuster = (*MinimumListingQualityNoticeAdjuster)(nil)

func (m *MinimumListingQualityNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumListingQualityNoticeAdjuster) Adjust(item *ListingQualityNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapListingQualityNoticeAdjuster struct {
	Cap float64
}

var _ ListingQualityNoticeAdjuster = (*CapListingQualityNoticeAdjuster)(nil)

func (c *CapListingQualityNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingQualityNoticeAdjuster) Adjust(item *ListingQualityNotice, value float64) float64 {
	return min(value, c.Cap)
}

type TieredListingQualityNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingQualityNoticeAdjuster = (*TieredListingQualityNoticeAdjuster)(nil)

func (tlqna *TieredListingQualityNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlqna.Bounds))
}

func (tlqna *TieredListingQualityNoticeAdjuster) Adjust(item *ListingQualityNotice, value float64) float64 {
	for index := range len(tlqna.Bounds) {
		if value <= tlqna.Bounds[index] && index < len(tlqna.Rates) {
			return value * tlqna.Rates[index]
		}
	}
	return value
}

type LocaleListingQualityNoticeAdjuster struct {
	Factors map[string]float64
}

var _ ListingQualityNoticeAdjuster = (*LocaleListingQualityNoticeAdjuster)(nil)

func (l *LocaleListingQualityNoticeAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleListingQualityNoticeAdjuster) Adjust(item *ListingQualityNotice, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ListingQualityNoticeEngine runs the listing quality notice steps in order and keeps a trace of each.
type ListingQualityNoticeEngine struct {
	Steps   []ListingQualityNoticeAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityNoticeEngine) Evaluate(item *ListingQualityNotice) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingQualityNoticeEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityNoticeEngine) EvaluateAll(items []*ListingQualityNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultListingQualityNoticeEngine() *ListingQualityNoticeEngine {
	return &ListingQualityNoticeEngine{
		Steps: []ListingQualityNoticeAdjuster{
			&MinimumListingQualityNoticeAdjuster{Minimum: 13.7},
			&CapListingQualityNoticeAdjuster{Cap: 46594.0},
			&TieredListingQualityNoticeAdjuster{
				Bounds: []float64{7303.0, 8985.0, 9476.0, 9801.0},
				Rates:  []float64{1.11, 1.03, 0.92, 1.06},
			},
			&LocaleListingQualityNoticeAdjuster{Factors: map[string]float64{"north": 0.74}},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 61551.7,
	}
}

// ListingQualityNoticeWorkflow moves listing quality notices through their life cycle and keeps a journal of
// what it did.
type ListingQualityNoticeWorkflow struct {
	Store     ListingQualityNoticeStore
	Validator *ListingQualityNoticeValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingQualityNoticeEngine
}

func (l *ListingQualityNoticeWorkflow) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingQualityNoticeWorkflow) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality notice %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingQualityNoticeStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (l *ListingQualityNoticeWorkflow) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality notice %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingQualityNoticeStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (l *ListingQualityNoticeWorkflow) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing quality notice %v not found", code)
	}
	result := l.Engine.Evaluate(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingQualityNoticeWorkflow) Sweep(cutoff int) int {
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

func NewListingQualityNoticeWorkflow(store ListingQualityNoticeStore, clockValue clock.Clock) *ListingQualityNoticeWorkflow {
	return &ListingQualityNoticeWorkflow{
		Store:     store,
		Validator: DefaultListingQualityNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingQualityNoticeEngine(),
	}
}

func ListingQualityNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func ListingQualityNoticeWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.11
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeListingQualityNoticeCode puts a listing quality notice code in its canonical LQN- form.
func NormalizeListingQualityNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LQN-") {
		return clean
	}
	return fmt.Sprintf("LQN-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ListingQualityNoticeBudgetFit counts how many amounts fit in a budget of 26729.0, in order.
func ListingQualityNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 26729.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
