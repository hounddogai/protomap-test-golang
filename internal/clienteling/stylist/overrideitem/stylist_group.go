package overrideitem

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistGroupStatus where a stylist group is in its life cycle.
type StylistGroupStatus string

const (
	StylistGroupStatusCreated   StylistGroupStatus = "created"
	StylistGroupStatusValidated StylistGroupStatus = "validated"
	StylistGroupStatusPublished StylistGroupStatus = "published"
	StylistGroupStatusRetired   StylistGroupStatus = "retired"
)

// StylistGroup is the record of a stylist group and its current status.
type StylistGroup struct {
	Code       string
	Name       string
	Sequence   int
	Title      string
	Brand      string
	Summary    string
	Locale     string
	WindowDays int
	MarginRate float64
	Attributes map[string]string
	Status     StylistGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistGroup) IsTerminal() bool {
	switch s.Status {
	case StylistGroupStatusRetired:
		return true
	}
	return false
}

func (s *StylistGroup) CanMoveTo(next StylistGroupStatus) bool {
	switch s.Status {
	case StylistGroupStatusCreated:
		return next == StylistGroupStatusPublished || next == StylistGroupStatusRetired
	case StylistGroupStatusValidated:
		return next == StylistGroupStatusPublished || next == StylistGroupStatusRetired
	case StylistGroupStatusPublished:
		return next == StylistGroupStatusRetired
	}
	return false
}

func (s *StylistGroup) MoveTo(next StylistGroupStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist group %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistGroup) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *StylistGroup) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *StylistGroup) AdjustedTotal() float64 {
	return math.Round((float64(s.WindowDays)+float64(s.Sequence))*100) / 100
}

func (s *StylistGroup) Copy() *StylistGroup {
	return &StylistGroup{
		Code:       s.Code,
		Name:       s.Name,
		Sequence:   s.Sequence,
		Title:      s.Title,
		Brand:      s.Brand,
		Summary:    s.Summary,
		Locale:     s.Locale,
		WindowDays: s.WindowDays,
		MarginRate: s.MarginRate,
		Attributes: s.Attributes,
		Status:     s.Status,
	}
}

func (s *StylistGroup) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewStylistGroup starts a stylist group in status created.
func NewStylistGroup(code string, name string) *StylistGroup {
	return &StylistGroup{
		Code:       code,
		Name:       name,
		Sequence:   0,
		Title:      "",
		Brand:      "",
		Summary:    "",
		Locale:     "",
		WindowDays: 0,
		MarginRate: 0.0,
		Attributes: map[string]string{},
		Status:     StylistGroupStatusCreated,
	}
}

// StylistGroupRule is a rule a stylist group must pass. Check returns its problems, or none.
type StylistGroupRule interface {
	Check(item *StylistGroup) []string
}

type StylistGroupNameLengthRule struct {
	MaxLength int
}

var _ StylistGroupRule = (*StylistGroupNameLengthRule)(nil)

func (s *StylistGroupNameLengthRule) Check(item *StylistGroup) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistGroupMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ StylistGroupRule = (*StylistGroupMarginRateRangeRule)(nil)

