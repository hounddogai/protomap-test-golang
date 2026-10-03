// Package window holds the settlement window records of ledgerops's settlement work, and the rules, stores,
// and calculations around them.
package window

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementWindowStatus where a settlement window is in its life cycle.
type SettlementWindowStatus string

const (
	SettlementWindowStatusDraft     SettlementWindowStatus = "draft"
	SettlementWindowStatusPending   SettlementWindowStatus = "pending"
	SettlementWindowStatusActive    SettlementWindowStatus = "active"
	SettlementWindowStatusSuspended SettlementWindowStatus = "suspended"
	SettlementWindowStatusClosed    SettlementWindowStatus = "closed"
)

// SettlementWindow is a settlement window as the settlement team keeps it.
type SettlementWindow struct {
	Code         string
	Title        string
	Rate         float64
	Quantity     int
	UpdatedAt    int
	ContactEmail string
	Segment      string
	Approved     bool
	PromoCode    string
	Notes        string
	Status       SettlementWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementWindow) IsTerminal() bool {
	switch s.Status {
	case SettlementWindowStatusClosed:
		return true
	}
	return false
}

func (s *SettlementWindow) CanMoveTo(next SettlementWindowStatus) bool {
	switch s.Status {
	case SettlementWindowStatusDraft:
		switch next {
		case SettlementWindowStatusActive:
			return true
		}
		return false
	case SettlementWindowStatusPending:
		switch next {
		case SettlementWindowStatusClosed:
			return true
		}
		return false
	case SettlementWindowStatusActive:
		return next == SettlementWindowStatusSuspended
	case SettlementWindowStatusSuspended:
		switch next {
		case SettlementWindowStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementWindow) MoveTo(next SettlementWindowStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement window %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *SettlementWindow) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Title)
}

func (s *SettlementWindow) AdjustedTotal() float64 {
	return math.Round((s.Rate+float64(s.UpdatedAt))*100) / 100
}

func (s *SettlementWindow) Copy() *SettlementWindow {
	return &SettlementWindow{
		Code:         s.Code,
		Title:        s.Title,
		Rate:         s.Rate,
		Quantity:     s.Quantity,
		UpdatedAt:    s.UpdatedAt,
		ContactEmail: s.ContactEmail,
		Segment:      s.Segment,
		Approved:     s.Approved,
		PromoCode:    s.PromoCode,
		Notes:        s.Notes,
		Status:       s.Status,
	}
}

func (s *SettlementWindow) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewSettlementWindow starts a settlement window in status draft.
func NewSettlementWindow(code string, title string) *SettlementWindow {
	return &SettlementWindow{
		Code:         code,
		Title:        title,
		Rate:         0.0,
		Quantity:     0,
		UpdatedAt:    0,
		ContactEmail: "",
		Segment:      "",
		Approved:     false,
		PromoCode:    "",
		Notes:        "",
		Status:       SettlementWindowStatusDraft,
	}
}

// SettlementWindowRule is a rule a settlement window must pass. Check returns its problems, or none.
type SettlementWindowRule interface {
	Check(item *SettlementWindow) []string
}

type SettlementWindowUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ SettlementWindowRule = (*SettlementWindowUpdatedAtRangeRule)(nil)

func (s *SettlementWindowUpdatedAtRangeRule) Check(item *SettlementWindow) []string {
	value := item.UpdatedAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SettlementWindowRequiredTitleRule struct {
	Message string
}

var _ SettlementWindowRule = (*SettlementWindowRequiredTitleRule)(nil)

func (s *SettlementWindowRequiredTitleRule) Check(item *SettlementWindow) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementWindowSegmentLengthRule struct {
	MaxLength int
}

var _ SettlementWindowRule = (*SettlementWindowSegmentLengthRule)(nil)

func (s *SettlementWindowSegmentLengthRule) Check(item *SettlementWindow) []string {
	size := len(item.Segment)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementWindowTitleLengthRule struct {
	MaxLength int
}

var _ SettlementWindowRule = (*SettlementWindowTitleLengthRule)(nil)

func (s *SettlementWindowTitleLengthRule) Check(item *SettlementWindow) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementWindowRateRangeRule struct {
	Min float64
	Max float64
}

var _ SettlementWindowRule = (*SettlementWindowRateRangeRule)(nil)

func (s *SettlementWindowRateRangeRule) Check(item *SettlementWindow) []string {
	value := item.Rate
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, s.Max))
	}
	return problems
}

