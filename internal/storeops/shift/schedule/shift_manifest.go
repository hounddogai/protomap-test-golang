package schedule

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

// ShiftManifestStatus where a shift manifest is in its life cycle.
type ShiftManifestStatus string

const (
	ShiftManifestStatusNew     ShiftManifestStatus = "new"
	ShiftManifestStatusQueued  ShiftManifestStatus = "queued"
	ShiftManifestStatusRunning ShiftManifestStatus = "running"
	ShiftManifestStatusDone    ShiftManifestStatus = "done"
	ShiftManifestStatusFailed  ShiftManifestStatus = "failed"
)

// ShiftManifest is one shift manifest, with what the planners need to act on it.
type ShiftManifest struct {
	Code         string
	Title        string
	Budget       float64
	ContactEmail string
	Rate         float64
	Pinned       bool
	Sequence     int
	Active       bool
	LeadTimeDays int
	Version      int
	Threshold    float64
	Status       ShiftManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftManifest) IsTerminal() bool {
	switch s.Status {
	case ShiftManifestStatusFailed:
		return true
	}
	return false
}

func (s *ShiftManifest) CanMoveTo(next ShiftManifestStatus) bool {
	switch s.Status {
	case ShiftManifestStatusNew:
		return next == ShiftManifestStatusRunning || next == ShiftManifestStatusDone
	case ShiftManifestStatusQueued:
		return next == ShiftManifestStatusFailed
	case ShiftManifestStatusRunning:
		switch next {
		case ShiftManifestStatusFailed:
			return true
		}
		return false
	case ShiftManifestStatusDone:
		return next == ShiftManifestStatusFailed
	}
	return false
}

func (s *ShiftManifest) MoveTo(next ShiftManifestStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift manifest %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Version += 1
	return nil
}

func (s *ShiftManifest) Label() string {
	return fmt.Sprintf("%v %v", "shift manifest", s.Code)
}

func (s *ShiftManifest) AdjustedTotal() float64 {
	return math.Round(float64(s.Sequence)*float64(s.LeadTimeDays)*100) / 100
}

func (s *ShiftManifest) Copy() *ShiftManifest {
	return &ShiftManifest{
		Code:         s.Code,
		Title:        s.Title,
		Budget:       s.Budget,
		ContactEmail: s.ContactEmail,
		Rate:         s.Rate,
		Pinned:       s.Pinned,
		Sequence:     s.Sequence,
		Active:       s.Active,
		LeadTimeDays: s.LeadTimeDays,
		Version:      s.Version,
		Threshold:    s.Threshold,
		Status:       s.Status,
	}
}

func (s *ShiftManifest) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewShiftManifest starts a shift manifest in status new.
func NewShiftManifest(code string, title string) *ShiftManifest {
	return &ShiftManifest{
		Code:         code,
		Title:        title,
		Budget:       0.0,
		ContactEmail: "",
		Rate:         0.0,
		Pinned:       false,
		Sequence:     0,
		Active:       false,
		LeadTimeDays: 0,
		Version:      0,
		Threshold:    0.0,
		Status:       ShiftManifestStatusNew,
	}
}

// ShiftManifestRule is a rule a shift manifest must pass. Check returns its problems, or none.
type ShiftManifestRule interface {
	Check(item *ShiftManifest) []string
}

type ShiftManifestLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ ShiftManifestRule = (*ShiftManifestLeadTimeDaysRangeRule)(nil)

func (s *ShiftManifestLeadTimeDaysRangeRule) Check(item *ShiftManifest) []string {
	value := item.LeadTimeDays
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShiftManifestRequiredCodeRule struct {
	Message string
}

var _ ShiftManifestRule = (*ShiftManifestRequiredCodeRule)(nil)

func (s *ShiftManifestRequiredCodeRule) Check(item *ShiftManifest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftManifestBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ ShiftManifestRule = (*ShiftManifestBudgetRangeRule)(nil)

func (s *ShiftManifestBudgetRangeRule) Check(item *ShiftManifest) []string {
	value := item.Budget
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, s.Max))
	}
	return problems
}

// ShiftManifestValidator runs every rule of a shift manifest.
type ShiftManifestValidator struct {
	Rules []ShiftManifestRule
}

