package digest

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

// ScheduledAttributionOverrideStatus where a scheduled attribution override is in its life cycle.
type ScheduledAttributionOverrideStatus string

const (
	ScheduledAttributionOverrideStatusDraft     ScheduledAttributionOverrideStatus = "draft"
	ScheduledAttributionOverrideStatusPending   ScheduledAttributionOverrideStatus = "pending"
	ScheduledAttributionOverrideStatusActive    ScheduledAttributionOverrideStatus = "active"
	ScheduledAttributionOverrideStatusSuspended ScheduledAttributionOverrideStatus = "suspended"
	ScheduledAttributionOverrideStatusClosed    ScheduledAttributionOverrideStatus = "closed"
)

// ScheduledAttributionOverride is one scheduled attribution override, with what the planners need to act on
// it.
type ScheduledAttributionOverride struct {
	Code     string
	Label    string
	Category string
	Locale   string
	Region   string
	Country  string
	Amount   float64
	Status   ScheduledAttributionOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledAttributionOverride) IsTerminal() bool {
	switch s.Status {
	case ScheduledAttributionOverrideStatusClosed:
		return true
	}
	return false
}

func (s *ScheduledAttributionOverride) CanMoveTo(next ScheduledAttributionOverrideStatus) bool {
	switch s.Status {
	case ScheduledAttributionOverrideStatusDraft:
		switch next {
		case ScheduledAttributionOverrideStatusActive, ScheduledAttributionOverrideStatusClosed:
			return true
		}
		return false
	case ScheduledAttributionOverrideStatusPending:
		return next == ScheduledAttributionOverrideStatusSuspended || next == ScheduledAttributionOverrideStatusClosed
	case ScheduledAttributionOverrideStatusActive:
		return next == ScheduledAttributionOverrideStatusSuspended || next == ScheduledAttributionOverrideStatusClosed
	case ScheduledAttributionOverrideStatusSuspended:
		switch next {
		case ScheduledAttributionOverrideStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledAttributionOverride) MoveTo(next ScheduledAttributionOverrideStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled attribution override %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledAttributionOverride) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *ScheduledAttributionOverride) MeasuredValue() float64 {
	return s.Amount
}

func (s *ScheduledAttributionOverride) Copy() *ScheduledAttributionOverride {
	return &ScheduledAttributionOverride{
		Code:     s.Code,
		Label:    s.Label,
		Category: s.Category,
		Locale:   s.Locale,
		Region:   s.Region,
		Country:  s.Country,
		Amount:   s.Amount,
		Status:   s.Status,
	}
}

func (s *ScheduledAttributionOverride) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewScheduledAttributionOverride starts a scheduled attribution override in status draft.
func NewScheduledAttributionOverride(code string, label string) *ScheduledAttributionOverride {
	return &ScheduledAttributionOverride{
		Code:     code,
		Label:    label,
		Category: "",
		Locale:   "",
		Region:   "",
		Country:  "",
		Amount:   0.0,
		Status:   ScheduledAttributionOverrideStatusDraft,
	}
}

// ScheduledAttributionOverrideRule is a rule a scheduled attribution override must pass. Check returns its
// problems, or none.
type ScheduledAttributionOverrideRule interface {
	Check(item *ScheduledAttributionOverride) []string
}

type ScheduledAttributionOverrideAllowedCategoryRule struct {
	Allowed []string
}

var _ ScheduledAttributionOverrideRule = (*ScheduledAttributionOverrideAllowedCategoryRule)(nil)

func (s *ScheduledAttributionOverrideAllowedCategoryRule) Check(item *ScheduledAttributionOverride) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Category)) {
		return []string{fmt.Sprintf("category %v is missing", item.Category)}
	}
	return []string{}
}

type ScheduledAttributionOverrideRequiredLabelRule struct {
	Message string
}

var _ ScheduledAttributionOverrideRule = (*ScheduledAttributionOverrideRequiredLabelRule)(nil)

func (s *ScheduledAttributionOverrideRequiredLabelRule) Check(item *ScheduledAttributionOverride) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledAttributionOverrideRequiredCodeRule struct {
	Message string
}

var _ ScheduledAttributionOverrideRule = (*ScheduledAttributionOverrideRequiredCodeRule)(nil)

func (s *ScheduledAttributionOverrideRequiredCodeRule) Check(item *ScheduledAttributionOverride) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledAttributionOverrideLocaleLengthRule struct {
	MaxLength int
}

var _ ScheduledAttributionOverrideRule = (*ScheduledAttributionOverrideLocaleLengthRule)(nil)

