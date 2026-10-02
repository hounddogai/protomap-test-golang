package bundle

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

// ShipFromStoreBaselineStatus where a ship from store baseline is in its life cycle.
type ShipFromStoreBaselineStatus string

const (
	ShipFromStoreBaselineStatusPlanned    ShipFromStoreBaselineStatus = "planned"
	ShipFromStoreBaselineStatusScheduled  ShipFromStoreBaselineStatus = "scheduled"
	ShipFromStoreBaselineStatusInProgress ShipFromStoreBaselineStatus = "in_progress"
	ShipFromStoreBaselineStatusCompleted  ShipFromStoreBaselineStatus = "completed"
	ShipFromStoreBaselineStatusCancelled  ShipFromStoreBaselineStatus = "cancelled"
)

// ShipFromStoreBaseline is a ship from store baseline. Its code is unique within a tenant.
type ShipFromStoreBaseline struct {
	Code     string
	Title    string
	Attempts int
	Locale   string
	Phone    string
	Status   ShipFromStoreBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreBaseline) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreBaselineStatusCancelled:
		return true
	}
	return false
}

func (s *ShipFromStoreBaseline) CanMoveTo(next ShipFromStoreBaselineStatus) bool {
	switch s.Status {
	case ShipFromStoreBaselineStatusPlanned:
		switch next {
		case ShipFromStoreBaselineStatusInProgress:
			return true
		}
		return false
	case ShipFromStoreBaselineStatusScheduled:
		switch next {
		case ShipFromStoreBaselineStatusCancelled:
			return true
		}
		return false
	case ShipFromStoreBaselineStatusInProgress:
		switch next {
		case ShipFromStoreBaselineStatusCompleted:
			return true
		}
		return false
	case ShipFromStoreBaselineStatusCompleted:
		switch next {
		case ShipFromStoreBaselineStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *ShipFromStoreBaseline) MoveTo(next ShipFromStoreBaselineStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store baseline %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreBaseline) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *ShipFromStoreBaseline) MeasuredValue() float64 {
	return float64(s.Attempts)
}

func (s *ShipFromStoreBaseline) Copy() *ShipFromStoreBaseline {
	return &ShipFromStoreBaseline{
		Code:     s.Code,
		Title:    s.Title,
		Attempts: s.Attempts,
		Locale:   s.Locale,
		Phone:    s.Phone,
		Status:   s.Status,
	}
}

func (s *ShipFromStoreBaseline) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewShipFromStoreBaseline starts a ship from store baseline in status planned.
func NewShipFromStoreBaseline(code string, title string) *ShipFromStoreBaseline {
	return &ShipFromStoreBaseline{
		Code:     code,
		Title:    title,
		Attempts: 0,
		Locale:   "",
		Phone:    "",
		Status:   ShipFromStoreBaselineStatusPlanned,
	}
}

// ShipFromStoreBaselineRule is a rule a ship from store baseline must pass. Check returns its problems, or
// none.
type ShipFromStoreBaselineRule interface {
	Check(item *ShipFromStoreBaseline) []string
}

type ShipFromStoreBaselineRequiredCodeRule struct {
	Message string
}

var _ ShipFromStoreBaselineRule = (*ShipFromStoreBaselineRequiredCodeRule)(nil)

func (s *ShipFromStoreBaselineRequiredCodeRule) Check(item *ShipFromStoreBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreBaselineLocaleLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreBaselineRule = (*ShipFromStoreBaselineLocaleLengthRule)(nil)

func (s *ShipFromStoreBaselineLocaleLengthRule) Check(item *ShipFromStoreBaseline) []string {
	size := len(item.Locale)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreBaselineAttemptsRangeRule struct {
	Min int
	Max int
}

var _ ShipFromStoreBaselineRule = (*ShipFromStoreBaselineAttemptsRangeRule)(nil)

func (s *ShipFromStoreBaselineAttemptsRangeRule) Check(item *ShipFromStoreBaseline) []string {
	value := item.Attempts
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// ShipFromStoreBaselineValidator runs every rule of a ship from store baseline.
type ShipFromStoreBaselineValidator struct {
	Rules []ShipFromStoreBaselineRule
}

func (s *ShipFromStoreBaselineValidator) Validate(item *ShipFromStoreBaseline) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShipFromStoreBaselineValidator) RequireValid(item *ShipFromStoreBaseline) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreBaselineValidator) ValidateAll(items []*ShipFromStoreBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreBaselineValidator() *ShipFromStoreBaselineValidator {
	return &ShipFromStoreBaselineValidator{
		Rules: []ShipFromStoreBaselineRule{
			&ShipFromStoreBaselineRequiredCodeRule{Message: "ship from store baseline needs a value"},
			&ShipFromStoreBaselineLocaleLengthRule{MaxLength: 1000},
			&ShipFromStoreBaselineAttemptsRangeRule{Min: 64, Max: 3600},
		},
	}
}

// ShipFromStoreBaselineStore keeps ship from store baselines by code.
type ShipFromStoreBaselineStore interface {
	Find(code string) (*ShipFromStoreBaseline, bool)
	Save(item *ShipFromStoreBaseline)
	Remove(code string) bool
	List() []*ShipFromStoreBaseline
}

// MemoryShipFromStoreBaselineStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStoreBaselineStore struct {
	Items map[string]*ShipFromStoreBaseline
	Order []string
}

var _ ShipFromStoreBaselineStore = (*MemoryShipFromStoreBaselineStore)(nil)

func (m *MemoryShipFromStoreBaselineStore) Find(code string) (*ShipFromStoreBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStoreBaselineStore) Save(item *ShipFromStoreBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStoreBaselineStore) Remove(code string) bool {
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

func (m *MemoryShipFromStoreBaselineStore) List() []*ShipFromStoreBaseline {
	out := []*ShipFromStoreBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStoreBaselineStore() ShipFromStoreBaselineStore {
	return &MemoryShipFromStoreBaselineStore{Items: map[string]*ShipFromStoreBaseline{}, Order: []string{}}
}

// CachedShipFromStoreBaselineStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStoreBaselineStore struct {
	Inner  ShipFromStoreBaselineStore
	Cache  *cache.TTLCache[*ShipFromStoreBaseline]
	Hits   int
	Misses int
}

var _ ShipFromStoreBaselineStore = (*CachedShipFromStoreBaselineStore)(nil)

func (c *CachedShipFromStoreBaselineStore) Find(code string) (*ShipFromStoreBaseline, bool) {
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

func (c *CachedShipFromStoreBaselineStore) Save(item *ShipFromStoreBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStoreBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStoreBaselineStore) List() []*ShipFromStoreBaseline {
	return c.Inner.List()
}

func NewCachedShipFromStoreBaselineStore(inner ShipFromStoreBaselineStore, ttl int, clockValue clock.Clock) ShipFromStoreBaselineStore {
	return &CachedShipFromStoreBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStoreBaseline](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStoreBaselineQuery selects ship from store baselines. Empty fields match all.
type ShipFromStoreBaselineQuery struct {
	Locale      string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (s *ShipFromStoreBaselineQuery) Matches(item *ShipFromStoreBaseline) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.Attempts < s.MinAttempts {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShipFromStoreBaselineQuery) Apply(items []*ShipFromStoreBaseline) []*ShipFromStoreBaseline {
	matched := collections.Filter(items, func(candidate *ShipFromStoreBaseline) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStoreBaselines(store ShipFromStoreBaselineStore, query *ShipFromStoreBaselineQuery) []*ShipFromStoreBaseline {
	return query.Apply(store.List())
}

// ShipFromStoreBaselineModifier is one step of the ship from store baseline calculation.
type ShipFromStoreBaselineModifier interface {
	Describe() string
	Adjust(item *ShipFromStoreBaseline, value float64) float64
}

type CapShipFromStoreBaselineAdjuster struct {
	Cap float64
}

var _ ShipFromStoreBaselineModifier = (*CapShipFromStoreBaselineAdjuster)(nil)

func (c *CapShipFromStoreBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShipFromStoreBaselineAdjuster) Adjust(item *ShipFromStoreBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingShipFromStoreBaselineAdjuster struct {
	Step float64
}

var _ ShipFromStoreBaselineModifier = (*RoundingShipFromStoreBaselineAdjuster)(nil)

func (r *RoundingShipFromStoreBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShipFromStoreBaselineAdjuster) Adjust(item *ShipFromStoreBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumShipFromStoreBaselineAdjuster struct {
	Minimum float64
}

var _ ShipFromStoreBaselineModifier = (*MinimumShipFromStoreBaselineAdjuster)(nil)

func (m *MinimumShipFromStoreBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShipFromStoreBaselineAdjuster) Adjust(item *ShipFromStoreBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedShipFromStoreBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShipFromStoreBaselineModifier = (*FlaggedShipFromStoreBaselineAdjuster)(nil)

func (f *FlaggedShipFromStoreBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShipFromStoreBaselineAdjuster) Adjust(item *ShipFromStoreBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentShipFromStoreBaselineAdjuster struct {
	Percent float64
}

var _ ShipFromStoreBaselineModifier = (*PercentShipFromStoreBaselineAdjuster)(nil)

func (p *PercentShipFromStoreBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShipFromStoreBaselineAdjuster) Adjust(item *ShipFromStoreBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ShipFromStoreBaselineEngine runs the ship from store baseline steps in order and keeps a trace of each.
type ShipFromStoreBaselineEngine struct {
	Steps   []ShipFromStoreBaselineModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShipFromStoreBaselineEngine) Evaluate(item *ShipFromStoreBaseline) float64 {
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

func (s *ShipFromStoreBaselineEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShipFromStoreBaselineEngine) EvaluateAll(items []*ShipFromStoreBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultShipFromStoreBaselineEngine(flagsValue *flags.Registry) *ShipFromStoreBaselineEngine {
	return &ShipFromStoreBaselineEngine{
		Steps: []ShipFromStoreBaselineModifier{
			&CapShipFromStoreBaselineAdjuster{Cap: 4743.0},
			&RoundingShipFromStoreBaselineAdjuster{Step: 0.5},
			&MinimumShipFromStoreBaselineAdjuster{Minimum: 43.2},
			&FlaggedShipFromStoreBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "ship-from-store-baseline-strict",
				Percent: -3.1,
			},
			&PercentShipFromStoreBaselineAdjuster{Percent: 22.2},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 68236.4,
	}
}

// ShipFromStoreBaselineView how screens and exports show a ship from store baseline.
type ShipFromStoreBaselineView struct {
	Code        string
	Title       string
	Attempts    string
	Locale      string
	Phone       string
	StatusLabel string
}

func ToShipFromStoreBaselineView(item *ShipFromStoreBaseline) *ShipFromStoreBaselineView {
	return &ShipFromStoreBaselineView{
		Code:        item.Code,
		Title:       item.Title,
		Attempts:    strconv.Itoa(item.Attempts),
		Locale:      item.Locale,
		Phone:       item.Phone,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStoreBaselineViews(items []*ShipFromStoreBaseline) []*ShipFromStoreBaselineView {
	views := []*ShipFromStoreBaselineView{}
	for _, item := range items {
		views = append(views, ToShipFromStoreBaselineView(item))
	}
	return views
}

func SumShipFromStoreBaselineView(view *ShipFromStoreBaselineView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedAttempts), nil
}

// ClassifyShipFromStoreBaseline names the band a ship from store baseline score falls in.
func ClassifyShipFromStoreBaseline(score float64) string {
	if score < 34.3 {
		return "high"
	}
	if score < 75.5 {
		return "watch"
	}
	return "low"
}

func ShipFromStoreBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func ShipFromStoreBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
