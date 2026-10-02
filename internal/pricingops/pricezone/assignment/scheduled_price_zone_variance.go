package assignment

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledPriceZoneVarianceStatus where a scheduled price zone variance is in its life cycle.
type ScheduledPriceZoneVarianceStatus string

const (
	ScheduledPriceZoneVarianceStatusDraft     ScheduledPriceZoneVarianceStatus = "draft"
	ScheduledPriceZoneVarianceStatusPending   ScheduledPriceZoneVarianceStatus = "pending"
	ScheduledPriceZoneVarianceStatusActive    ScheduledPriceZoneVarianceStatus = "active"
	ScheduledPriceZoneVarianceStatusSuspended ScheduledPriceZoneVarianceStatus = "suspended"
	ScheduledPriceZoneVarianceStatusClosed    ScheduledPriceZoneVarianceStatus = "closed"
)

// ScheduledPriceZoneVariance is a scheduled price zone variance. Its code is unique within a tenant.
type ScheduledPriceZoneVariance struct {
	Code        string
	Title       string
	Country     string
	Description string
	WindowDays  int
	Locale      string
	Archived    bool
	Aisle       string
	Pinned      bool
	Status      ScheduledPriceZoneVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledPriceZoneVariance) IsTerminal() bool {
	switch s.Status {
	case ScheduledPriceZoneVarianceStatusClosed:
		return true
	}
	return false
}

func (s *ScheduledPriceZoneVariance) CanMoveTo(next ScheduledPriceZoneVarianceStatus) bool {
	switch s.Status {
	case ScheduledPriceZoneVarianceStatusDraft:
		return next == ScheduledPriceZoneVarianceStatusPending || next == ScheduledPriceZoneVarianceStatusActive
	case ScheduledPriceZoneVarianceStatusPending:
		switch next {
		case ScheduledPriceZoneVarianceStatusActive:
			return true
		}
		return false
	case ScheduledPriceZoneVarianceStatusActive:
		switch next {
		case ScheduledPriceZoneVarianceStatusSuspended, ScheduledPriceZoneVarianceStatusClosed:
			return true
		}
		return false
	case ScheduledPriceZoneVarianceStatusSuspended:
		return next == ScheduledPriceZoneVarianceStatusClosed
	}
	return false
}

func (s *ScheduledPriceZoneVariance) MoveTo(next ScheduledPriceZoneVarianceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled price zone variance %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledPriceZoneVariance) Label() string {
	return fmt.Sprintf("%v %v", "scheduled price zone variance", s.Code)
}

func (s *ScheduledPriceZoneVariance) MeasuredValue() float64 {
	return float64(s.WindowDays)
}

func (s *ScheduledPriceZoneVariance) Copy() *ScheduledPriceZoneVariance {
	return &ScheduledPriceZoneVariance{
		Code:        s.Code,
		Title:       s.Title,
		Country:     s.Country,
		Description: s.Description,
		WindowDays:  s.WindowDays,
		Locale:      s.Locale,
		Archived:    s.Archived,
		Aisle:       s.Aisle,
		Pinned:      s.Pinned,
		Status:      s.Status,
	}
}

func (s *ScheduledPriceZoneVariance) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewScheduledPriceZoneVariance starts a scheduled price zone variance in status draft.
func NewScheduledPriceZoneVariance(code string, title string) *ScheduledPriceZoneVariance {
	return &ScheduledPriceZoneVariance{
		Code:        code,
		Title:       title,
		Country:     "",
		Description: "",
		WindowDays:  0,
		Locale:      "",
		Archived:    false,
		Aisle:       "",
		Pinned:      false,
		Status:      ScheduledPriceZoneVarianceStatusDraft,
	}
}

// ScheduledPriceZoneVarianceRule is a rule a scheduled price zone variance must pass. Check returns its
// problems, or none.
type ScheduledPriceZoneVarianceRule interface {
	Check(item *ScheduledPriceZoneVariance) []string
}

type ScheduledPriceZoneVarianceRequiredCountryRule struct {
	Message string
}

var _ ScheduledPriceZoneVarianceRule = (*ScheduledPriceZoneVarianceRequiredCountryRule)(nil)

func (s *ScheduledPriceZoneVarianceRequiredCountryRule) Check(item *ScheduledPriceZoneVariance) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledPriceZoneVarianceTitleLengthRule struct {
	MaxLength int
}

var _ ScheduledPriceZoneVarianceRule = (*ScheduledPriceZoneVarianceTitleLengthRule)(nil)

func (s *ScheduledPriceZoneVarianceTitleLengthRule) Check(item *ScheduledPriceZoneVariance) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledPriceZoneVarianceRequiredCodeRule struct {
	Message string
}

