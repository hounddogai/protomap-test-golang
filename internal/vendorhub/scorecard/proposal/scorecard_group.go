package proposal

import (
	"fmt"
	"math"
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

// ScorecardGroupStatus where a scorecard group is in its life cycle.
type ScorecardGroupStatus string

const (
	ScorecardGroupStatusNew     ScorecardGroupStatus = "new"
	ScorecardGroupStatusQueued  ScorecardGroupStatus = "queued"
	ScorecardGroupStatusRunning ScorecardGroupStatus = "running"
	ScorecardGroupStatusDone    ScorecardGroupStatus = "done"
	ScorecardGroupStatusFailed  ScorecardGroupStatus = "failed"
)

// ScorecardGroup is the record of a scorecard group and its current status.
type ScorecardGroup struct {
	Code       string
	Label      string
	Attributes map[string]string
	Capacity   int
	Budget     float64
	Status     ScorecardGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardGroup) IsTerminal() bool {
	switch s.Status {
	case ScorecardGroupStatusFailed:
		return true
	}
	return false
}

func (s *ScorecardGroup) CanMoveTo(next ScorecardGroupStatus) bool {
	switch s.Status {
	case ScorecardGroupStatusNew:
		switch next {
		case ScorecardGroupStatusDone, ScorecardGroupStatusFailed:
			return true
		}
		return false
	case ScorecardGroupStatusQueued:
		return next == ScorecardGroupStatusDone || next == ScorecardGroupStatusFailed
	case ScorecardGroupStatusRunning:
		switch next {
		case ScorecardGroupStatusFailed:
			return true
		}
		return false
	case ScorecardGroupStatusDone:
		switch next {
		case ScorecardGroupStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *ScorecardGroup) MoveTo(next ScorecardGroupStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard group %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardGroup) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *ScorecardGroup) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *ScorecardGroup) WeightedTotal() float64 {
	return math.Round((s.Budget+float64(s.Capacity))*100) / 100
}

func (s *ScorecardGroup) Copy() *ScorecardGroup {
	return &ScorecardGroup{
		Code:       s.Code,
		Label:      s.Label,
		Attributes: s.Attributes,
		Capacity:   s.Capacity,
		Budget:     s.Budget,
		Status:     s.Status,
	}
}

func (s *ScorecardGroup) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScorecardGroup starts a scorecard group in status new.
func NewScorecardGroup(code string, label string) *ScorecardGroup {
	return &ScorecardGroup{
		Code:       code,
		Label:      label,
		Attributes: map[string]string{},
		Capacity:   0,
		Budget:     0.0,
		Status:     ScorecardGroupStatusNew,
	}
}

// ScorecardGroupRule is a rule a scorecard group must pass. Check returns its problems, or none.
type ScorecardGroupRule interface {
	Check(item *ScorecardGroup) []string
}

type ScorecardGroupRequiredCodeRule struct {
	Message string
}

var _ ScorecardGroupRule = (*ScorecardGroupRequiredCodeRule)(nil)

func (s *ScorecardGroupRequiredCodeRule) Check(item *ScorecardGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardGroupBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ ScorecardGroupRule = (*ScorecardGroupBudgetRangeRule)(nil)

func (s *ScorecardGroupBudgetRangeRule) Check(item *ScorecardGroup) []string {
	value := item.Budget
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScorecardGroupCapacityRangeRule struct {
	Min int
	Max int
}

var _ ScorecardGroupRule = (*ScorecardGroupCapacityRangeRule)(nil)

func (s *ScorecardGroupCapacityRangeRule) Check(item *ScorecardGroup) []string {
	value := item.Capacity
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, s.Max))
	}
	return problems
}

type ScorecardGroupLabelLengthRule struct {
	MaxLength int
}

var _ ScorecardGroupRule = (*ScorecardGroupLabelLengthRule)(nil)

func (s *ScorecardGroupLabelLengthRule) Check(item *ScorecardGroup) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScorecardGroupValidator runs every rule of a scorecard group.
type ScorecardGroupValidator struct {
	Rules []ScorecardGroupRule
}

