package segment

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalSafetyStockAssignmentStatus where a seasonal safety stock assignment is in its life cycle.
type SeasonalSafetyStockAssignmentStatus string

const (
	SeasonalSafetyStockAssignmentStatusRequested SeasonalSafetyStockAssignmentStatus = "requested"
	SeasonalSafetyStockAssignmentStatusGranted   SeasonalSafetyStockAssignmentStatus = "granted"
	SeasonalSafetyStockAssignmentStatusRevoked   SeasonalSafetyStockAssignmentStatus = "revoked"
	SeasonalSafetyStockAssignmentStatusExpired   SeasonalSafetyStockAssignmentStatus = "expired"
)

// SeasonalSafetyStockAssignment is a seasonal safety stock assignment. Its code is unique within a tenant.
type SeasonalSafetyStockAssignment struct {
	Code         string
	Label        string
	LeadTimeDays int
	Capacity     int
	Tags         []string
	Ceiling      float64
	Status       SeasonalSafetyStockAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalSafetyStockAssignment) IsTerminal() bool {
	switch s.Status {
	case SeasonalSafetyStockAssignmentStatusExpired:
		return true
	}
	return false
}

func (s *SeasonalSafetyStockAssignment) CanMoveTo(next SeasonalSafetyStockAssignmentStatus) bool {
	switch s.Status {
	case SeasonalSafetyStockAssignmentStatusRequested:
		switch next {
		case SeasonalSafetyStockAssignmentStatusRevoked, SeasonalSafetyStockAssignmentStatusExpired:
			return true
		}
		return false
	case SeasonalSafetyStockAssignmentStatusGranted:
		return next == SeasonalSafetyStockAssignmentStatusRevoked || next == SeasonalSafetyStockAssignmentStatusExpired
	case SeasonalSafetyStockAssignmentStatusRevoked:
		return next == SeasonalSafetyStockAssignmentStatusExpired
	}
	return false
}

func (s *SeasonalSafetyStockAssignment) MoveTo(next SeasonalSafetyStockAssignmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal safety stock assignment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalSafetyStockAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "seasonal safety stock assignment", s.Code)
}

func (s *SeasonalSafetyStockAssignment) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *SeasonalSafetyStockAssignment) EffectiveValue() float64 {
	return math.Round((float64(s.Capacity)+float64(s.LeadTimeDays))*100) / 100
}

func (s *SeasonalSafetyStockAssignment) Copy() *SeasonalSafetyStockAssignment {
	return &SeasonalSafetyStockAssignment{
		Code:         s.Code,
		Label:        s.Label,
		LeadTimeDays: s.LeadTimeDays,
		Capacity:     s.Capacity,
		Tags:         s.Tags,
		Ceiling:      s.Ceiling,
		Status:       s.Status,
	}
}

func (s *SeasonalSafetyStockAssignment) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSeasonalSafetyStockAssignment starts a seasonal safety stock assignment in status requested.
func NewSeasonalSafetyStockAssignment(code string, label string) *SeasonalSafetyStockAssignment {
	return &SeasonalSafetyStockAssignment{
		Code:         code,
		Label:        label,
		LeadTimeDays: 0,
		Capacity:     0,
		Tags:         []string{},
		Ceiling:      0.0,
		Status:       SeasonalSafetyStockAssignmentStatusRequested,
	}
}

// SeasonalSafetyStockAssignmentRule is a rule a seasonal safety stock assignment must pass. Check returns its
// problems, or none.
type SeasonalSafetyStockAssignmentRule interface {
	Check(item *SeasonalSafetyStockAssignment) []string
}

type SeasonalSafetyStockAssignmentRequiredLabelRule struct {
	Message string
}

var _ SeasonalSafetyStockAssignmentRule = (*SeasonalSafetyStockAssignmentRequiredLabelRule)(nil)