func (s *ShiftManifestValidator) Validate(item *ShiftManifest) []string {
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

func (s *ShiftManifestValidator) RequireValid(item *ShiftManifest) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftManifestValidator) ValidateAll(items []*ShiftManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftManifestValidator() *ShiftManifestValidator {
	return &ShiftManifestValidator{
		Rules: []ShiftManifestRule{
			&ShiftManifestLeadTimeDaysRangeRule{Min: 16, Max: 86400},
			&ShiftManifestRequiredCodeRule{Message: "shift manifest needs an entry"},
			&ShiftManifestBudgetRangeRule{Min: 0.5, Max: 4665.4},
		},
	}
}

// ShiftManifestStore keeps shift manifests by code.
type ShiftManifestStore interface {
	Find(code string) (*ShiftManifest, bool)
	Save(item *ShiftManifest)
	Remove(code string) bool
	List() []*ShiftManifest
}

// MemoryShiftManifestStore keeps records in memory, in the order they were first saved.
type MemoryShiftManifestStore struct {
	Items map[string]*ShiftManifest
	Order []string
}

var _ ShiftManifestStore = (*MemoryShiftManifestStore)(nil)

func (m *MemoryShiftManifestStore) Find(code string) (*ShiftManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftManifestStore) Save(item *ShiftManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftManifestStore) Remove(code string) bool {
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

func (m *MemoryShiftManifestStore) List() []*ShiftManifest {
	out := []*ShiftManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftManifestStore() ShiftManifestStore {
	return &MemoryShiftManifestStore{Items: map[string]*ShiftManifest{}, Order: []string{}}
}

// CachedShiftManifestStore serves reads from a short-lived cache in front of another store.
type CachedShiftManifestStore struct {
	Inner  ShiftManifestStore
	Cache  *cache.TTLCache[*ShiftManifest]
	Hits   int
	Misses int
}

var _ ShiftManifestStore = (*CachedShiftManifestStore)(nil)

func (c *CachedShiftManifestStore) Find(code string) (*ShiftManifest, bool) {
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

func (c *CachedShiftManifestStore) Save(item *ShiftManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftManifestStore) List() []*ShiftManifest {
	return c.Inner.List()
}

func NewCachedShiftManifestStore(inner ShiftManifestStore, ttl int, clockValue clock.Clock) ShiftManifestStore {
	return &CachedShiftManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftManifest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftManifestQuery selects shift manifests. Empty fields match all.
type ShiftManifestQuery struct {
	Title       string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (s *ShiftManifestQuery) Matches(item *ShiftManifest) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Sequence < s.MinSequence {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftManifestQuery) Apply(items []*ShiftManifest) []*ShiftManifest {
	matched := collections.Filter(items, func(candidate *ShiftManifest) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftManifests(store ShiftManifestStore, query *ShiftManifestQuery) []*ShiftManifest {
	return query.Apply(store.List())
}

// ShiftManifestModifier is one step of the shift manifest calculation.
type ShiftManifestModifier interface {
	Describe() string
	Adjust(item *ShiftManifest, value float64) float64
}

type MinimumShiftManifestAdjuster struct {
	Minimum float64
}

var _ ShiftManifestModifier = (*MinimumShiftManifestAdjuster)(nil)

func (m *MinimumShiftManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShiftManifestAdjuster) Adjust(item *ShiftManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedShiftManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShiftManifestModifier = (*FlaggedShiftManifestAdjuster)(nil)

func (f *FlaggedShiftManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShiftManifestAdjuster) Adjust(item *ShiftManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredShiftManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShiftManifestModifier = (*TieredShiftManifestAdjuster)(nil)

func (tsma *TieredShiftManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsma.Bounds))
}

func (tsma *TieredShiftManifestAdjuster) Adjust(item *ShiftManifest, value float64) float64 {
	for index := range len(tsma.Bounds) {
		if value <= tsma.Bounds[index] && index < len(tsma.Rates) {
			return value * tsma.Rates[index]
		}
	}
	return value
}

type RoundingShiftManifestAdjuster struct {
	Step float64
}

var _ ShiftManifestModifier = (*RoundingShiftManifestAdjuster)(nil)

func (r *RoundingShiftManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShiftManifestAdjuster) Adjust(item *ShiftManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ShiftManifestEngine runs the shift manifest steps in order and keeps a trace of each.
type ShiftManifestEngine struct {
	Steps   []ShiftManifestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftManifestEngine) Run(item *ShiftManifest) float64 {
	current := item.AdjustedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShiftManifestEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftManifestEngine) EvaluateAll(items []*ShiftManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultShiftManifestEngine(flagsValue *flags.Registry) *ShiftManifestEngine {
	return &ShiftManifestEngine{
		Steps: []ShiftManifestModifier{
			&MinimumShiftManifestAdjuster{Minimum: 37.8},
			&FlaggedShiftManifestAdjuster{Flags: flagsValue, Flag: "shift-manifest-capped", Percent: -8.2},
			&TieredShiftManifestAdjuster{
				Bounds: []float64{411.0, 5834.0, 8709.0},
				Rates:  []float64{0.86, 1.08, 0.85},
			},
			&RoundingShiftManifestAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 99281.4,
	}
}

// ShiftManifestView how screens and exports show a shift manifest.
type ShiftManifestView struct {
	Code          string
	Title         string
	Budget        string
	ContactEmail  string
	Rate          string
	PinnedText    string
	Sequence      string
	Active        string
	LeadTimeDays  string
	Version       string
	ThresholdText string
	StatusLabel   string
}

func ToShiftManifestView(item *ShiftManifest) *ShiftManifestView {
	return &ShiftManifestView{
		Code:          item.Code,
		Title:         item.Title,
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		ContactEmail:  item.ContactEmail,
		Rate:          strconv.FormatFloat(item.Rate, 'f', 2, 64),
		PinnedText:    fmt.Sprintf("%v", item.Pinned),
		Sequence:      strconv.Itoa(item.Sequence),
		Active:        fmt.Sprintf("%v", item.Active),
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		Version:       strconv.Itoa(item.Version),
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToShiftManifestViews(items []*ShiftManifest) []*ShiftManifestView {
	views := []*ShiftManifestView{}
	for _, item := range items {
		views = append(views, ToShiftManifestView(item))
	}
	return views
}

func SumShiftManifestView(view *ShiftManifestView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return parsedBudget + parsedRate + float64(parsedSequence), nil
}

func MergeShiftManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ShiftManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.09
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyShiftManifest names the band a shift manifest score falls in.
func ClassifyShiftManifest(score float64) string {
	if score < 22.1 {
		return "critical"
	}
	if score < 53.4 {
		return "ok"
	}
	if score < 64.4 {
		return "low"
	}
	if score < 93.5 {
		return "high"
	}
	return "medium"
}

func ShiftManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
