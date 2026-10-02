package allocation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShipFromStoreMilestoneStatus where a ship from store milestone is in its life cycle.
type ShipFromStoreMilestoneStatus string

const (
	ShipFromStoreMilestoneStatusNew     ShipFromStoreMilestoneStatus = "new"
	ShipFromStoreMilestoneStatusQueued  ShipFromStoreMilestoneStatus = "queued"
	ShipFromStoreMilestoneStatusRunning ShipFromStoreMilestoneStatus = "running"
	ShipFromStoreMilestoneStatusDone    ShipFromStoreMilestoneStatus = "done"
	ShipFromStoreMilestoneStatusFailed  ShipFromStoreMilestoneStatus = "failed"
)

// ShipFromStoreMilestone is the record of a ship from store milestone and its current status.
type ShipFromStoreMilestone struct {
	Code        string
	Label       string
	Score       float64
	ExternalRef string
	Notes       string
	Status      ShipFromStoreMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreMilestone) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreMilestoneStatusFailed:
		return true
	}
	return false
}

func (s *ShipFromStoreMilestone) CanMoveTo(next ShipFromStoreMilestoneStatus) bool {
	switch s.Status {
	case ShipFromStoreMilestoneStatusNew:
		switch next {
		case ShipFromStoreMilestoneStatusQueued, ShipFromStoreMilestoneStatusDone:
			return true
		}
		return false
	case ShipFromStoreMilestoneStatusQueued:
		return next == ShipFromStoreMilestoneStatusRunning || next == ShipFromStoreMilestoneStatusDone
	case ShipFromStoreMilestoneStatusRunning:
		return next == ShipFromStoreMilestoneStatusDone || next == ShipFromStoreMilestoneStatusFailed
	case ShipFromStoreMilestoneStatusDone:
		switch next {
		case ShipFromStoreMilestoneStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *ShipFromStoreMilestone) MoveTo(next ShipFromStoreMilestoneStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store milestone %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *ShipFromStoreMilestone) MeasuredValue() float64 {
	return s.Score
}

func (s *ShipFromStoreMilestone) Copy() *ShipFromStoreMilestone {
	return &ShipFromStoreMilestone{
		Code:        s.Code,
		Label:       s.Label,
		Score:       s.Score,
		ExternalRef: s.ExternalRef,
		Notes:       s.Notes,
		Status:      s.Status,
	}
}

func (s *ShipFromStoreMilestone) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewShipFromStoreMilestone starts a ship from store milestone in status new.
func NewShipFromStoreMilestone(code string, label string) *ShipFromStoreMilestone {
	return &ShipFromStoreMilestone{
		Code:        code,
		Label:       label,
		Score:       0.0,
		ExternalRef: "",
		Notes:       "",
		Status:      ShipFromStoreMilestoneStatusNew,
	}
}

// ShipFromStoreMilestoneRule is a rule a ship from store milestone must pass. Check returns its problems, or
// none.
type ShipFromStoreMilestoneRule interface {
	Check(item *ShipFromStoreMilestone) []string
}

type ShipFromStoreMilestoneLabelLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreMilestoneRule = (*ShipFromStoreMilestoneLabelLengthRule)(nil)

func (s *ShipFromStoreMilestoneLabelLengthRule) Check(item *ShipFromStoreMilestone) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreMilestoneRequiredCodeRule struct {
	Message string
}

var _ ShipFromStoreMilestoneRule = (*ShipFromStoreMilestoneRequiredCodeRule)(nil)

func (s *ShipFromStoreMilestoneRequiredCodeRule) Check(item *ShipFromStoreMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreMilestoneRule = (*ShipFromStoreMilestoneCodeLengthRule)(nil)

func (s *ShipFromStoreMilestoneCodeLengthRule) Check(item *ShipFromStoreMilestone) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreMilestoneNotesLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreMilestoneRule = (*ShipFromStoreMilestoneNotesLengthRule)(nil)

func (s *ShipFromStoreMilestoneNotesLengthRule) Check(item *ShipFromStoreMilestone) []string {
	size := len(item.Notes)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreMilestoneScoreRangeRule struct {
	Min float64
	Max float64
}

var _ ShipFromStoreMilestoneRule = (*ShipFromStoreMilestoneScoreRangeRule)(nil)

func (s *ShipFromStoreMilestoneScoreRangeRule) Check(item *ShipFromStoreMilestone) []string {
	value := item.Score
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShipFromStoreMilestoneAllowedNotesRule struct {
	Allowed []string
}

var _ ShipFromStoreMilestoneRule = (*ShipFromStoreMilestoneAllowedNotesRule)(nil)

func (s *ShipFromStoreMilestoneAllowedNotesRule) Check(item *ShipFromStoreMilestone) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Notes)) {
		return []string{fmt.Sprintf("notes %v is inconsistent", item.Notes)}
	}
	return []string{}
}

// ShipFromStoreMilestoneValidator runs every rule of a ship from store milestone.
type ShipFromStoreMilestoneValidator struct {
	Rules []ShipFromStoreMilestoneRule
}

func (s *ShipFromStoreMilestoneValidator) Validate(item *ShipFromStoreMilestone) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShipFromStoreMilestoneValidator) RequireValid(item *ShipFromStoreMilestone) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreMilestoneValidator) ValidateAll(items []*ShipFromStoreMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreMilestoneValidator() *ShipFromStoreMilestoneValidator {
	return &ShipFromStoreMilestoneValidator{
		Rules: []ShipFromStoreMilestoneRule{
			&ShipFromStoreMilestoneLabelLengthRule{MaxLength: 255},
			&ShipFromStoreMilestoneRequiredCodeRule{Message: "ship from store milestone needs a value"},
			&ShipFromStoreMilestoneCodeLengthRule{MaxLength: 86400},
			&ShipFromStoreMilestoneNotesLengthRule{MaxLength: 16},
			&ShipFromStoreMilestoneScoreRangeRule{Min: 8.7, Max: 4122.7},
			&ShipFromStoreMilestoneAllowedNotesRule{Allowed: []string{"weighted", "regional"}},
		},
	}
}

// ShipFromStoreMilestoneStore keeps ship from store milestones by code.
type ShipFromStoreMilestoneStore interface {
	Find(code string) (*ShipFromStoreMilestone, bool)
	Save(item *ShipFromStoreMilestone)
	Remove(code string) bool
	List() []*ShipFromStoreMilestone
}

// MemoryShipFromStoreMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStoreMilestoneStore struct {
	Items map[string]*ShipFromStoreMilestone
	Order []string
}

