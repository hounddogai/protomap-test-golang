package rule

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

// ShiftTargetStatus where a shift target is in its life cycle.
type ShiftTargetStatus string

const (
	ShiftTargetStatusPlanned    ShiftTargetStatus = "planned"
	ShiftTargetStatusScheduled  ShiftTargetStatus = "scheduled"
	ShiftTargetStatusInProgress ShiftTargetStatus = "in_progress"
	ShiftTargetStatusCompleted  ShiftTargetStatus = "completed"
	ShiftTargetStatusCancelled  ShiftTargetStatus = "cancelled"
)

// ShiftTarget is a shift target as the shift team keeps it.
type ShiftTarget struct {
	Code        string
	Name        string
	Tags        []string
	Source      string
	Description string
	Priority    int
	Pinned      bool
	Version     int
	Ceiling     float64
	Country     string
	Rate        float64
	Status      ShiftTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftTarget) IsTerminal() bool {
	switch s.Status {
	case ShiftTargetStatusCancelled:
		return true
	}
	return false
}

func (s *ShiftTarget) CanMoveTo(next ShiftTargetStatus) bool {
	switch s.Status {
	case ShiftTargetStatusPlanned:
		switch next {
		case ShiftTargetStatusInProgress, ShiftTargetStatusCancelled:
			return true
		}
		return false
	case ShiftTargetStatusScheduled:
		return next == ShiftTargetStatusInProgress || next == ShiftTargetStatusCompleted
	case ShiftTargetStatusInProgress:
		return next == ShiftTargetStatusCancelled
	case ShiftTargetStatusCompleted:
		switch next {
		case ShiftTargetStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *ShiftTarget) MoveTo(next ShiftTargetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift target %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Version += 1
	return nil
}

func (s *ShiftTarget) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *ShiftTarget) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ShiftTarget) WeightedExposure() float64 {
	return math.Round((s.Ceiling+float64(s.Version))*100) / 100
}

func (s *ShiftTarget) Copy() *ShiftTarget {
	return &ShiftTarget{
		Code:        s.Code,
		Name:        s.Name,
		Tags:        s.Tags,
		Source:      s.Source,
		Description: s.Description,
		Priority:    s.Priority,
		Pinned:      s.Pinned,
		Version:     s.Version,
		Ceiling:     s.Ceiling,
		Country:     s.Country,
		Rate:        s.Rate,
		Status:      s.Status,
	}
}

func (s *ShiftTarget) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewShiftTarget starts a shift target in status planned.
func NewShiftTarget(code string, name string) *ShiftTarget {
	return &ShiftTarget{
		Code:        code,
		Name:        name,
		Tags:        []string{},
		Source:      "",
		Description: "",
		Priority:    0,
		Pinned:      false,
		Version:     0,
		Ceiling:     0.0,
		Country:     "",
		Rate:        0.0,
		Status:      ShiftTargetStatusPlanned,
	}
}

// ShiftTargetRule is a rule a shift target must pass. Check returns its problems, or none.
type ShiftTargetRule interface {
	Check(item *ShiftTarget) []string
}

type ShiftTargetRequiredDescriptionRule struct {
	Message string
}

var _ ShiftTargetRule = (*ShiftTargetRequiredDescriptionRule)(nil)

func (s *ShiftTargetRequiredDescriptionRule) Check(item *ShiftTarget) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftTargetRequiredCodeRule struct {
	Message string
}

var _ ShiftTargetRule = (*ShiftTargetRequiredCodeRule)(nil)

func (s *ShiftTargetRequiredCodeRule) Check(item *ShiftTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftTargetCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ ShiftTargetRule = (*ShiftTargetCeilingRangeRule)(nil)

func (s *ShiftTargetCeilingRangeRule) Check(item *ShiftTarget) []string {
	value := item.Ceiling
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, s.Max))
	}
	return problems
}

type ShiftTargetAllowedNameRule struct {
	Allowed []string
}

var _ ShiftTargetRule = (*ShiftTargetAllowedNameRule)(nil)

