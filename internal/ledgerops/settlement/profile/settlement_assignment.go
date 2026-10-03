package profile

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

// SettlementAssignmentStatus where a settlement assignment is in its life cycle.
type SettlementAssignmentStatus string

const (
	SettlementAssignmentStatusNew     SettlementAssignmentStatus = "new"
	SettlementAssignmentStatusQueued  SettlementAssignmentStatus = "queued"
	SettlementAssignmentStatusRunning SettlementAssignmentStatus = "running"
	SettlementAssignmentStatusDone    SettlementAssignmentStatus = "done"
	SettlementAssignmentStatusFailed  SettlementAssignmentStatus = "failed"
)

// SettlementAssignment is a settlement assignment. Its code is unique within a tenant.
type SettlementAssignment struct {
	Code            string
	Title           string
	Region          string
	Ratio           float64
	Name            string
	DurationMinutes int
	Phone           string
	Channel         string
	Status          SettlementAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementAssignment) IsTerminal() bool {
	switch s.Status {
	case SettlementAssignmentStatusFailed:
		return true
	}
	return false
}

func (s *SettlementAssignment) CanMoveTo(next SettlementAssignmentStatus) bool {
	switch s.Status {
	case SettlementAssignmentStatusNew:
		switch next {
		case SettlementAssignmentStatusQueued, SettlementAssignmentStatusFailed:
			return true
		}
		return false
	case SettlementAssignmentStatusQueued:
		return next == SettlementAssignmentStatusRunning || next == SettlementAssignmentStatusDone
	case SettlementAssignmentStatusRunning:
		return next == SettlementAssignmentStatusDone || next == SettlementAssignmentStatusFailed
	case SettlementAssignmentStatusDone:
		switch next {
		case SettlementAssignmentStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementAssignment) MoveTo(next SettlementAssignmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement assignment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementAssignment) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Title)
}

func (s *SettlementAssignment) NetTotal() float64 {
	return math.Round((float64(s.DurationMinutes)+s.Ratio)*100) / 100
}

func (s *SettlementAssignment) Copy() *SettlementAssignment {
	return &SettlementAssignment{
		Code:            s.Code,
		Title:           s.Title,
		Region:          s.Region,
		Ratio:           s.Ratio,
		Name:            s.Name,
		DurationMinutes: s.DurationMinutes,
		Phone:           s.Phone,
		Channel:         s.Channel,
		Status:          s.Status,
	}
}

func (s *SettlementAssignment) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewSettlementAssignment starts a settlement assignment in status new.
func NewSettlementAssignment(code string, title string) *SettlementAssignment {
	return &SettlementAssignment{
		Code:            code,
		Title:           title,
		Region:          "",
		Ratio:           0.0,
		Name:            "",
		DurationMinutes: 0,
		Phone:           "",
		Channel:         "",
		Status:          SettlementAssignmentStatusNew,
	}
}

// SettlementAssignmentRule is a rule a settlement assignment must pass. Check returns its problems, or none.
type SettlementAssignmentRule interface {
	Check(item *SettlementAssignment) []string
}

type SettlementAssignmentAllowedTitleRule struct {
	Allowed []string
}

var _ SettlementAssignmentRule = (*SettlementAssignmentAllowedTitleRule)(nil)

func (s *SettlementAssignmentAllowedTitleRule) Check(item *SettlementAssignment) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is not allowed", item.Title)}
	}
	return []string{}
}

type SettlementAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ SettlementAssignmentRule = (*SettlementAssignmentCodeLengthRule)(nil)

func (s *SettlementAssignmentCodeLengthRule) Check(item *SettlementAssignment) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementAssignmentRegionLengthRule struct {
	MaxLength int
}

var _ SettlementAssignmentRule = (*SettlementAssignmentRegionLengthRule)(nil)

