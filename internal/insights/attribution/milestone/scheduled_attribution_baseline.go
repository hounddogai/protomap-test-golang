package milestone

import (
	"fmt"
	"maps"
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

// ScheduledAttributionBaselineStatus where a scheduled attribution baseline is in its life cycle.
type ScheduledAttributionBaselineStatus string

const (
	ScheduledAttributionBaselineStatusNew     ScheduledAttributionBaselineStatus = "new"
	ScheduledAttributionBaselineStatusQueued  ScheduledAttributionBaselineStatus = "queued"
	ScheduledAttributionBaselineStatusRunning ScheduledAttributionBaselineStatus = "running"
	ScheduledAttributionBaselineStatusDone    ScheduledAttributionBaselineStatus = "done"
	ScheduledAttributionBaselineStatusFailed  ScheduledAttributionBaselineStatus = "failed"
)

// ScheduledAttributionBaseline is a scheduled attribution baseline. Its code is unique within a tenant.
type ScheduledAttributionBaseline struct {
	Code    string
	Name    string
	Aisle   string
	Margin  float64
	Notes   string
	Source  string
	Segment string
	Status  ScheduledAttributionBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledAttributionBaseline) IsTerminal() bool {
	switch s.Status {
	case ScheduledAttributionBaselineStatusFailed:
		return true
	}
	return false
}

func (s *ScheduledAttributionBaseline) CanMoveTo(next ScheduledAttributionBaselineStatus) bool {
	switch s.Status {
	case ScheduledAttributionBaselineStatusNew:
		switch next {
		case ScheduledAttributionBaselineStatusQueued, ScheduledAttributionBaselineStatusDone:
			return true
		}
		return false
	case ScheduledAttributionBaselineStatusQueued:
		return next == ScheduledAttributionBaselineStatusRunning || next == ScheduledAttributionBaselineStatusFailed
	case ScheduledAttributionBaselineStatusRunning:
		return next == ScheduledAttributionBaselineStatusDone
	case ScheduledAttributionBaselineStatusDone:
		return next == ScheduledAttributionBaselineStatusFailed
	}
	return false
}

func (s *ScheduledAttributionBaseline) MoveTo(next ScheduledAttributionBaselineStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled attribution baseline %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledAttributionBaseline) Label() string {
	return fmt.Sprintf("%v %v", "scheduled attribution baseline", s.Code)
}

func (s *ScheduledAttributionBaseline) MeasuredValue() float64 {
	return s.Margin
}

func (s *ScheduledAttributionBaseline) Copy() *ScheduledAttributionBaseline {
	return &ScheduledAttributionBaseline{
		Code:    s.Code,
		Name:    s.Name,
		Aisle:   s.Aisle,
		Margin:  s.Margin,
		Notes:   s.Notes,
		Source:  s.Source,
		Segment: s.Segment,
		Status:  s.Status,
	}
}

func (s *ScheduledAttributionBaseline) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewScheduledAttributionBaseline starts a scheduled attribution baseline in status new.
func NewScheduledAttributionBaseline(code string, name string) *ScheduledAttributionBaseline {
	return &ScheduledAttributionBaseline{
		Code:    code,
		Name:    name,
		Aisle:   "",
		Margin:  0.0,
		Notes:   "",
		Source:  "",
		Segment: "",
		Status:  ScheduledAttributionBaselineStatusNew,
	}
}

// ScheduledAttributionBaselineRule is a rule a scheduled attribution baseline must pass. Check returns its
// problems, or none.
type ScheduledAttributionBaselineRule interface {
	Check(item *ScheduledAttributionBaseline) []string
}

type ScheduledAttributionBaselineAllowedCodeRule struct {
	Allowed []string
}

var _ ScheduledAttributionBaselineRule = (*ScheduledAttributionBaselineAllowedCodeRule)(nil)

func (s *ScheduledAttributionBaselineAllowedCodeRule) Check(item *ScheduledAttributionBaseline) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type ScheduledAttributionBaselineCodePrefixRule struct {
	Prefix string
}

var _ ScheduledAttributionBaselineRule = (*ScheduledAttributionBaselineCodePrefixRule)(nil)

func (s *ScheduledAttributionBaselineCodePrefixRule) Check(item *ScheduledAttributionBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScheduledAttributionBaselineCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledAttributionBaselineRule = (*ScheduledAttributionBaselineCodeLengthRule)(nil)

func (s *ScheduledAttributionBaselineCodeLengthRule) Check(item *ScheduledAttributionBaseline) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledAttributionBaselineRequiredNotesRule struct {
	Message string
}

var _ ScheduledAttributionBaselineRule = (*ScheduledAttributionBaselineRequiredNotesRule)(nil)

func (s *ScheduledAttributionBaselineRequiredNotesRule) Check(item *ScheduledAttributionBaseline) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledAttributionBaselineNotesLengthRule struct {
	MaxLength int
}

var _ ScheduledAttributionBaselineRule = (*ScheduledAttributionBaselineNotesLengthRule)(nil)

func (s *ScheduledAttributionBaselineNotesLengthRule) Check(item *ScheduledAttributionBaseline) []string {
	size := len(item.Notes)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScheduledAttributionBaselineValidator runs every rule of a scheduled attribution baseline.
type ScheduledAttributionBaselineValidator struct {
	Rules []ScheduledAttributionBaselineRule
}

func (s *ScheduledAttributionBaselineValidator) Validate(item *ScheduledAttributionBaseline) []string {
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

func (s *ScheduledAttributionBaselineValidator) RequireValid(item *ScheduledAttributionBaseline) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledAttributionBaselineValidator) ValidateAll(items []*ScheduledAttributionBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledAttributionBaselineValidator() *ScheduledAttributionBaselineValidator {
	return &ScheduledAttributionBaselineValidator{
		Rules: []ScheduledAttributionBaselineRule{
			&ScheduledAttributionBaselineAllowedCodeRule{Allowed: []string{"weighted", "global", "fallback"}},
			&ScheduledAttributionBaselineCodePrefixRule{Prefix: "X"},
			&ScheduledAttributionBaselineCodeLengthRule{MaxLength: 120},
			&ScheduledAttributionBaselineRequiredNotesRule{
				Message: "scheduled attribution baseline needs an entry",
			},
			&ScheduledAttributionBaselineNotesLengthRule{MaxLength: 255},
		},
	}
}

// ScheduledAttributionBaselineStore keeps scheduled attribution baselines by code.
type ScheduledAttributionBaselineStore interface {
	Find(code string) (*ScheduledAttributionBaseline, bool)
	Save(item *ScheduledAttributionBaseline)
	Remove(code string) bool
	List() []*ScheduledAttributionBaseline
}

// MemoryScheduledAttributionBaselineStore keeps records in memory, in the order they were first saved.
type MemoryScheduledAttributionBaselineStore struct {
	Items map[string]*ScheduledAttributionBaseline
	Order []string
}

var _ ScheduledAttributionBaselineStore = (*MemoryScheduledAttributionBaselineStore)(nil)

func (m *MemoryScheduledAttributionBaselineStore) Find(code string) (*ScheduledAttributionBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledAttributionBaselineStore) Save(item *ScheduledAttributionBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledAttributionBaselineStore) Remove(code string) bool {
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

func (m *MemoryScheduledAttributionBaselineStore) List() []*ScheduledAttributionBaseline {
	out := []*ScheduledAttributionBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledAttributionBaselineStore() ScheduledAttributionBaselineStore {
	return &MemoryScheduledAttributionBaselineStore{
		Items: map[string]*ScheduledAttributionBaseline{},
		Order: []string{},
	}
}

// CachedScheduledAttributionBaselineStore serves reads from a short-lived cache in front of another store.
type CachedScheduledAttributionBaselineStore struct {
	Inner  ScheduledAttributionBaselineStore
	Cache  *cache.TTLCache[*ScheduledAttributionBaseline]
	Hits   int
	Misses int
}

var _ ScheduledAttributionBaselineStore = (*CachedScheduledAttributionBaselineStore)(nil)

func (c *CachedScheduledAttributionBaselineStore) Find(code string) (*ScheduledAttributionBaseline, bool) {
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

func (c *CachedScheduledAttributionBaselineStore) Save(item *ScheduledAttributionBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledAttributionBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledAttributionBaselineStore) List() []*ScheduledAttributionBaseline {
	return c.Inner.List()
}

func NewCachedScheduledAttributionBaselineStore(inner ScheduledAttributionBaselineStore, ttl int, clockValue clock.Clock) ScheduledAttributionBaselineStore {
	return &CachedScheduledAttributionBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledAttributionBaseline](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledAttributionBaselineQuery selects scheduled attribution baselines. Empty fields match all.
type ScheduledAttributionBaselineQuery struct {
	Source    string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (s *ScheduledAttributionBaselineQuery) Matches(item *ScheduledAttributionBaseline) bool {
	if s.Source != "" && text.Normalize(item.Source) != text.Normalize(s.Source) {
		return false
	}
	if item.Margin < s.MinMargin {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledAttributionBaselineQuery) Apply(items []*ScheduledAttributionBaseline) []*ScheduledAttributionBaseline {
	matched := collections.Filter(items, func(candidate *ScheduledAttributionBaseline) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledAttributionBaselines(store ScheduledAttributionBaselineStore, query *ScheduledAttributionBaselineQuery) []*ScheduledAttributionBaseline {
	return query.Apply(store.List())
}

// ScheduledAttributionBaselineModifier is one step of the scheduled attribution baseline calculation.
type ScheduledAttributionBaselineModifier interface {
	Describe() string
	Adjust(item *ScheduledAttributionBaseline, value float64) float64
}

type MinimumScheduledAttributionBaselineAdjuster struct {
	Minimum float64
}

var _ ScheduledAttributionBaselineModifier = (*MinimumScheduledAttributionBaselineAdjuster)(nil)

func (m *MinimumScheduledAttributionBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledAttributionBaselineAdjuster) Adjust(item *ScheduledAttributionBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SourceScheduledAttributionBaselineAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledAttributionBaselineModifier = (*SourceScheduledAttributionBaselineAdjuster)(nil)

func (s *SourceScheduledAttributionBaselineAdjuster) Describe() string {
	return "by source"
}

func (s *SourceScheduledAttributionBaselineAdjuster) Adjust(item *ScheduledAttributionBaseline, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredScheduledAttributionBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledAttributionBaselineModifier = (*TieredScheduledAttributionBaselineAdjuster)(nil)

func (tsaba *TieredScheduledAttributionBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsaba.Bounds))
}

func (tsaba *TieredScheduledAttributionBaselineAdjuster) Adjust(item *ScheduledAttributionBaseline, value float64) float64 {
	for index := range len(tsaba.Bounds) {
		if value <= tsaba.Bounds[index] && index < len(tsaba.Rates) {
			return value * tsaba.Rates[index]
		}
	}
	return value
}

// ScheduledAttributionBaselineEngine runs the scheduled attribution baseline steps in order and keeps a trace
// of each.
type ScheduledAttributionBaselineEngine struct {
	Steps   []ScheduledAttributionBaselineModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledAttributionBaselineEngine) Compute(item *ScheduledAttributionBaseline) float64 {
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

func (s *ScheduledAttributionBaselineEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledAttributionBaselineEngine) EvaluateAll(items []*ScheduledAttributionBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultScheduledAttributionBaselineEngine() *ScheduledAttributionBaselineEngine {
	return &ScheduledAttributionBaselineEngine{
		Steps: []ScheduledAttributionBaselineModifier{
			&MinimumScheduledAttributionBaselineAdjuster{Minimum: 20.4},
			&SourceScheduledAttributionBaselineAdjuster{
				Factors: map[string]float64{"east": 0.72, "online": 1.14},
			},
			&TieredScheduledAttributionBaselineAdjuster{
				Bounds: []float64{382.0, 3131.0, 5711.0, 8325.0},
				Rates:  []float64{1.19, 0.83, 1.18, 0.85},
			},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 78955.1,
	}
}

// ScheduledAttributionBaselineReport totals of scheduled attribution baselines by source.
type ScheduledAttributionBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledAttributionBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledAttributionBaselineReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"source", "count", "total", "share"})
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

func BuildScheduledAttributionBaselineReport(title string, items []*ScheduledAttributionBaseline, clockValue clock.Clock) *ScheduledAttributionBaselineReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ScheduledAttributionBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ScheduledAttributionBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeScheduledAttributionBaselineCode puts a scheduled attribution baseline code in its canonical SAB-
// form.
func NormalizeScheduledAttributionBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SAB-") {
		return clean
	}
	return fmt.Sprintf("SAB-%v", strings.ReplaceAll(clean, " ", "-"))
}
