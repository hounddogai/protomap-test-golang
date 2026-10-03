// Package exception holds the stylist exception records of clienteling's stylist work, and the rules, stores,
// and calculations around them.
package exception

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

// StylistExceptionStatus where a stylist exception is in its life cycle.
type StylistExceptionStatus string

const (
	StylistExceptionStatusPlanned    StylistExceptionStatus = "planned"
	StylistExceptionStatusScheduled  StylistExceptionStatus = "scheduled"
	StylistExceptionStatusInProgress StylistExceptionStatus = "in_progress"
	StylistExceptionStatusCompleted  StylistExceptionStatus = "completed"
	StylistExceptionStatusCancelled  StylistExceptionStatus = "cancelled"
)

// StylistException is one stylist exception, with what the planners need to act on it.
type StylistException struct {
	Code            string
	Title           string
	Segment         string
	DurationMinutes int
	Region          string
	Budget          float64
	BatchSize       int
	Locale          string
	Status          StylistExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistException) IsTerminal() bool {
	switch s.Status {
	case StylistExceptionStatusCancelled:
		return true
	}
	return false
}

func (s *StylistException) CanMoveTo(next StylistExceptionStatus) bool {
	switch s.Status {
	case StylistExceptionStatusPlanned:
		switch next {
		case StylistExceptionStatusCompleted:
			return true
		}
		return false
	case StylistExceptionStatusScheduled:
		switch next {
		case StylistExceptionStatusInProgress:
			return true
		}
		return false
	case StylistExceptionStatusInProgress:
		return next == StylistExceptionStatusCompleted
	case StylistExceptionStatusCompleted:
		return next == StylistExceptionStatusCancelled
	}
	return false
}

func (s *StylistException) MoveTo(next StylistExceptionStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist exception %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistException) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *StylistException) EffectiveVolume() float64 {
	return math.Round(float64(s.DurationMinutes)*s.Budget*100) / 100
}

func (s *StylistException) Copy() *StylistException {
	return &StylistException{
		Code:            s.Code,
		Title:           s.Title,
		Segment:         s.Segment,
		DurationMinutes: s.DurationMinutes,
		Region:          s.Region,
		Budget:          s.Budget,
		BatchSize:       s.BatchSize,
		Locale:          s.Locale,
		Status:          s.Status,
	}
}

func (s *StylistException) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewStylistException starts a stylist exception in status planned.
func NewStylistException(code string, title string) *StylistException {
	return &StylistException{
		Code:            code,
		Title:           title,
		Segment:         "",
		DurationMinutes: 0,
		Region:          "",
		Budget:          0.0,
		BatchSize:       0,
		Locale:          "",
		Status:          StylistExceptionStatusPlanned,
	}
}

// StylistExceptionRule is a rule a stylist exception must pass. Check returns its problems, or none.
type StylistExceptionRule interface {
	Check(item *StylistException) []string
}

type StylistExceptionRegionLengthRule struct {
	MaxLength int
}

var _ StylistExceptionRule = (*StylistExceptionRegionLengthRule)(nil)

func (s *StylistExceptionRegionLengthRule) Check(item *StylistException) []string {
	size := len(item.Region)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistExceptionRequiredSegmentRule struct {
	Message string
}

var _ StylistExceptionRule = (*StylistExceptionRequiredSegmentRule)(nil)

func (s *StylistExceptionRequiredSegmentRule) Check(item *StylistException) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistExceptionAllowedTitleRule struct {
	Allowed []string
}

var _ StylistExceptionRule = (*StylistExceptionAllowedTitleRule)(nil)

func (s *StylistExceptionAllowedTitleRule) Check(item *StylistException) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is unknown", item.Title)}
	}
	return []string{}
}

// StylistExceptionValidator runs every rule of a stylist exception.
type StylistExceptionValidator struct {
	Rules []StylistExceptionRule
}