var _ ShipFromStoreMilestoneStore = (*MemoryShipFromStoreMilestoneStore)(nil)

func (m *MemoryShipFromStoreMilestoneStore) Find(code string) (*ShipFromStoreMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStoreMilestoneStore) Save(item *ShipFromStoreMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStoreMilestoneStore) Remove(code string) bool {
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

func (m *MemoryShipFromStoreMilestoneStore) List() []*ShipFromStoreMilestone {
	out := []*ShipFromStoreMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStoreMilestoneStore() ShipFromStoreMilestoneStore {
	return &MemoryShipFromStoreMilestoneStore{Items: map[string]*ShipFromStoreMilestone{}, Order: []string{}}
}

// CachedShipFromStoreMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStoreMilestoneStore struct {
	Inner  ShipFromStoreMilestoneStore
	Cache  *cache.TTLCache[*ShipFromStoreMilestone]
	Hits   int
	Misses int
}

var _ ShipFromStoreMilestoneStore = (*CachedShipFromStoreMilestoneStore)(nil)

func (c *CachedShipFromStoreMilestoneStore) Find(code string) (*ShipFromStoreMilestone, bool) {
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

func (c *CachedShipFromStoreMilestoneStore) Save(item *ShipFromStoreMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStoreMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStoreMilestoneStore) List() []*ShipFromStoreMilestone {
	return c.Inner.List()
}

func NewCachedShipFromStoreMilestoneStore(inner ShipFromStoreMilestoneStore, ttl int, clockValue clock.Clock) ShipFromStoreMilestoneStore {
	return &CachedShipFromStoreMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStoreMilestone](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStoreMilestoneQuery selects ship from store milestones. Empty fields match all.
type ShipFromStoreMilestoneQuery struct {
	Label    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (s *ShipFromStoreMilestoneQuery) Matches(item *ShipFromStoreMilestone) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Score < s.MinScore {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShipFromStoreMilestoneQuery) Apply(items []*ShipFromStoreMilestone) []*ShipFromStoreMilestone {
	matched := collections.Filter(items, func(candidate *ShipFromStoreMilestone) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStoreMilestones(store ShipFromStoreMilestoneStore, query *ShipFromStoreMilestoneQuery) []*ShipFromStoreMilestone {
	return query.Apply(store.List())
}

// ShipFromStoreMilestoneAdjuster is one step of the ship from store milestone calculation.
type ShipFromStoreMilestoneAdjuster interface {
	Describe() string
	Adjust(item *ShipFromStoreMilestone, value float64) float64
}

type CapShipFromStoreMilestoneAdjuster struct {
	Cap float64
}

var _ ShipFromStoreMilestoneAdjuster = (*CapShipFromStoreMilestoneAdjuster)(nil)

func (c *CapShipFromStoreMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShipFromStoreMilestoneAdjuster) Adjust(item *ShipFromStoreMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedShipFromStoreMilestoneAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShipFromStoreMilestoneAdjuster = (*FlaggedShipFromStoreMilestoneAdjuster)(nil)

func (f *FlaggedShipFromStoreMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShipFromStoreMilestoneAdjuster) Adjust(item *ShipFromStoreMilestone, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelShipFromStoreMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ ShipFromStoreMilestoneAdjuster = (*LabelShipFromStoreMilestoneAdjuster)(nil)

func (l *LabelShipFromStoreMilestoneAdjuster) Describe() string {
	return "by label"
}

func (l *LabelShipFromStoreMilestoneAdjuster) Adjust(item *ShipFromStoreMilestone, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredShipFromStoreMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShipFromStoreMilestoneAdjuster = (*TieredShipFromStoreMilestoneAdjuster)(nil)

func (tsfsma *TieredShipFromStoreMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsfsma.Bounds))
}

func (tsfsma *TieredShipFromStoreMilestoneAdjuster) Adjust(item *ShipFromStoreMilestone, value float64) float64 {
	for index := range len(tsfsma.Bounds) {
		if value <= tsfsma.Bounds[index] && index < len(tsfsma.Rates) {
			return value * tsfsma.Rates[index]
		}
	}
	return value
}

type MinimumShipFromStoreMilestoneAdjuster struct {
	Minimum float64
}

var _ ShipFromStoreMilestoneAdjuster = (*MinimumShipFromStoreMilestoneAdjuster)(nil)

func (m *MinimumShipFromStoreMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShipFromStoreMilestoneAdjuster) Adjust(item *ShipFromStoreMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentShipFromStoreMilestoneAdjuster struct {
	Percent float64
}

var _ ShipFromStoreMilestoneAdjuster = (*PercentShipFromStoreMilestoneAdjuster)(nil)

func (p *PercentShipFromStoreMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShipFromStoreMilestoneAdjuster) Adjust(item *ShipFromStoreMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ShipFromStoreMilestoneEngine runs the ship from store milestone steps in order and keeps a trace of each.
type ShipFromStoreMilestoneEngine struct {
	Steps   []ShipFromStoreMilestoneAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShipFromStoreMilestoneEngine) Evaluate(item *ShipFromStoreMilestone) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShipFromStoreMilestoneEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShipFromStoreMilestoneEngine) EvaluateAll(items []*ShipFromStoreMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultShipFromStoreMilestoneEngine(flagsValue *flags.Registry) *ShipFromStoreMilestoneEngine {
	return &ShipFromStoreMilestoneEngine{
		Steps: []ShipFromStoreMilestoneAdjuster{
			&CapShipFromStoreMilestoneAdjuster{Cap: 8445.0},
			&FlaggedShipFromStoreMilestoneAdjuster{
				Flags:   flagsValue,
				Flag:    "ship-from-store-milestone-batched",
				Percent: 7.9,
			},
			&LabelShipFromStoreMilestoneAdjuster{Factors: map[string]float64{"east": 0.82}},
			&TieredShipFromStoreMilestoneAdjuster{
				Bounds: []float64{4228.0, 5709.0, 6671.0},
				Rates:  []float64{1.08, 1.14, 1.18},
			},
			&MinimumShipFromStoreMilestoneAdjuster{Minimum: 2.8},
			&PercentShipFromStoreMilestoneAdjuster{Percent: -20.9},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 41393.4,
	}
}

// ShipFromStoreMilestoneView how screens and exports show a ship from store milestone.
type ShipFromStoreMilestoneView struct {
	Code        string
	Label       string
	Score       string
	ExternalRef string
	Notes       string
	StatusLabel string
}

func ToShipFromStoreMilestoneView(item *ShipFromStoreMilestone) *ShipFromStoreMilestoneView {
	return &ShipFromStoreMilestoneView{
		Code:        item.Code,
		Label:       item.Label,
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		ExternalRef: item.ExternalRef,
		Notes:       item.Notes,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStoreMilestoneViews(items []*ShipFromStoreMilestone) []*ShipFromStoreMilestoneView {
	views := []*ShipFromStoreMilestoneView{}
	for _, item := range items {
		views = append(views, ToShipFromStoreMilestoneView(item))
	}
	return views
}

func SumShipFromStoreMilestoneView(view *ShipFromStoreMilestoneView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

// ShipFromStoreMilestoneManager moves ship from store milestones through their life cycle and keeps a journal
// of what it did.
type ShipFromStoreMilestoneManager struct {
	Store     ShipFromStoreMilestoneStore
	Validator *ShipFromStoreMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShipFromStoreMilestoneEngine
}

func (s *ShipFromStoreMilestoneManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShipFromStoreMilestoneManager) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store milestone %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShipFromStoreMilestoneStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *ShipFromStoreMilestoneManager) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store milestone %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShipFromStoreMilestoneStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *ShipFromStoreMilestoneManager) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("ship from store milestone %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShipFromStoreMilestoneManager) Scan(cutoff int) int {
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

func NewShipFromStoreMilestoneManager(store ShipFromStoreMilestoneStore, clockValue clock.Clock, flagsValue *flags.Registry) *ShipFromStoreMilestoneManager {
	return &ShipFromStoreMilestoneManager{
		Store:     store,
		Validator: DefaultShipFromStoreMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShipFromStoreMilestoneEngine(flagsValue),
	}
}

func ShipFromStoreMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func ShipFromStoreMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.47
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeShipFromStoreMilestoneLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeShipFromStoreMilestone runs the default retry policy against a probe that succeeds late.
func ProbeShipFromStoreMilestone() int {
	policy := retry.DefaultPolicy("ship-from-store-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