func (s *ScheduledAttributionOverrideLocaleLengthRule) Check(item *ScheduledAttributionOverride) []string {
	size := len(item.Locale)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScheduledAttributionOverrideValidator runs every rule of a scheduled attribution override.
type ScheduledAttributionOverrideValidator struct {
	Rules []ScheduledAttributionOverrideRule
}

func (s *ScheduledAttributionOverrideValidator) Validate(item *ScheduledAttributionOverride) []string {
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

func (s *ScheduledAttributionOverrideValidator) RequireValid(item *ScheduledAttributionOverride) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledAttributionOverrideValidator) ValidateAll(items []*ScheduledAttributionOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledAttributionOverrideValidator() *ScheduledAttributionOverrideValidator {
	return &ScheduledAttributionOverrideValidator{
		Rules: []ScheduledAttributionOverrideRule{
			&ScheduledAttributionOverrideAllowedCategoryRule{Allowed: []string{}},
			&ScheduledAttributionOverrideRequiredLabelRule{
				Message: "scheduled attribution override needs this field",
			},
			&ScheduledAttributionOverrideRequiredCodeRule{
				Message: "scheduled attribution override needs an entry",
			},
			&ScheduledAttributionOverrideLocaleLengthRule{MaxLength: 32},
		},
	}
}

// ScheduledAttributionOverrideStore keeps scheduled attribution overrides by code.
type ScheduledAttributionOverrideStore interface {
	Find(code string) (*ScheduledAttributionOverride, bool)
	Save(item *ScheduledAttributionOverride)
	Remove(code string) bool
	List() []*ScheduledAttributionOverride
}

// MemoryScheduledAttributionOverrideStore keeps records in memory, in the order they were first saved.
type MemoryScheduledAttributionOverrideStore struct {
	Items map[string]*ScheduledAttributionOverride
	Order []string
}

var _ ScheduledAttributionOverrideStore = (*MemoryScheduledAttributionOverrideStore)(nil)

func (m *MemoryScheduledAttributionOverrideStore) Find(code string) (*ScheduledAttributionOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledAttributionOverrideStore) Save(item *ScheduledAttributionOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledAttributionOverrideStore) Remove(code string) bool {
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

func (m *MemoryScheduledAttributionOverrideStore) List() []*ScheduledAttributionOverride {
	out := []*ScheduledAttributionOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledAttributionOverrideStore() ScheduledAttributionOverrideStore {
	return &MemoryScheduledAttributionOverrideStore{
		Items: map[string]*ScheduledAttributionOverride{},
		Order: []string{},
	}
}

// CachedScheduledAttributionOverrideStore serves reads from a short-lived cache in front of another store.
type CachedScheduledAttributionOverrideStore struct {
	Inner  ScheduledAttributionOverrideStore
	Cache  *cache.TTLCache[*ScheduledAttributionOverride]
	Hits   int
	Misses int
}

var _ ScheduledAttributionOverrideStore = (*CachedScheduledAttributionOverrideStore)(nil)

func (c *CachedScheduledAttributionOverrideStore) Find(code string) (*ScheduledAttributionOverride, bool) {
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

func (c *CachedScheduledAttributionOverrideStore) Save(item *ScheduledAttributionOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledAttributionOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledAttributionOverrideStore) List() []*ScheduledAttributionOverride {
	return c.Inner.List()
}

func NewCachedScheduledAttributionOverrideStore(inner ScheduledAttributionOverrideStore, ttl int, clockValue clock.Clock) ScheduledAttributionOverrideStore {
	return &CachedScheduledAttributionOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledAttributionOverride](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledAttributionOverrideQuery selects scheduled attribution overrides. Empty fields match all.
type ScheduledAttributionOverrideQuery struct {
	Category  string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (s *ScheduledAttributionOverrideQuery) Matches(item *ScheduledAttributionOverride) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.Amount < s.MinAmount {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledAttributionOverrideQuery) Apply(items []*ScheduledAttributionOverride) []*ScheduledAttributionOverride {
	matched := collections.Filter(items, func(candidate *ScheduledAttributionOverride) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledAttributionOverrides(store ScheduledAttributionOverrideStore, query *ScheduledAttributionOverrideQuery) []*ScheduledAttributionOverride {
	return query.Apply(store.List())
}

// ScheduledAttributionOverrideFactor is one step of the scheduled attribution override calculation.
type ScheduledAttributionOverrideFactor interface {
	Describe() string
	Adjust(item *ScheduledAttributionOverride, value float64) float64
}

type RoundingScheduledAttributionOverrideAdjuster struct {
	Step float64
}

var _ ScheduledAttributionOverrideFactor = (*RoundingScheduledAttributionOverrideAdjuster)(nil)

func (r *RoundingScheduledAttributionOverrideAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledAttributionOverrideAdjuster) Adjust(item *ScheduledAttributionOverride, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredScheduledAttributionOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledAttributionOverrideFactor = (*TieredScheduledAttributionOverrideAdjuster)(nil)

func (tsaoa *TieredScheduledAttributionOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsaoa.Bounds))
}

func (tsaoa *TieredScheduledAttributionOverrideAdjuster) Adjust(item *ScheduledAttributionOverride, value float64) float64 {
	for index := range len(tsaoa.Bounds) {
		if value <= tsaoa.Bounds[index] && index < len(tsaoa.Rates) {
			return value * tsaoa.Rates[index]
		}
	}
	return value
}

type CategoryScheduledAttributionOverrideAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledAttributionOverrideFactor = (*CategoryScheduledAttributionOverrideAdjuster)(nil)

func (c *CategoryScheduledAttributionOverrideAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryScheduledAttributionOverrideAdjuster) Adjust(item *ScheduledAttributionOverride, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapScheduledAttributionOverrideAdjuster struct {
	Cap float64
}

var _ ScheduledAttributionOverrideFactor = (*CapScheduledAttributionOverrideAdjuster)(nil)

func (c *CapScheduledAttributionOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledAttributionOverrideAdjuster) Adjust(item *ScheduledAttributionOverride, value float64) float64 {
	return min(value, c.Cap)
}

// ScheduledAttributionOverrideEngine runs the scheduled attribution override steps in order and keeps a trace
// of each.
type ScheduledAttributionOverrideEngine struct {
	Steps   []ScheduledAttributionOverrideFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledAttributionOverrideEngine) Compute(item *ScheduledAttributionOverride) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledAttributionOverrideEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledAttributionOverrideEngine) EvaluateAll(items []*ScheduledAttributionOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultScheduledAttributionOverrideEngine() *ScheduledAttributionOverrideEngine {
	return &ScheduledAttributionOverrideEngine{
		Steps: []ScheduledAttributionOverrideFactor{
			&RoundingScheduledAttributionOverrideAdjuster{Step: 0.25},
			&TieredScheduledAttributionOverrideAdjuster{
				Bounds: []float64{4189.0, 6028.0, 8964.0, 9946.0},
				Rates:  []float64{0.88, 0.91, 0.94, 1.02},
			},
			&CategoryScheduledAttributionOverrideAdjuster{
				Factors: map[string]float64{"retail": 1.06, "south": 1.31},
			},
			&CapScheduledAttributionOverrideAdjuster{Cap: 34492.0},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 77852.6,
	}
}

// ScheduledAttributionOverrideView how screens and exports show a scheduled attribution override.
type ScheduledAttributionOverrideView struct {
	CodeText     string
	Label        string
	CategoryText string
	Locale       string
	Region       string
	Country      string
	AmountText   string
	StatusLabel  string
}

func ToScheduledAttributionOverrideView(item *ScheduledAttributionOverride) *ScheduledAttributionOverrideView {
	return &ScheduledAttributionOverrideView{
		CodeText:     item.Code,
		Label:        text.Truncate(item.Label, 64),
		CategoryText: item.Category,
		Locale:       item.Locale,
		Region:       text.Truncate(item.Region, 40),
		Country:      item.Country,
		AmountText:   strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledAttributionOverrideViews(items []*ScheduledAttributionOverride) []*ScheduledAttributionOverrideView {
	views := []*ScheduledAttributionOverrideView{}
	for _, item := range items {
		views = append(views, ToScheduledAttributionOverrideView(item))
	}
	return views
}

func SumScheduledAttributionOverrideView(view *ScheduledAttributionOverrideView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// ScheduledAttributionOverrideManager moves scheduled attribution overrides through their life cycle and
// keeps a journal of what it did.
type ScheduledAttributionOverrideManager struct {
	Store     ScheduledAttributionOverrideStore
	Validator *ScheduledAttributionOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScheduledAttributionOverrideEngine
}

func (s *ScheduledAttributionOverrideManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledAttributionOverrideManager) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled attribution override %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledAttributionOverrideStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *ScheduledAttributionOverrideManager) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled attribution override %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledAttributionOverrideStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *ScheduledAttributionOverrideManager) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scheduled attribution override %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScheduledAttributionOverrideManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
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

func NewScheduledAttributionOverrideManager(store ScheduledAttributionOverrideStore, clockValue clock.Clock) *ScheduledAttributionOverrideManager {
	return &ScheduledAttributionOverrideManager{
		Store:     store,
		Validator: DefaultScheduledAttributionOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScheduledAttributionOverrideEngine(),
	}
}

func ScheduledAttributionOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// NormalizeScheduledAttributionOverrideCode puts a scheduled attribution override code in its canonical SAO-
// form.
func NormalizeScheduledAttributionOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SAO-") {
		return clean
	}
	return fmt.Sprintf("SAO-%v", strings.ReplaceAll(clean, " ", "-"))
}