func (s *SettlementAssignmentRegionLengthRule) Check(item *SettlementAssignment) []string {
	size := len(item.Region)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementAssignmentRequiredCodeRule struct {
	Message string
}

var _ SettlementAssignmentRule = (*SettlementAssignmentRequiredCodeRule)(nil)

func (s *SettlementAssignmentRequiredCodeRule) Check(item *SettlementAssignment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementAssignmentRequiredTitleRule struct {
	Message string
}

var _ SettlementAssignmentRule = (*SettlementAssignmentRequiredTitleRule)(nil)

func (s *SettlementAssignmentRequiredTitleRule) Check(item *SettlementAssignment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SettlementAssignmentValidator runs every rule of a settlement assignment.
type SettlementAssignmentValidator struct {
	Rules []SettlementAssignmentRule
}

func (s *SettlementAssignmentValidator) Validate(item *SettlementAssignment) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SettlementAssignmentValidator) RequireValid(item *SettlementAssignment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementAssignmentValidator) ValidateAll(items []*SettlementAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementAssignmentValidator() *SettlementAssignmentValidator {
	return &SettlementAssignmentValidator{
		Rules: []SettlementAssignmentRule{
			&SettlementAssignmentAllowedTitleRule{Allowed: []string{}},
			&SettlementAssignmentCodeLengthRule{MaxLength: 64},
			&SettlementAssignmentRegionLengthRule{MaxLength: 16},
			&SettlementAssignmentRequiredCodeRule{Message: "settlement assignment needs a value"},
			&SettlementAssignmentRequiredTitleRule{Message: "settlement assignment needs an entry"},
		},
	}
}

// SettlementAssignmentStore keeps settlement assignments by code.
type SettlementAssignmentStore interface {
	Find(code string) (*SettlementAssignment, bool)
	Save(item *SettlementAssignment)
	Remove(code string) bool
	List() []*SettlementAssignment
}

// MemorySettlementAssignmentStore keeps records in memory, in the order they were first saved.
type MemorySettlementAssignmentStore struct {
	Items map[string]*SettlementAssignment
	Order []string
}

var _ SettlementAssignmentStore = (*MemorySettlementAssignmentStore)(nil)

func (m *MemorySettlementAssignmentStore) Find(code string) (*SettlementAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementAssignmentStore) Save(item *SettlementAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementAssignmentStore) Remove(code string) bool {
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

func (m *MemorySettlementAssignmentStore) List() []*SettlementAssignment {
	out := []*SettlementAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementAssignmentStore() SettlementAssignmentStore {
	return &MemorySettlementAssignmentStore{Items: map[string]*SettlementAssignment{}, Order: []string{}}
}

// CachedSettlementAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedSettlementAssignmentStore struct {
	Inner  SettlementAssignmentStore
	Cache  *cache.TTLCache[*SettlementAssignment]
	Hits   int
	Misses int
}

var _ SettlementAssignmentStore = (*CachedSettlementAssignmentStore)(nil)

func (c *CachedSettlementAssignmentStore) Find(code string) (*SettlementAssignment, bool) {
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

func (c *CachedSettlementAssignmentStore) Save(item *SettlementAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementAssignmentStore) List() []*SettlementAssignment {
	return c.Inner.List()
}

func NewCachedSettlementAssignmentStore(inner SettlementAssignmentStore, ttl int, clockValue clock.Clock) SettlementAssignmentStore {
	return &CachedSettlementAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementAssignment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementAssignmentQuery selects settlement assignments. Empty fields match all.
type SettlementAssignmentQuery struct {
	Region             string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (s *SettlementAssignmentQuery) Matches(item *SettlementAssignment) bool {
	if s.Region != "" && text.Normalize(item.Region) != text.Normalize(s.Region) {
		return false
	}
	if item.DurationMinutes < s.MinDurationMinutes {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementAssignmentQuery) Apply(items []*SettlementAssignment) []*SettlementAssignment {
	matched := collections.Filter(items, func(candidate *SettlementAssignment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementAssignments(store SettlementAssignmentStore, query *SettlementAssignmentQuery) []*SettlementAssignment {
	return query.Apply(store.List())
}

// SettlementAssignmentModifier is one step of the settlement assignment calculation.
type SettlementAssignmentModifier interface {
	Describe() string
	Adjust(item *SettlementAssignment, value float64) float64
}

type RoundingSettlementAssignmentAdjuster struct {
	Step float64
}

var _ SettlementAssignmentModifier = (*RoundingSettlementAssignmentAdjuster)(nil)

func (r *RoundingSettlementAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSettlementAssignmentAdjuster) Adjust(item *SettlementAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type SettlementAssignmentDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ SettlementAssignmentModifier = (*SettlementAssignmentDurationMinutesOffsetAdjuster)(nil)

func (s *SettlementAssignmentDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", s.Weight)
}

func (s *SettlementAssignmentDurationMinutesOffsetAdjuster) Adjust(item *SettlementAssignment, value float64) float64 {
	return value + float64(item.DurationMinutes)*s.Weight
}

type PercentSettlementAssignmentAdjuster struct {
	Percent float64
}

var _ SettlementAssignmentModifier = (*PercentSettlementAssignmentAdjuster)(nil)

func (p *PercentSettlementAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSettlementAssignmentAdjuster) Adjust(item *SettlementAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RegionSettlementAssignmentAdjuster struct {
	Factors map[string]float64
}

var _ SettlementAssignmentModifier = (*RegionSettlementAssignmentAdjuster)(nil)

func (r *RegionSettlementAssignmentAdjuster) Describe() string {
	return "by region"
}

func (r *RegionSettlementAssignmentAdjuster) Adjust(item *SettlementAssignment, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredSettlementAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SettlementAssignmentModifier = (*TieredSettlementAssignmentAdjuster)(nil)

func (tsaa *TieredSettlementAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsaa.Bounds))
}

func (tsaa *TieredSettlementAssignmentAdjuster) Adjust(item *SettlementAssignment, value float64) float64 {
	for index := range len(tsaa.Bounds) {
		if value <= tsaa.Bounds[index] && index < len(tsaa.Rates) {
			return value * tsaa.Rates[index]
		}
	}
	return value
}

// SettlementAssignmentEngine runs the settlement assignment steps in order and keeps a trace of each.
type SettlementAssignmentEngine struct {
	Steps   []SettlementAssignmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementAssignmentEngine) Price(item *SettlementAssignment) float64 {
	current := item.NetTotal()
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

func (s *SettlementAssignmentEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementAssignmentEngine) EvaluateAll(items []*SettlementAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSettlementAssignmentEngine() *SettlementAssignmentEngine {
	return &SettlementAssignmentEngine{
		Steps: []SettlementAssignmentModifier{
			&RoundingSettlementAssignmentAdjuster{Step: 0.5},
			&SettlementAssignmentDurationMinutesOffsetAdjuster{Weight: 0.65},
			&PercentSettlementAssignmentAdjuster{Percent: -4.5},
			&RegionSettlementAssignmentAdjuster{
				Factors: map[string]float64{"online": 1.07, "central": 1.29, "retail": 0.72},
			},
			&TieredSettlementAssignmentAdjuster{
				Bounds: []float64{1254.0, 2588.0, 6360.0, 9991.0},
				Rates:  []float64{0.84, 0.88, 0.93, 0.85},
			},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 17730.5,
	}
}

// SettlementAssignmentView how screens and exports show a settlement assignment.
type SettlementAssignmentView struct {
	Code            string
	Title           string
	Region          string
	Ratio           string
	Name            string
	DurationMinutes string
	PhoneText       string
	Channel         string
	StatusLabel     string
}

func ToSettlementAssignmentView(item *SettlementAssignment) *SettlementAssignmentView {
	return &SettlementAssignmentView{
		Code:            text.Truncate(item.Code, 64),
		Title:           item.Title,
		Region:          item.Region,
		Ratio:           strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Name:            item.Name,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		PhoneText:       item.Phone,
		Channel:         item.Channel,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementAssignmentViews(items []*SettlementAssignment) []*SettlementAssignmentView {
	views := []*SettlementAssignmentView{}
	for _, item := range items {
		views = append(views, ToSettlementAssignmentView(item))
	}
	return views
}

func SumSettlementAssignmentView(view *SettlementAssignmentView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedRatio + float64(parsedDurationMinutes), nil
}

// SettlementAssignmentWorkflow moves settlement assignments through their life cycle and keeps a journal of
// what it did.
type SettlementAssignmentWorkflow struct {
	Store     SettlementAssignmentStore
	Validator *SettlementAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SettlementAssignmentEngine
}

func (s *SettlementAssignmentWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SettlementAssignmentWorkflow) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement assignment %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SettlementAssignmentStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *SettlementAssignmentWorkflow) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement assignment %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SettlementAssignmentStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *SettlementAssignmentWorkflow) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("settlement assignment %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SettlementAssignmentWorkflow) Scan(cutoff int) int {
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

func NewSettlementAssignmentWorkflow(store SettlementAssignmentStore, clockValue clock.Clock) *SettlementAssignmentWorkflow {
	return &SettlementAssignmentWorkflow{
		Store:     store,
		Validator: DefaultSettlementAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSettlementAssignmentEngine(),
	}
}

func SettlementAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// SettlementAssignmentBudgetFit counts how many amounts fit in a budget of 14758.0, in order.
func SettlementAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 14758.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