func (s *SeasonalSafetyStockAssignmentRequiredLabelRule) Check(item *SeasonalSafetyStockAssignment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalSafetyStockAssignmentCapacityRangeRule struct {
	Min int
	Max int
}

var _ SeasonalSafetyStockAssignmentRule = (*SeasonalSafetyStockAssignmentCapacityRangeRule)(nil)

func (s *SeasonalSafetyStockAssignmentCapacityRangeRule) Check(item *SeasonalSafetyStockAssignment) []string {
	value := item.Capacity
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SeasonalSafetyStockAssignmentLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ SeasonalSafetyStockAssignmentRule = (*SeasonalSafetyStockAssignmentLeadTimeDaysRangeRule)(nil)

func (s *SeasonalSafetyStockAssignmentLeadTimeDaysRangeRule) Check(item *SeasonalSafetyStockAssignment) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, s.Max))
	}
	return problems
}

type SeasonalSafetyStockAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ SeasonalSafetyStockAssignmentRule = (*SeasonalSafetyStockAssignmentCodeLengthRule)(nil)

func (s *SeasonalSafetyStockAssignmentCodeLengthRule) Check(item *SeasonalSafetyStockAssignment) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalSafetyStockAssignmentCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ SeasonalSafetyStockAssignmentRule = (*SeasonalSafetyStockAssignmentCeilingRangeRule)(nil)