var _ ScheduledPriceZoneVarianceRule = (*ScheduledPriceZoneVarianceRequiredCodeRule)(nil)

func (s *ScheduledPriceZoneVarianceRequiredCodeRule) Check(item *ScheduledPriceZoneVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScheduledPriceZoneVarianceValidator runs every rule of a scheduled price zone variance.
type ScheduledPriceZoneVarianceValidator struct {
	Rules []ScheduledPriceZoneVarianceRule
}

func (s *ScheduledPriceZoneVarianceValidator) Validate(item *ScheduledPriceZoneVariance) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledPriceZoneVarianceValidator) RequireValid(item *ScheduledPriceZoneVariance) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledPriceZoneVarianceValidator) ValidateAll(items []*ScheduledPriceZoneVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledPriceZoneVarianceValidator() *ScheduledPriceZoneVarianceValidator {
	return &ScheduledPriceZoneVarianceValidator{
		Rules: []ScheduledPriceZoneVarianceRule{
			&ScheduledPriceZoneVarianceRequiredCountryRule{
				Message: "scheduled price zone variance needs an entry",
			},
			&ScheduledPriceZoneVarianceTitleLengthRule{MaxLength: 120},
			&ScheduledPriceZoneVarianceRequiredCodeRule{Message: "scheduled price zone variance needs a value"},
		},
	}
}

// ScheduledPriceZoneVarianceStore keeps scheduled price zone variances by code.
type ScheduledPriceZoneVarianceStore interface {
	Find(code string) (*ScheduledPriceZoneVariance, bool)
	Save(item *ScheduledPriceZoneVariance)
	Remove(code string) bool
	List() []*ScheduledPriceZoneVariance
}

// MemoryScheduledPriceZoneVarianceStore keeps records in memory, in the order they were first saved.
type MemoryScheduledPriceZoneVarianceStore struct {
	Items map[string]*ScheduledPriceZoneVariance
	Order []string
}

var _ ScheduledPriceZoneVarianceStore = (*MemoryScheduledPriceZoneVarianceStore)(nil)

func (m *MemoryScheduledPriceZoneVarianceStore) Find(code string) (*ScheduledPriceZoneVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledPriceZoneVarianceStore) Save(item *ScheduledPriceZoneVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledPriceZoneVarianceStore) Remove(code string) bool {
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

func (m *MemoryScheduledPriceZoneVarianceStore) List() []*ScheduledPriceZoneVariance {
	out := []*ScheduledPriceZoneVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledPriceZoneVarianceStore() ScheduledPriceZoneVarianceStore {
	return &MemoryScheduledPriceZoneVarianceStore{
		Items: map[string]*ScheduledPriceZoneVariance{},
		Order: []string{},
	}
}

// CachedScheduledPriceZoneVarianceStore serves reads from a short-lived cache in front of another store.
type CachedScheduledPriceZoneVarianceStore struct {
	Inner  ScheduledPriceZoneVarianceStore
	Cache  *cache.TTLCache[*ScheduledPriceZoneVariance]
	Hits   int
	Misses int
}

var _ ScheduledPriceZoneVarianceStore = (*CachedScheduledPriceZoneVarianceStore)(nil)

func (c *CachedScheduledPriceZoneVarianceStore) Find(code string) (*ScheduledPriceZoneVariance, bool) {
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

func (c *CachedScheduledPriceZoneVarianceStore) Save(item *ScheduledPriceZoneVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledPriceZoneVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledPriceZoneVarianceStore) List() []*ScheduledPriceZoneVariance {
	return c.Inner.List()
}

func NewCachedScheduledPriceZoneVarianceStore(inner ScheduledPriceZoneVarianceStore, ttl int, clockValue clock.Clock) ScheduledPriceZoneVarianceStore {
	return &CachedScheduledPriceZoneVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledPriceZoneVariance](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledPriceZoneVarianceQuery selects scheduled price zone variances. Empty fields match all.
type ScheduledPriceZoneVarianceQuery struct {
	Country       string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (s *ScheduledPriceZoneVarianceQuery) Matches(item *ScheduledPriceZoneVariance) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
		return false
	}
	if item.WindowDays < s.MinWindowDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledPriceZoneVarianceQuery) Apply(items []*ScheduledPriceZoneVariance) []*ScheduledPriceZoneVariance {
	matched := collections.Filter(items, func(candidate *ScheduledPriceZoneVariance) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledPriceZoneVariances(store ScheduledPriceZoneVarianceStore, query *ScheduledPriceZoneVarianceQuery) []*ScheduledPriceZoneVariance {
	return query.Apply(store.List())
}

// ScheduledPriceZoneVarianceModifier is one step of the scheduled price zone variance calculation.
type ScheduledPriceZoneVarianceModifier interface {
	Describe() string
	Adjust(item *ScheduledPriceZoneVariance, value float64) float64
}

type ScheduledPriceZoneVarianceWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ ScheduledPriceZoneVarianceModifier = (*ScheduledPriceZoneVarianceWindowDaysOffsetAdjuster)(nil)

func (s *ScheduledPriceZoneVarianceWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", s.Weight)
}

func (s *ScheduledPriceZoneVarianceWindowDaysOffsetAdjuster) Adjust(item *ScheduledPriceZoneVariance, value float64) float64 {
	return value + float64(item.WindowDays)*s.Weight
}

type MinimumScheduledPriceZoneVarianceAdjuster struct {
	Minimum float64
}

var _ ScheduledPriceZoneVarianceModifier = (*MinimumScheduledPriceZoneVarianceAdjuster)(nil)

func (m *MinimumScheduledPriceZoneVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledPriceZoneVarianceAdjuster) Adjust(item *ScheduledPriceZoneVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredScheduledPriceZoneVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledPriceZoneVarianceModifier = (*TieredScheduledPriceZoneVarianceAdjuster)(nil)

func (tspzva *TieredScheduledPriceZoneVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tspzva.Bounds))
}

func (tspzva *TieredScheduledPriceZoneVarianceAdjuster) Adjust(item *ScheduledPriceZoneVariance, value float64) float64 {
	for index := range len(tspzva.Bounds) {
		if value <= tspzva.Bounds[index] && index < len(tspzva.Rates) {
			return value * tspzva.Rates[index]
		}
	}
	return value
}

type FlaggedScheduledPriceZoneVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledPriceZoneVarianceModifier = (*FlaggedScheduledPriceZoneVarianceAdjuster)(nil)

func (f *FlaggedScheduledPriceZoneVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledPriceZoneVarianceAdjuster) Adjust(item *ScheduledPriceZoneVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ScheduledPriceZoneVarianceEngine runs the scheduled price zone variance steps in order and keeps a trace of
// each.
type ScheduledPriceZoneVarianceEngine struct {
	Steps   []ScheduledPriceZoneVarianceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledPriceZoneVarianceEngine) Evaluate(item *ScheduledPriceZoneVariance) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ScheduledPriceZoneVarianceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledPriceZoneVarianceEngine) EvaluateAll(items []*ScheduledPriceZoneVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultScheduledPriceZoneVarianceEngine(flagsValue *flags.Registry) *ScheduledPriceZoneVarianceEngine {
	return &ScheduledPriceZoneVarianceEngine{
		Steps: []ScheduledPriceZoneVarianceModifier{
			&ScheduledPriceZoneVarianceWindowDaysOffsetAdjuster{Weight: 1.17},
			&MinimumScheduledPriceZoneVarianceAdjuster{Minimum: 46.1},
			&TieredScheduledPriceZoneVarianceAdjuster{
				Bounds: []float64{1663.0, 2377.0, 5955.0, 6771.0},
				Rates:  []float64{0.94, 0.93, 1.07, 0.91},
			},
			&FlaggedScheduledPriceZoneVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-price-zone-variance-strict",
				Percent: -9.5,
			},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 90607.6,
	}
}

// ScheduledPriceZoneVarianceView how screens and exports show a scheduled price zone variance.
type ScheduledPriceZoneVarianceView struct {
	Code         string
	TitleText    string
	Country      string
	Description  string
	WindowDays   string
	Locale       string
	ArchivedText string
	Aisle        string
	Pinned       string
	StatusLabel  string
}

func ToScheduledPriceZoneVarianceView(item *ScheduledPriceZoneVariance) *ScheduledPriceZoneVarianceView {
	return &ScheduledPriceZoneVarianceView{
		Code:         item.Code,
		TitleText:    item.Title,
		Country:      item.Country,
		Description:  item.Description,
		WindowDays:   strconv.Itoa(item.WindowDays),
		Locale:       item.Locale,
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		Aisle:        text.Truncate(item.Aisle, 40),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledPriceZoneVarianceViews(items []*ScheduledPriceZoneVariance) []*ScheduledPriceZoneVarianceView {
	views := []*ScheduledPriceZoneVarianceView{}
	for _, item := range items {
		views = append(views, ToScheduledPriceZoneVarianceView(item))
	}
	return views
}

func SumScheduledPriceZoneVarianceView(view *ScheduledPriceZoneVarianceView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedWindowDays), nil
}

// NormalizeScheduledPriceZoneVarianceCode puts a scheduled price zone variance code in its canonical SPZV-
// form.
func NormalizeScheduledPriceZoneVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SPZV-") {
		return clean
	}
	return fmt.Sprintf("SPZV-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ScheduledPriceZoneVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func ScheduledPriceZoneVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
