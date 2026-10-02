// Package mapping holds the stylist mapping records of clienteling's stylist work, and the rules, stores, and
// calculations around them.
package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistMappingStatus where a stylist mapping is in its life cycle.
type StylistMappingStatus string

const (
	StylistMappingStatusIdle     StylistMappingStatus = "idle"
	StylistMappingStatusWarming  StylistMappingStatus = "warming"
	StylistMappingStatusReady    StylistMappingStatus = "ready"
	StylistMappingStatusDraining StylistMappingStatus = "draining"
	StylistMappingStatusStopped  StylistMappingStatus = "stopped"
)

// StylistMapping is a stylist mapping. Its code is unique within a tenant.
type StylistMapping struct {
	Code         string
	Label        string
	LeadTimeDays int
	Unit         string
	Notes        string
	Status       StylistMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistMapping) IsTerminal() bool {
	switch s.Status {
	case StylistMappingStatusStopped:
		return true
	}
	return false
}

func (s *StylistMapping) CanMoveTo(next StylistMappingStatus) bool {
	switch s.Status {
	case StylistMappingStatusIdle:
		switch next {
		case StylistMappingStatusDraining, StylistMappingStatusStopped:
			return true
		}
		return false
	case StylistMappingStatusWarming:
		switch next {
		case StylistMappingStatusReady, StylistMappingStatusStopped:
			return true
		}
		return false
	case StylistMappingStatusReady:
		switch next {
		case StylistMappingStatusStopped:
			return true
		}
		return false
	case StylistMappingStatusDraining:
		switch next {
		case StylistMappingStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *StylistMapping) MoveTo(next StylistMappingStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist mapping %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistMapping) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *StylistMapping) MeasuredValue() float64 {
	return float64(s.LeadTimeDays)
}

func (s *StylistMapping) Copy() *StylistMapping {
	return &StylistMapping{
		Code:         s.Code,
		Label:        s.Label,
		LeadTimeDays: s.LeadTimeDays,
		Unit:         s.Unit,
		Notes:        s.Notes,
		Status:       s.Status,
	}
}

func (s *StylistMapping) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewStylistMapping starts a stylist mapping in status idle.
func NewStylistMapping(code string, label string) *StylistMapping {
	return &StylistMapping{
		Code:         code,
		Label:        label,
		LeadTimeDays: 0,
		Unit:         "",
		Notes:        "",
		Status:       StylistMappingStatusIdle,
	}
}

// StylistMappingRule is a rule a stylist mapping must pass. Check returns its problems, or none.
type StylistMappingRule interface {
	Check(item *StylistMapping) []string
}

type StylistMappingAllowedUnitRule struct {
	Allowed []string
}

var _ StylistMappingRule = (*StylistMappingAllowedUnitRule)(nil)

func (s *StylistMappingAllowedUnitRule) Check(item *StylistMapping) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is blocked", item.Unit)}
	}
	return []string{}
}

type StylistMappingLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ StylistMappingRule = (*StylistMappingLeadTimeDaysRangeRule)(nil)