type SettlementWindowRequiredContactEmailRule struct {
	Message string
}

var _ SettlementWindowRule = (*SettlementWindowRequiredContactEmailRule)(nil)

func (s *SettlementWindowRequiredContactEmailRule) Check(item *SettlementWindow) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SettlementWindowValidator runs every rule of a settlement window.
type SettlementWindowValidator struct {
	Rules []SettlementWindowRule
}

func (s *SettlementWindowValidator) Validate(item *SettlementWindow) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SettlementWindowValidator) RequireValid(item *SettlementWindow) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementWindowValidator) ValidateAll(items []*SettlementWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementWindowValidator() *SettlementWindowValidator {
	return &SettlementWindowValidator{
		Rules: []SettlementWindowRule{
			&SettlementWindowUpdatedAtRangeRule{Min: 16, Max: 64},
			&SettlementWindowRequiredTitleRule{Message: "settlement window needs an entry"},
			&SettlementWindowSegmentLengthRule{MaxLength: 255},
			&SettlementWindowTitleLengthRule{MaxLength: 64},
			&SettlementWindowRateRangeRule{Min: 3.6, Max: 4931.0},
			&SettlementWindowRequiredContactEmailRule{Message: "settlement window needs a value"},
		},
	}
}

// SettlementWindowStore keeps settlement windows by code.
type SettlementWindowStore interface {
	Find(code string) (*SettlementWindow, bool)
	Save(item *SettlementWindow)
	Remove(code string) bool
	List() []*SettlementWindow
}

// MemorySettlementWindowStore keeps records in memory, in the order they were first saved.
type MemorySettlementWindowStore struct {
	Items map[string]*SettlementWindow
	Order []string
}

var _ SettlementWindowStore = (*MemorySettlementWindowStore)(nil)

func (m *MemorySettlementWindowStore) Find(code string) (*SettlementWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementWindowStore) Save(item *SettlementWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementWindowStore) Remove(code string) bool {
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

func (m *MemorySettlementWindowStore) List() []*SettlementWindow {
	out := []*SettlementWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementWindowStore() SettlementWindowStore {
	return &MemorySettlementWindowStore{Items: map[string]*SettlementWindow{}, Order: []string{}}
}

// CachedSettlementWindowStore serves reads from a short-lived cache in front of another store.
type CachedSettlementWindowStore struct {
	Inner  SettlementWindowStore
	Cache  *cache.TTLCache[*SettlementWindow]
	Hits   int
	Misses int
}

var _ SettlementWindowStore = (*CachedSettlementWindowStore)(nil)

func (c *CachedSettlementWindowStore) Find(code string) (*SettlementWindow, bool) {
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

func (c *CachedSettlementWindowStore) Save(item *SettlementWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementWindowStore) List() []*SettlementWindow {
	return c.Inner.List()
}

func NewCachedSettlementWindowStore(inner SettlementWindowStore, ttl int, clockValue clock.Clock) SettlementWindowStore {
	return &CachedSettlementWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementWindow](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementWindowQuery selects settlement windows. Empty fields match all.
type SettlementWindowQuery struct {
	Segment  string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (s *SettlementWindowQuery) Matches(item *SettlementWindow) bool {
	if s.Segment != "" && text.Normalize(item.Segment) != text.Normalize(s.Segment) {
		return false
	}
	if item.Rate < s.MinRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementWindowQuery) Apply(items []*SettlementWindow) []*SettlementWindow {
	matched := collections.Filter(items, func(candidate *SettlementWindow) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementWindows(store SettlementWindowStore, query *SettlementWindowQuery) []*SettlementWindow {
	return query.Apply(store.List())
}

// SettlementWindowModifier is one step of the settlement window calculation.
type SettlementWindowModifier interface {
	Describe() string
	Adjust(item *SettlementWindow, value float64) float64
}

type CapSettlementWindowAdjuster struct {
	Cap float64
}

var _ SettlementWindowModifier = (*CapSettlementWindowAdjuster)(nil)

func (c *CapSettlementWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSettlementWindowAdjuster) Adjust(item *SettlementWindow, value float64) float64 {
	return min(value, c.Cap)
}

type SegmentSettlementWindowAdjuster struct {
	Factors map[string]float64
}

var _ SettlementWindowModifier = (*SegmentSettlementWindowAdjuster)(nil)

func (s *SegmentSettlementWindowAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentSettlementWindowAdjuster) Adjust(item *SettlementWindow, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredSettlementWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SettlementWindowModifier = (*TieredSettlementWindowAdjuster)(nil)

func (tswa *TieredSettlementWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tswa.Bounds))
}

func (tswa *TieredSettlementWindowAdjuster) Adjust(item *SettlementWindow, value float64) float64 {
	for index := range len(tswa.Bounds) {
		if value <= tswa.Bounds[index] && index < len(tswa.Rates) {
			return value * tswa.Rates[index]
		}
	}
	return value
}

// SettlementWindowEngine runs the settlement window steps in order and keeps a trace of each.
type SettlementWindowEngine struct {
	Steps   []SettlementWindowModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementWindowEngine) Compute(item *SettlementWindow) float64 {
	current := item.AdjustedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SettlementWindowEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementWindowEngine) EvaluateAll(items []*SettlementWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSettlementWindowEngine() *SettlementWindowEngine {
	return &SettlementWindowEngine{
		Steps: []SettlementWindowModifier{
			&CapSettlementWindowAdjuster{Cap: 36630.0},
			&SegmentSettlementWindowAdjuster{Factors: map[string]float64{"south": 0.95}},
			&TieredSettlementWindowAdjuster{Bounds: []float64{5378.0, 9388.0}, Rates: []float64{1.06, 1.19}},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 33178.1,
	}
}

// SettlementWindowView how screens and exports show a settlement window.
type SettlementWindowView struct {
	Code         string
	Title        string
	Rate         string
	Quantity     string
	UpdatedAt    string
	ContactEmail string
	SegmentText  string
	ApprovedText string
	PromoCode    string
	Notes        string
	StatusLabel  string
}

func ToSettlementWindowView(item *SettlementWindow) *SettlementWindowView {
	return &SettlementWindowView{
		Code:         item.Code,
		Title:        item.Title,
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Quantity:     strconv.Itoa(item.Quantity),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		ContactEmail: text.Truncate(item.ContactEmail, 80),
		SegmentText:  item.Segment,
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		PromoCode:    item.PromoCode,
		Notes:        item.Notes,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementWindowViews(items []*SettlementWindow) []*SettlementWindowView {
	views := []*SettlementWindowView{}
	for _, item := range items {
		views = append(views, ToSettlementWindowView(item))
	}
	return views
}

func SumSettlementWindowView(view *SettlementWindowView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedRate + float64(parsedQuantity) + float64(parsedUpdatedAt), nil
}

// SettlementWindowService moves settlement windows through their life cycle and keeps a journal of what it
// did.
type SettlementWindowService struct {
	Store     SettlementWindowStore
	Validator *SettlementWindowValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SettlementWindowEngine
}

func (s *SettlementWindowService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SettlementWindowService) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement window %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SettlementWindowStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *SettlementWindowService) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement window %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SettlementWindowStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *SettlementWindowService) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("settlement window %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SettlementWindowService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewSettlementWindowService(store SettlementWindowStore, clockValue clock.Clock) *SettlementWindowService {
	return &SettlementWindowService{
		Store:     store,
		Validator: DefaultSettlementWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSettlementWindowEngine(),
	}
}

// SettlementWindowBudgetFit counts how many amounts fit in a budget of 56435.0, in order.
func SettlementWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 56435.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SettlementWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