func (s *StylistExceptionValidator) Validate(item *StylistException) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StylistExceptionValidator) RequireValid(item *StylistException) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistExceptionValidator) ValidateAll(items []*StylistException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistExceptionValidator() *StylistExceptionValidator {
	return &StylistExceptionValidator{
		Rules: []StylistExceptionRule{
			&StylistExceptionRegionLengthRule{MaxLength: 64},
			&StylistExceptionRequiredSegmentRule{Message: "stylist exception needs this field"},
			&StylistExceptionAllowedTitleRule{Allowed: []string{"tiered", "fallback", "scheduled"}},
		},
	}
}

// StylistExceptionStore keeps stylist exceptions by code.
type StylistExceptionStore interface {
	Find(code string) (*StylistException, bool)
	Save(item *StylistException)
	Remove(code string) bool
	List() []*StylistException
}

// MemoryStylistExceptionStore keeps records in memory, in the order they were first saved.
type MemoryStylistExceptionStore struct {
	Items map[string]*StylistException
	Order []string
}

var _ StylistExceptionStore = (*MemoryStylistExceptionStore)(nil)

func (m *MemoryStylistExceptionStore) Find(code string) (*StylistException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistExceptionStore) Save(item *StylistException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistExceptionStore) Remove(code string) bool {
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

func (m *MemoryStylistExceptionStore) List() []*StylistException {
	out := []*StylistException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistExceptionStore() StylistExceptionStore {
	return &MemoryStylistExceptionStore{Items: map[string]*StylistException{}, Order: []string{}}
}

// CachedStylistExceptionStore serves reads from a short-lived cache in front of another store.
type CachedStylistExceptionStore struct {
	Inner  StylistExceptionStore
	Cache  *cache.TTLCache[*StylistException]
	Hits   int
	Misses int
}

var _ StylistExceptionStore = (*CachedStylistExceptionStore)(nil)

func (c *CachedStylistExceptionStore) Find(code string) (*StylistException, bool) {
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

func (c *CachedStylistExceptionStore) Save(item *StylistException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistExceptionStore) List() []*StylistException {
	return c.Inner.List()
}

func NewCachedStylistExceptionStore(inner StylistExceptionStore, ttl int, clockValue clock.Clock) StylistExceptionStore {
	return &CachedStylistExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistException](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistExceptionQuery selects stylist exceptions. Empty fields match all.
type StylistExceptionQuery struct {
	Segment      string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (s *StylistExceptionQuery) Matches(item *StylistException) bool {
	if s.Segment != "" && text.Normalize(item.Segment) != text.Normalize(s.Segment) {
		return false
	}
	if item.BatchSize < s.MinBatchSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistExceptionQuery) Apply(items []*StylistException) []*StylistException {
	matched := collections.Filter(items, func(candidate *StylistException) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistExceptions(store StylistExceptionStore, query *StylistExceptionQuery) []*StylistException {
	return query.Apply(store.List())
}

// StylistExceptionAdjuster is one step of the stylist exception calculation.
type StylistExceptionAdjuster interface {
	Describe() string
	Adjust(item *StylistException, value float64) float64
}

type MinimumStylistExceptionAdjuster struct {
	Minimum float64
}

var _ StylistExceptionAdjuster = (*MinimumStylistExceptionAdjuster)(nil)

func (m *MinimumStylistExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStylistExceptionAdjuster) Adjust(item *StylistException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type StylistExceptionBudgetOffsetAdjuster struct {
	Weight float64
}

var _ StylistExceptionAdjuster = (*StylistExceptionBudgetOffsetAdjuster)(nil)

func (s *StylistExceptionBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", s.Weight)
}

func (s *StylistExceptionBudgetOffsetAdjuster) Adjust(item *StylistException, value float64) float64 {
	return value + item.Budget*s.Weight
}

type RoundingStylistExceptionAdjuster struct {
	Step float64
}

var _ StylistExceptionAdjuster = (*RoundingStylistExceptionAdjuster)(nil)

func (r *RoundingStylistExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStylistExceptionAdjuster) Adjust(item *StylistException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapStylistExceptionAdjuster struct {
	Cap float64
}

var _ StylistExceptionAdjuster = (*CapStylistExceptionAdjuster)(nil)

func (c *CapStylistExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStylistExceptionAdjuster) Adjust(item *StylistException, value float64) float64 {
	return min(value, c.Cap)
}

type PercentStylistExceptionAdjuster struct {
	Percent float64
}

var _ StylistExceptionAdjuster = (*PercentStylistExceptionAdjuster)(nil)

func (p *PercentStylistExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStylistExceptionAdjuster) Adjust(item *StylistException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// StylistExceptionEngine runs the stylist exception steps in order and keeps a trace of each.
type StylistExceptionEngine struct {
	Steps   []StylistExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistExceptionEngine) Compute(item *StylistException) float64 {
	current := item.EffectiveVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StylistExceptionEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistExceptionEngine) EvaluateAll(items []*StylistException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStylistExceptionEngine() *StylistExceptionEngine {
	return &StylistExceptionEngine{
		Steps: []StylistExceptionAdjuster{
			&MinimumStylistExceptionAdjuster{Minimum: 0.5},
			&StylistExceptionBudgetOffsetAdjuster{Weight: 2.0},
			&RoundingStylistExceptionAdjuster{Step: 0.05},
			&CapStylistExceptionAdjuster{Cap: 34200.0},
			&PercentStylistExceptionAdjuster{Percent: -21.4},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 16293.3,
	}
}

// StylistExceptionReport totals of stylist exceptions by segment.
type StylistExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistExceptionReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"segment", "count", "total", "share"})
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

func BuildStylistExceptionReport(title string, items []*StylistException, clockValue clock.Clock) *StylistExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &StylistExceptionReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// StylistExceptionBudgetFit counts how many amounts fit in a budget of 21452.0, in order.
func StylistExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 21452.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeStylistExceptionCode puts a stylist exception code in its canonical SE- form.
func NormalizeStylistExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SE-") {
		return clean
	}
	return fmt.Sprintf("SE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func StylistExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