func (s *ShiftTargetAllowedNameRule) Check(item *ShiftTarget) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is too long", item.Name)}
	}
	return []string{}
}

type ShiftTargetRequiredSourceRule struct {
	Message string
}

var _ ShiftTargetRule = (*ShiftTargetRequiredSourceRule)(nil)

func (s *ShiftTargetRequiredSourceRule) Check(item *ShiftTarget) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShiftTargetValidator runs every rule of a shift target.
type ShiftTargetValidator struct {
	Rules []ShiftTargetRule
}

func (s *ShiftTargetValidator) Validate(item *ShiftTarget) []string {
	problems := []string{}
	for _, ruleValue := range s.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShiftTargetValidator) RequireValid(item *ShiftTarget) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftTargetValidator) ValidateAll(items []*ShiftTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftTargetValidator() *ShiftTargetValidator {
	return &ShiftTargetValidator{
		Rules: []ShiftTargetRule{
			&ShiftTargetRequiredDescriptionRule{Message: "shift target needs a value"},
			&ShiftTargetRequiredCodeRule{Message: "shift target needs an entry"},
			&ShiftTargetCeilingRangeRule{Min: 3.3, Max: 3606.2},
			&ShiftTargetAllowedNameRule{Allowed: []string{"manual", "tiered"}},
			&ShiftTargetRequiredSourceRule{Message: "shift target needs this field"},
		},
	}
}

// ShiftTargetStore keeps shift targets by code.
type ShiftTargetStore interface {
	Find(code string) (*ShiftTarget, bool)
	Save(item *ShiftTarget)
	Remove(code string) bool
	List() []*ShiftTarget
}

// MemoryShiftTargetStore keeps records in memory, in the order they were first saved.
type MemoryShiftTargetStore struct {
	Items map[string]*ShiftTarget
	Order []string
}

var _ ShiftTargetStore = (*MemoryShiftTargetStore)(nil)

func (m *MemoryShiftTargetStore) Find(code string) (*ShiftTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftTargetStore) Save(item *ShiftTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftTargetStore) Remove(code string) bool {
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

func (m *MemoryShiftTargetStore) List() []*ShiftTarget {
	out := []*ShiftTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftTargetStore() ShiftTargetStore {
	return &MemoryShiftTargetStore{Items: map[string]*ShiftTarget{}, Order: []string{}}
}

// CachedShiftTargetStore serves reads from a short-lived cache in front of another store.
type CachedShiftTargetStore struct {
	Inner  ShiftTargetStore
	Cache  *cache.TTLCache[*ShiftTarget]
	Hits   int
	Misses int
}

var _ ShiftTargetStore = (*CachedShiftTargetStore)(nil)

func (c *CachedShiftTargetStore) Find(code string) (*ShiftTarget, bool) {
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

func (c *CachedShiftTargetStore) Save(item *ShiftTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftTargetStore) List() []*ShiftTarget {
	return c.Inner.List()
}

func NewCachedShiftTargetStore(inner ShiftTargetStore, ttl int, clockValue clock.Clock) ShiftTargetStore {
	return &CachedShiftTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftTarget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftTargetQuery selects shift targets. Empty fields match all.
type ShiftTargetQuery struct {
	Source      string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (s *ShiftTargetQuery) Matches(item *ShiftTarget) bool {
	if s.Source != "" && text.Normalize(item.Source) != text.Normalize(s.Source) {
		return false
	}
	if item.Priority < s.MinPriority {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftTargetQuery) Apply(items []*ShiftTarget) []*ShiftTarget {
	matched := collections.Filter(items, func(candidate *ShiftTarget) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftTargets(store ShiftTargetStore, query *ShiftTargetQuery) []*ShiftTarget {
	return query.Apply(store.List())
}

// ShiftTargetStep is one step of the shift target calculation.
type ShiftTargetStep interface {
	Describe() string
	Adjust(item *ShiftTarget, value float64) float64
}

type ShiftTargetRateOffsetAdjuster struct {
	Weight float64
}

var _ ShiftTargetStep = (*ShiftTargetRateOffsetAdjuster)(nil)

func (s *ShiftTargetRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", s.Weight)
}

func (s *ShiftTargetRateOffsetAdjuster) Adjust(item *ShiftTarget, value float64) float64 {
	return value + item.Rate*s.Weight
}

type PercentShiftTargetAdjuster struct {
	Percent float64
}

var _ ShiftTargetStep = (*PercentShiftTargetAdjuster)(nil)

func (p *PercentShiftTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShiftTargetAdjuster) Adjust(item *ShiftTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SourceShiftTargetAdjuster struct {
	Factors map[string]float64
}

var _ ShiftTargetStep = (*SourceShiftTargetAdjuster)(nil)

func (s *SourceShiftTargetAdjuster) Describe() string {
	return "by source"
}

func (s *SourceShiftTargetAdjuster) Adjust(item *ShiftTarget, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapShiftTargetAdjuster struct {
	Cap float64
}

var _ ShiftTargetStep = (*CapShiftTargetAdjuster)(nil)

func (c *CapShiftTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShiftTargetAdjuster) Adjust(item *ShiftTarget, value float64) float64 {
	return min(value, c.Cap)
}

// ShiftTargetEngine runs the shift target steps in order and keeps a trace of each.
type ShiftTargetEngine struct {
	Steps   []ShiftTargetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftTargetEngine) Price(item *ShiftTarget) float64 {
	current := item.WeightedExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShiftTargetEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftTargetEngine) EvaluateAll(items []*ShiftTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShiftTargetEngine() *ShiftTargetEngine {
	return &ShiftTargetEngine{
		Steps: []ShiftTargetStep{
			&ShiftTargetRateOffsetAdjuster{Weight: 0.85},
			&PercentShiftTargetAdjuster{Percent: 7.2},
			&SourceShiftTargetAdjuster{Factors: map[string]float64{"north": 1.18, "west": 1.04}},
			&CapShiftTargetAdjuster{Cap: 27068.0},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 46294.4,
	}
}

// ShiftTargetView how screens and exports show a shift target.
type ShiftTargetView struct {
	CodeText     string
	NameText     string
	Source       string
	Description  string
	PriorityText string
	Pinned       string
	Version      string
	Ceiling      string
	CountryText  string
	Rate         string
	StatusLabel  string
}

func ToShiftTargetView(item *ShiftTarget) *ShiftTargetView {
	return &ShiftTargetView{
		CodeText:     item.Code,
		NameText:     item.Name,
		Source:       text.Truncate(item.Source, 80),
		Description:  text.Truncate(item.Description, 64),
		PriorityText: strconv.Itoa(item.Priority),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		Version:      strconv.Itoa(item.Version),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		CountryText:  item.Country,
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToShiftTargetViews(items []*ShiftTarget) []*ShiftTargetView {
	views := []*ShiftTargetView{}
	for _, item := range items {
		views = append(views, ToShiftTargetView(item))
	}
	return views
}

func SumShiftTargetView(view *ShiftTargetView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return float64(parsedPriority) + float64(parsedVersion) + parsedCeiling, nil
}

// ShiftTargetDesk moves shift targets through their life cycle and keeps a journal of what it did.
type ShiftTargetDesk struct {
	Store     ShiftTargetStore
	Validator *ShiftTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShiftTargetEngine
}

func (s *ShiftTargetDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftTargetDesk) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift target %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftTargetStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *ShiftTargetDesk) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift target %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftTargetStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *ShiftTargetDesk) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shift target %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShiftTargetDesk) Audit(cutoff int) int {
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

func NewShiftTargetDesk(store ShiftTargetStore, clockValue clock.Clock) *ShiftTargetDesk {
	return &ShiftTargetDesk{
		Store:     store,
		Validator: DefaultShiftTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShiftTargetEngine(),
	}
}

func ShiftTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.76
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ShiftTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeShiftTargetCode puts a shift target code in its canonical ST- form.
func NormalizeShiftTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ST-") {
		return clean
	}
	return fmt.Sprintf("ST-%v", strings.ReplaceAll(clean, " ", "-"))
}