func (s *StylistGroupMarginRateRangeRule) Check(item *StylistGroup) []string {
	value := item.MarginRate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StylistGroupRequiredNameRule struct {
	Message string
}

var _ StylistGroupRule = (*StylistGroupRequiredNameRule)(nil)

func (s *StylistGroupRequiredNameRule) Check(item *StylistGroup) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// StylistGroupValidator runs every rule of a stylist group.
type StylistGroupValidator struct {
	Rules []StylistGroupRule
}

func (s *StylistGroupValidator) Validate(item *StylistGroup) []string {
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

func (s *StylistGroupValidator) RequireValid(item *StylistGroup) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistGroupValidator) ValidateAll(items []*StylistGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistGroupValidator() *StylistGroupValidator {
	return &StylistGroupValidator{
		Rules: []StylistGroupRule{
			&StylistGroupNameLengthRule{MaxLength: 3600},
			&StylistGroupMarginRateRangeRule{Min: 9.9, Max: 3738.0},
			&StylistGroupRequiredNameRule{Message: "stylist group needs a value"},
		},
	}
}

// StylistGroupStore keeps stylist groups by code.
type StylistGroupStore interface {
	Find(code string) (*StylistGroup, bool)
	Save(item *StylistGroup)
	Remove(code string) bool
	List() []*StylistGroup
}

// MemoryStylistGroupStore keeps records in memory, in the order they were first saved.
type MemoryStylistGroupStore struct {
	Items map[string]*StylistGroup
	Order []string
}

var _ StylistGroupStore = (*MemoryStylistGroupStore)(nil)

func (m *MemoryStylistGroupStore) Find(code string) (*StylistGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistGroupStore) Save(item *StylistGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistGroupStore) Remove(code string) bool {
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

func (m *MemoryStylistGroupStore) List() []*StylistGroup {
	out := []*StylistGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistGroupStore() StylistGroupStore {
	return &MemoryStylistGroupStore{Items: map[string]*StylistGroup{}, Order: []string{}}
}

// CachedStylistGroupStore serves reads from a short-lived cache in front of another store.
type CachedStylistGroupStore struct {
	Inner  StylistGroupStore
	Cache  *cache.TTLCache[*StylistGroup]
	Hits   int
	Misses int
}

var _ StylistGroupStore = (*CachedStylistGroupStore)(nil)

func (c *CachedStylistGroupStore) Find(code string) (*StylistGroup, bool) {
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

func (c *CachedStylistGroupStore) Save(item *StylistGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistGroupStore) List() []*StylistGroup {
	return c.Inner.List()
}

func NewCachedStylistGroupStore(inner StylistGroupStore, ttl int, clockValue clock.Clock) StylistGroupStore {
	return &CachedStylistGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistGroup](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistGroupQuery selects stylist groups. Empty fields match all.
type StylistGroupQuery struct {
	Locale        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (s *StylistGroupQuery) Matches(item *StylistGroup) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.MarginRate < s.MinMarginRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistGroupQuery) Apply(items []*StylistGroup) []*StylistGroup {
	matched := collections.Filter(items, func(candidate *StylistGroup) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistGroups(store StylistGroupStore, query *StylistGroupQuery) []*StylistGroup {
	return query.Apply(store.List())
}

// StylistGroupAdjuster is one step of the stylist group calculation.
type StylistGroupAdjuster interface {
	Describe() string
	Adjust(item *StylistGroup, value float64) float64
}

type PercentStylistGroupAdjuster struct {
	Percent float64
}

var _ StylistGroupAdjuster = (*PercentStylistGroupAdjuster)(nil)

func (p *PercentStylistGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStylistGroupAdjuster) Adjust(item *StylistGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LocaleStylistGroupAdjuster struct {
	Factors map[string]float64
}

var _ StylistGroupAdjuster = (*LocaleStylistGroupAdjuster)(nil)

func (l *LocaleStylistGroupAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleStylistGroupAdjuster) Adjust(item *StylistGroup, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredStylistGroupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StylistGroupAdjuster = (*TieredStylistGroupAdjuster)(nil)

func (tsga *TieredStylistGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsga.Bounds))
}

func (tsga *TieredStylistGroupAdjuster) Adjust(item *StylistGroup, value float64) float64 {
	for index := range len(tsga.Bounds) {
		if value <= tsga.Bounds[index] && index < len(tsga.Rates) {
			return value * tsga.Rates[index]
		}
	}
	return value
}

// StylistGroupEngine runs the stylist group steps in order and keeps a trace of each.
type StylistGroupEngine struct {
	Steps   []StylistGroupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistGroupEngine) Evaluate(item *StylistGroup) float64 {
	current := item.AdjustedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StylistGroupEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistGroupEngine) EvaluateAll(items []*StylistGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultStylistGroupEngine() *StylistGroupEngine {
	return &StylistGroupEngine{
		Steps: []StylistGroupAdjuster{
			&PercentStylistGroupAdjuster{Percent: -5.9},
			&LocaleStylistGroupAdjuster{Factors: map[string]float64{"east": 1.32, "south": 1.08}},
			&TieredStylistGroupAdjuster{
				Bounds: []float64{48.0, 5084.0, 7527.0, 8605.0},
				Rates:  []float64{0.94, 1.12, 0.99, 1.02},
			},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 7459.1,
	}
}

// StylistGroupReport totals of stylist groups by locale.
type StylistGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistGroupReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"locale", "count", "total", "share"})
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

func BuildStylistGroupReport(title string, items []*StylistGroup, clockValue clock.Clock) *StylistGroupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &StylistGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// StylistGroupDesk moves stylist groups through their life cycle and keeps a journal of what it did.
type StylistGroupDesk struct {
	Store     StylistGroupStore
	Validator *StylistGroupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StylistGroupEngine
}

func (s *StylistGroupDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StylistGroupDesk) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist group %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StylistGroupStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *StylistGroupDesk) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist group %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StylistGroupStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *StylistGroupDesk) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("stylist group %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StylistGroupDesk) Scan(cutoff int) int {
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

func NewStylistGroupDesk(store StylistGroupStore, clockValue clock.Clock) *StylistGroupDesk {
	return &StylistGroupDesk{
		Store:     store,
		Validator: DefaultStylistGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStylistGroupEngine(),
	}
}

// ClassifyStylistGroup names the band a stylist group score falls in.
func ClassifyStylistGroup(score float64) string {
	if score < 70.9 {
		return "critical"
	}
	if score < 74.8 {
		return "elevated"
	}
	return "minimal"
}

func StylistGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