func (s *ScorecardGroupValidator) Validate(item *ScorecardGroup) []string {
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

func (s *ScorecardGroupValidator) RequireValid(item *ScorecardGroup) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardGroupValidator) ValidateAll(items []*ScorecardGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardGroupValidator() *ScorecardGroupValidator {
	return &ScorecardGroupValidator{
		Rules: []ScorecardGroupRule{
			&ScorecardGroupRequiredCodeRule{Message: "scorecard group needs a value"},
			&ScorecardGroupBudgetRangeRule{Min: 6.1, Max: 4869.3},
			&ScorecardGroupCapacityRangeRule{Min: 32, Max: 64},
			&ScorecardGroupLabelLengthRule{MaxLength: 120},
		},
	}
}

// ScorecardGroupStore keeps scorecard groups by code.
type ScorecardGroupStore interface {
	Find(code string) (*ScorecardGroup, bool)
	Save(item *ScorecardGroup)
	Remove(code string) bool
	List() []*ScorecardGroup
}

// MemoryScorecardGroupStore keeps records in memory, in the order they were first saved.
type MemoryScorecardGroupStore struct {
	Items map[string]*ScorecardGroup
	Order []string
}

var _ ScorecardGroupStore = (*MemoryScorecardGroupStore)(nil)

func (m *MemoryScorecardGroupStore) Find(code string) (*ScorecardGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardGroupStore) Save(item *ScorecardGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardGroupStore) Remove(code string) bool {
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

func (m *MemoryScorecardGroupStore) List() []*ScorecardGroup {
	out := []*ScorecardGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardGroupStore() ScorecardGroupStore {
	return &MemoryScorecardGroupStore{Items: map[string]*ScorecardGroup{}, Order: []string{}}
}

// CachedScorecardGroupStore serves reads from a short-lived cache in front of another store.
type CachedScorecardGroupStore struct {
	Inner  ScorecardGroupStore
	Cache  *cache.TTLCache[*ScorecardGroup]
	Hits   int
	Misses int
}

var _ ScorecardGroupStore = (*CachedScorecardGroupStore)(nil)

func (c *CachedScorecardGroupStore) Find(code string) (*ScorecardGroup, bool) {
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

func (c *CachedScorecardGroupStore) Save(item *ScorecardGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardGroupStore) List() []*ScorecardGroup {
	return c.Inner.List()
}

func NewCachedScorecardGroupStore(inner ScorecardGroupStore, ttl int, clockValue clock.Clock) ScorecardGroupStore {
	return &CachedScorecardGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardGroup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardGroupQuery selects scorecard groups. Empty fields match all.
type ScorecardGroupQuery struct {
	Label       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (s *ScorecardGroupQuery) Matches(item *ScorecardGroup) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Capacity < s.MinCapacity {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardGroupQuery) Apply(items []*ScorecardGroup) []*ScorecardGroup {
	matched := collections.Filter(items, func(candidate *ScorecardGroup) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardGroups(store ScorecardGroupStore, query *ScorecardGroupQuery) []*ScorecardGroup {
	return query.Apply(store.List())
}

// ScorecardGroupFactor is one step of the scorecard group calculation.
type ScorecardGroupFactor interface {
	Describe() string
	Adjust(item *ScorecardGroup, value float64) float64
}

type PercentScorecardGroupAdjuster struct {
	Percent float64
}

var _ ScorecardGroupFactor = (*PercentScorecardGroupAdjuster)(nil)

func (p *PercentScorecardGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScorecardGroupAdjuster) Adjust(item *ScorecardGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedScorecardGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScorecardGroupFactor = (*FlaggedScorecardGroupAdjuster)(nil)

func (f *FlaggedScorecardGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScorecardGroupAdjuster) Adjust(item *ScorecardGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapScorecardGroupAdjuster struct {
	Cap float64
}

var _ ScorecardGroupFactor = (*CapScorecardGroupAdjuster)(nil)

func (c *CapScorecardGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScorecardGroupAdjuster) Adjust(item *ScorecardGroup, value float64) float64 {
	return min(value, c.Cap)
}

type LabelScorecardGroupAdjuster struct {
	Factors map[string]float64
}

var _ ScorecardGroupFactor = (*LabelScorecardGroupAdjuster)(nil)

func (l *LabelScorecardGroupAdjuster) Describe() string {
	return "by label"
}

func (l *LabelScorecardGroupAdjuster) Adjust(item *ScorecardGroup, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ScorecardGroupEngine runs the scorecard group steps in order and keeps a trace of each.
type ScorecardGroupEngine struct {
	Steps   []ScorecardGroupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardGroupEngine) Evaluate(item *ScorecardGroup) float64 {
	current := item.WeightedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScorecardGroupEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardGroupEngine) EvaluateAll(items []*ScorecardGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultScorecardGroupEngine(flagsValue *flags.Registry) *ScorecardGroupEngine {
	return &ScorecardGroupEngine{
		Steps: []ScorecardGroupFactor{
			&PercentScorecardGroupAdjuster{Percent: 7.8},
			&FlaggedScorecardGroupAdjuster{Flags: flagsValue, Flag: "scorecard-group-legacy", Percent: -3.2},
			&CapScorecardGroupAdjuster{Cap: 48302.0},
			&LabelScorecardGroupAdjuster{Factors: map[string]float64{"south": 0.99}},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 21685.4,
	}
}

// ScorecardGroupView how screens and exports show a scorecard group.
type ScorecardGroupView struct {
	CodeText     string
	Label        string
	CapacityText string
	BudgetText   string
	StatusLabel  string
}

func ToScorecardGroupView(item *ScorecardGroup) *ScorecardGroupView {
	return &ScorecardGroupView{
		CodeText:     item.Code,
		Label:        item.Label,
		CapacityText: strconv.Itoa(item.Capacity),
		BudgetText:   strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardGroupViews(items []*ScorecardGroup) []*ScorecardGroupView {
	views := []*ScorecardGroupView{}
	for _, item := range items {
		views = append(views, ToScorecardGroupView(item))
	}
	return views
}

func SumScorecardGroupView(view *ScorecardGroupView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedCapacity) + parsedBudget, nil
}

// ScorecardGroupService moves scorecard groups through their life cycle and keeps a journal of what it did.
type ScorecardGroupService struct {
	Store     ScorecardGroupStore
	Validator *ScorecardGroupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScorecardGroupEngine
}

func (s *ScorecardGroupService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScorecardGroupService) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard group %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScorecardGroupStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *ScorecardGroupService) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard group %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScorecardGroupStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *ScorecardGroupService) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scorecard group %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScorecardGroupService) Scan(cutoff int) int {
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

func NewScorecardGroupService(store ScorecardGroupStore, clockValue clock.Clock, flagsValue *flags.Registry) *ScorecardGroupService {
	return &ScorecardGroupService{
		Store:     store,
		Validator: DefaultScorecardGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScorecardGroupEngine(flagsValue),
	}
}

func MergeScorecardGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyScorecardGroup names the band a scorecard group score falls in.
func ClassifyScorecardGroup(score float64) string {
	if score < 19.5 {
		return "critical"
	}
	if score < 62.8 {
		return "ok"
	}
	return "elevated"
}

func ScorecardGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