func (s *StylistMappingLeadTimeDaysRangeRule) Check(item *StylistMapping) []string {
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

type StylistMappingUnitLengthRule struct {
	MaxLength int
}

var _ StylistMappingRule = (*StylistMappingUnitLengthRule)(nil)

func (s *StylistMappingUnitLengthRule) Check(item *StylistMapping) []string {
	size := len(item.Unit)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StylistMappingValidator runs every rule of a stylist mapping.
type StylistMappingValidator struct {
	Rules []StylistMappingRule
}

func (s *StylistMappingValidator) Validate(item *StylistMapping) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StylistMappingValidator) RequireValid(item *StylistMapping) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistMappingValidator) ValidateAll(items []*StylistMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistMappingValidator() *StylistMappingValidator {
	return &StylistMappingValidator{
		Rules: []StylistMappingRule{
			&StylistMappingAllowedUnitRule{Allowed: []string{"fallback"}},
			&StylistMappingLeadTimeDaysRangeRule{Min: 32, Max: 1000},
			&StylistMappingUnitLengthRule{MaxLength: 86400},
		},
	}
}

// StylistMappingStore keeps stylist mappings by code.
type StylistMappingStore interface {
	Find(code string) (*StylistMapping, bool)
	Save(item *StylistMapping)
	Remove(code string) bool
	List() []*StylistMapping
}

// MemoryStylistMappingStore keeps records in memory, in the order they were first saved.
type MemoryStylistMappingStore struct {
	Items map[string]*StylistMapping
	Order []string
}

var _ StylistMappingStore = (*MemoryStylistMappingStore)(nil)

func (m *MemoryStylistMappingStore) Find(code string) (*StylistMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistMappingStore) Save(item *StylistMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistMappingStore) Remove(code string) bool {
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

func (m *MemoryStylistMappingStore) List() []*StylistMapping {
	out := []*StylistMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistMappingStore() StylistMappingStore {
	return &MemoryStylistMappingStore{Items: map[string]*StylistMapping{}, Order: []string{}}
}

// CachedStylistMappingStore serves reads from a short-lived cache in front of another store.
type CachedStylistMappingStore struct {
	Inner  StylistMappingStore
	Cache  *cache.TTLCache[*StylistMapping]
	Hits   int
	Misses int
}

var _ StylistMappingStore = (*CachedStylistMappingStore)(nil)

func (c *CachedStylistMappingStore) Find(code string) (*StylistMapping, bool) {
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

func (c *CachedStylistMappingStore) Save(item *StylistMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistMappingStore) List() []*StylistMapping {
	return c.Inner.List()
}

func NewCachedStylistMappingStore(inner StylistMappingStore, ttl int, clockValue clock.Clock) StylistMappingStore {
	return &CachedStylistMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistMapping](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistMappingQuery selects stylist mappings. Empty fields match all.
type StylistMappingQuery struct {
	Unit            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (s *StylistMappingQuery) Matches(item *StylistMapping) bool {
	if s.Unit != "" && text.Normalize(item.Unit) != text.Normalize(s.Unit) {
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

func (s *StylistMappingQuery) Apply(items []*StylistMapping) []*StylistMapping {
	matched := collections.Filter(items, func(candidate *StylistMapping) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistMappings(store StylistMappingStore, query *StylistMappingQuery) []*StylistMapping {
	return query.Apply(store.List())
}

// StylistMappingModifier is one step of the stylist mapping calculation.
type StylistMappingModifier interface {
	Describe() string
	Adjust(item *StylistMapping, value float64) float64
}

type StylistMappingLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ StylistMappingModifier = (*StylistMappingLeadTimeDaysOffsetAdjuster)(nil)

func (s *StylistMappingLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", s.Weight)
}

func (s *StylistMappingLeadTimeDaysOffsetAdjuster) Adjust(item *StylistMapping, value float64) float64 {
	return value + float64(item.LeadTimeDays)*s.Weight
}

type FlaggedStylistMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistMappingModifier = (*FlaggedStylistMappingAdjuster)(nil)

func (f *FlaggedStylistMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistMappingAdjuster) Adjust(item *StylistMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumStylistMappingAdjuster struct {
	Minimum float64
}

var _ StylistMappingModifier = (*MinimumStylistMappingAdjuster)(nil)

func (m *MinimumStylistMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStylistMappingAdjuster) Adjust(item *StylistMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type UnitStylistMappingAdjuster struct {
	Factors map[string]float64
}

var _ StylistMappingModifier = (*UnitStylistMappingAdjuster)(nil)

func (u *UnitStylistMappingAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitStylistMappingAdjuster) Adjust(item *StylistMapping, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// StylistMappingEngine runs the stylist mapping steps in order and keeps a trace of each.
type StylistMappingEngine struct {
	Steps   []StylistMappingModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistMappingEngine) Price(item *StylistMapping) float64 {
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

func (s *StylistMappingEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistMappingEngine) EvaluateAll(items []*StylistMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultStylistMappingEngine(flagsValue *flags.Registry) *StylistMappingEngine {
	return &StylistMappingEngine{
		Steps: []StylistMappingModifier{
			&StylistMappingLeadTimeDaysOffsetAdjuster{Weight: 0.59},
			&FlaggedStylistMappingAdjuster{Flags: flagsValue, Flag: "stylist-mapping-lenient", Percent: 7.1},
			&MinimumStylistMappingAdjuster{Minimum: 3.3},
			&UnitStylistMappingAdjuster{
				Factors: map[string]float64{"retail": 0.77, "central": 0.74, "south": 0.86},
			},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 47959.1,
	}
}

// StylistMappingView how screens and exports show a stylist mapping.
type StylistMappingView struct {
	Code             string
	Label            string
	LeadTimeDaysText string
	Unit             string
	NotesText        string
	StatusLabel      string
}

func ToStylistMappingView(item *StylistMapping) *StylistMappingView {
	return &StylistMappingView{
		Code:             item.Code,
		Label:            item.Label,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Unit:             item.Unit,
		NotesText:        item.Notes,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToStylistMappingViews(items []*StylistMapping) []*StylistMappingView {
	views := []*StylistMappingView{}
	for _, item := range items {
		views = append(views, ToStylistMappingView(item))
	}
	return views
}

func SumStylistMappingView(view *StylistMappingView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedLeadTimeDays), nil
}

// StylistMappingReport totals of stylist mappings by unit.
type StylistMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistMappingReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"unit", "count", "total", "share"})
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

func BuildStylistMappingReport(title string, items []*StylistMapping, clockValue clock.Clock) *StylistMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &StylistMappingReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeStylistMappingCode puts a stylist mapping code in its canonical SM- form.
func NormalizeStylistMappingCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SM-") {
		return clean
	}
	return fmt.Sprintf("SM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeStylistMapping runs the default retry policy against a probe that succeeds late.
func ProbeStylistMapping() int {
	policy := retry.DefaultPolicy("stylist-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeStylistMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyStylistMapping names the band a stylist mapping score falls in.
func ClassifyStylistMapping(score float64) string {
	if score < 2.2 {
		return "low"
	}
	if score < 4.7 {
		return "critical"
	}
	if score < 12.7 {
		return "high"
	}
	return "ok"
}