func (s *SeasonalSafetyStockAssignmentCeilingRangeRule) Check(item *SeasonalSafetyStockAssignment) []string {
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

// SeasonalSafetyStockAssignmentValidator runs every rule of a seasonal safety stock assignment.
type SeasonalSafetyStockAssignmentValidator struct {
	Rules []SeasonalSafetyStockAssignmentRule
}

func (s *SeasonalSafetyStockAssignmentValidator) Validate(item *SeasonalSafetyStockAssignment) []string {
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

func (s *SeasonalSafetyStockAssignmentValidator) RequireValid(item *SeasonalSafetyStockAssignment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalSafetyStockAssignmentValidator) ValidateAll(items []*SeasonalSafetyStockAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalSafetyStockAssignmentValidator() *SeasonalSafetyStockAssignmentValidator {
	return &SeasonalSafetyStockAssignmentValidator{
		Rules: []SeasonalSafetyStockAssignmentRule{
			&SeasonalSafetyStockAssignmentRequiredLabelRule{
				Message: "seasonal safety stock assignment needs a value",
			},
			&SeasonalSafetyStockAssignmentCapacityRangeRule{Min: 80, Max: 1000},
			&SeasonalSafetyStockAssignmentLeadTimeDaysRangeRule{Min: 80, Max: 1000},
			&SeasonalSafetyStockAssignmentCodeLengthRule{MaxLength: 32},
			&SeasonalSafetyStockAssignmentCeilingRangeRule{Min: 5.3, Max: 1250.5},
		},
	}
}

// SeasonalSafetyStockAssignmentStore keeps seasonal safety stock assignments by code.
type SeasonalSafetyStockAssignmentStore interface {
	Find(code string) (*SeasonalSafetyStockAssignment, bool)
	Save(item *SeasonalSafetyStockAssignment)
	Remove(code string) bool
	List() []*SeasonalSafetyStockAssignment
}

// MemorySeasonalSafetyStockAssignmentStore keeps records in memory, in the order they were first saved.
type MemorySeasonalSafetyStockAssignmentStore struct {
	Items map[string]*SeasonalSafetyStockAssignment
	Order []string
}

var _ SeasonalSafetyStockAssignmentStore = (*MemorySeasonalSafetyStockAssignmentStore)(nil)

func (m *MemorySeasonalSafetyStockAssignmentStore) Find(code string) (*SeasonalSafetyStockAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalSafetyStockAssignmentStore) Save(item *SeasonalSafetyStockAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalSafetyStockAssignmentStore) Remove(code string) bool {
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

func (m *MemorySeasonalSafetyStockAssignmentStore) List() []*SeasonalSafetyStockAssignment {
	out := []*SeasonalSafetyStockAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalSafetyStockAssignmentStore() SeasonalSafetyStockAssignmentStore {
	return &MemorySeasonalSafetyStockAssignmentStore{
		Items: map[string]*SeasonalSafetyStockAssignment{},
		Order: []string{},
	}
}

// CachedSeasonalSafetyStockAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalSafetyStockAssignmentStore struct {
	Inner  SeasonalSafetyStockAssignmentStore
	Cache  *cache.TTLCache[*SeasonalSafetyStockAssignment]
	Hits   int
	Misses int
}

var _ SeasonalSafetyStockAssignmentStore = (*CachedSeasonalSafetyStockAssignmentStore)(nil)

func (c *CachedSeasonalSafetyStockAssignmentStore) Find(code string) (*SeasonalSafetyStockAssignment, bool) {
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

func (c *CachedSeasonalSafetyStockAssignmentStore) Save(item *SeasonalSafetyStockAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalSafetyStockAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalSafetyStockAssignmentStore) List() []*SeasonalSafetyStockAssignment {
	return c.Inner.List()
}

func NewCachedSeasonalSafetyStockAssignmentStore(inner SeasonalSafetyStockAssignmentStore, ttl int, clockValue clock.Clock) SeasonalSafetyStockAssignmentStore {
	return &CachedSeasonalSafetyStockAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalSafetyStockAssignment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalSafetyStockAssignmentQuery selects seasonal safety stock assignments. Empty fields match all.
type SeasonalSafetyStockAssignmentQuery struct {
	Label           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (s *SeasonalSafetyStockAssignmentQuery) Matches(item *SeasonalSafetyStockAssignment) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.LeadTimeDays < s.MinLeadTimeDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalSafetyStockAssignmentQuery) Apply(items []*SeasonalSafetyStockAssignment) []*SeasonalSafetyStockAssignment {
	matched := collections.Filter(items, func(candidate *SeasonalSafetyStockAssignment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalSafetyStockAssignments(store SeasonalSafetyStockAssignmentStore, query *SeasonalSafetyStockAssignmentQuery) []*SeasonalSafetyStockAssignment {
	return query.Apply(store.List())
}

// SeasonalSafetyStockAssignmentModifier is one step of the seasonal safety stock assignment calculation.
type SeasonalSafetyStockAssignmentModifier interface {
	Describe() string
	Adjust(item *SeasonalSafetyStockAssignment, value float64) float64
}

type TieredSeasonalSafetyStockAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SeasonalSafetyStockAssignmentModifier = (*TieredSeasonalSafetyStockAssignmentAdjuster)(nil)

func (tsssaa *TieredSeasonalSafetyStockAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsssaa.Bounds))
}

func (tsssaa *TieredSeasonalSafetyStockAssignmentAdjuster) Adjust(item *SeasonalSafetyStockAssignment, value float64) float64 {
	for index := range len(tsssaa.Bounds) {
		if value <= tsssaa.Bounds[index] && index < len(tsssaa.Rates) {
			return value * tsssaa.Rates[index]
		}
	}
	return value
}

type RoundingSeasonalSafetyStockAssignmentAdjuster struct {
	Step float64
}

var _ SeasonalSafetyStockAssignmentModifier = (*RoundingSeasonalSafetyStockAssignmentAdjuster)(nil)

func (r *RoundingSeasonalSafetyStockAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSeasonalSafetyStockAssignmentAdjuster) Adjust(item *SeasonalSafetyStockAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapSeasonalSafetyStockAssignmentAdjuster struct {
	Cap float64
}

var _ SeasonalSafetyStockAssignmentModifier = (*CapSeasonalSafetyStockAssignmentAdjuster)(nil)

func (c *CapSeasonalSafetyStockAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSeasonalSafetyStockAssignmentAdjuster) Adjust(item *SeasonalSafetyStockAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type LabelSeasonalSafetyStockAssignmentAdjuster struct {
	Factors map[string]float64
}

var _ SeasonalSafetyStockAssignmentModifier = (*LabelSeasonalSafetyStockAssignmentAdjuster)(nil)

func (l *LabelSeasonalSafetyStockAssignmentAdjuster) Describe() string {
	return "by label"
}

func (l *LabelSeasonalSafetyStockAssignmentAdjuster) Adjust(item *SeasonalSafetyStockAssignment, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedSeasonalSafetyStockAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalSafetyStockAssignmentModifier = (*FlaggedSeasonalSafetyStockAssignmentAdjuster)(nil)

func (f *FlaggedSeasonalSafetyStockAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalSafetyStockAssignmentAdjuster) Adjust(item *SeasonalSafetyStockAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// SeasonalSafetyStockAssignmentEngine runs the seasonal safety stock assignment steps in order and keeps a
// trace of each.
type SeasonalSafetyStockAssignmentEngine struct {
	Steps   []SeasonalSafetyStockAssignmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalSafetyStockAssignmentEngine) Run(item *SeasonalSafetyStockAssignment) float64 {
	current := item.EffectiveValue()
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

func (s *SeasonalSafetyStockAssignmentEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalSafetyStockAssignmentEngine) EvaluateAll(items []*SeasonalSafetyStockAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSeasonalSafetyStockAssignmentEngine(flagsValue *flags.Registry) *SeasonalSafetyStockAssignmentEngine {
	return &SeasonalSafetyStockAssignmentEngine{
		Steps: []SeasonalSafetyStockAssignmentModifier{
			&TieredSeasonalSafetyStockAssignmentAdjuster{
				Bounds: []float64{498.0, 2051.0, 3468.0, 8435.0},
				Rates:  []float64{0.83, 1.2, 1.04, 0.89},
			},
			&RoundingSeasonalSafetyStockAssignmentAdjuster{Step: 1.0},
			&CapSeasonalSafetyStockAssignmentAdjuster{Cap: 44317.0},
			&LabelSeasonalSafetyStockAssignmentAdjuster{
				Factors: map[string]float64{"central": 1.01, "retail": 1.04, "online": 1.34},
			},
			&FlaggedSeasonalSafetyStockAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-safety-stock-assignment-legacy",
				Percent: 0.9,
			},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 55911.7,
	}
}

// SeasonalSafetyStockAssignmentReport totals of seasonal safety stock assignments by label.
type SeasonalSafetyStockAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalSafetyStockAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalSafetyStockAssignmentReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSeasonalSafetyStockAssignmentReport(title string, items []*SeasonalSafetyStockAssignment, clockValue clock.Clock) *SeasonalSafetyStockAssignmentReport {
	groups := collections.GroupBy(items, func(entry *SeasonalSafetyStockAssignment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SeasonalSafetyStockAssignment) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &SeasonalSafetyStockAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SeasonalSafetyStockAssignmentDesk moves seasonal safety stock assignments through their life cycle and
// keeps a journal of what it did.
type SeasonalSafetyStockAssignmentDesk struct {
	Store     SeasonalSafetyStockAssignmentStore
	Validator *SeasonalSafetyStockAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SeasonalSafetyStockAssignmentEngine
}

func (s *SeasonalSafetyStockAssignmentDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalSafetyStockAssignmentDesk) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal safety stock assignment %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalSafetyStockAssignmentStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *SeasonalSafetyStockAssignmentDesk) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal safety stock assignment %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalSafetyStockAssignmentStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *SeasonalSafetyStockAssignmentDesk) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seasonal safety stock assignment %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SeasonalSafetyStockAssignmentDesk) Sweep(cutoff int) int {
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

func NewSeasonalSafetyStockAssignmentDesk(store SeasonalSafetyStockAssignmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *SeasonalSafetyStockAssignmentDesk {
	return &SeasonalSafetyStockAssignmentDesk{
		Store:     store,
		Validator: DefaultSeasonalSafetyStockAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSeasonalSafetyStockAssignmentEngine(flagsValue),
	}
}

// NormalizeSeasonalSafetyStockAssignmentCode puts a seasonal safety stock assignment code in its canonical
// SSSA- form.
func NormalizeSeasonalSafetyStockAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SSSA-") {
		return clean
	}
	return fmt.Sprintf("SSSA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// SeasonalSafetyStockAssignmentBudgetFit counts how many amounts fit in a budget of 32576.0, in order.
func SeasonalSafetyStockAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 32576.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
