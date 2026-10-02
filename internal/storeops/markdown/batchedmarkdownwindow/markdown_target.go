package batchedmarkdownwindow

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

// MarkdownTargetStatus where a markdown target is in its life cycle.
type MarkdownTargetStatus string

const (
	MarkdownTargetStatusPlanned    MarkdownTargetStatus = "planned"
	MarkdownTargetStatusScheduled  MarkdownTargetStatus = "scheduled"
	MarkdownTargetStatusInProgress MarkdownTargetStatus = "in_progress"
	MarkdownTargetStatusCompleted  MarkdownTargetStatus = "completed"
	MarkdownTargetStatusCancelled  MarkdownTargetStatus = "cancelled"
)

// MarkdownTarget is a markdown target as the markdown team keeps it.
type MarkdownTarget struct {
	Code         string
	Name         string
	Segment      string
	Limit        int
	ExternalRef  string
	DiscountRate float64
	Source       string
	Summary      string
	Status       MarkdownTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownTarget) IsTerminal() bool {
	switch m.Status {
	case MarkdownTargetStatusCancelled:
		return true
	}
	return false
}

func (m *MarkdownTarget) CanMoveTo(next MarkdownTargetStatus) bool {
	switch m.Status {
	case MarkdownTargetStatusPlanned:
		switch next {
		case MarkdownTargetStatusScheduled, MarkdownTargetStatusCompleted:
			return true
		}
		return false
	case MarkdownTargetStatusScheduled:
		switch next {
		case MarkdownTargetStatusInProgress, MarkdownTargetStatusCompleted:
			return true
		}
		return false
	case MarkdownTargetStatusInProgress:
		return next == MarkdownTargetStatusCompleted || next == MarkdownTargetStatusCancelled
	case MarkdownTargetStatusCompleted:
		return next == MarkdownTargetStatusCancelled
	}
	return false
}

func (m *MarkdownTarget) MoveTo(next MarkdownTargetStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown target %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *MarkdownTarget) Label() string {
	return fmt.Sprintf("%v: %v", m.Code, m.Name)
}

func (m *MarkdownTarget) EffectiveExposure() float64 {
	return math.Round((float64(m.Limit)+m.DiscountRate)*100) / 100
}

func (m *MarkdownTarget) Copy() *MarkdownTarget {
	return &MarkdownTarget{
		Code:         m.Code,
		Name:         m.Name,
		Segment:      m.Segment,
		Limit:        m.Limit,
		ExternalRef:  m.ExternalRef,
		DiscountRate: m.DiscountRate,
		Source:       m.Source,
		Summary:      m.Summary,
		Status:       m.Status,
	}
}

func (m *MarkdownTarget) GroupKey() string {
	return text.Normalize(m.Segment)
}

// NewMarkdownTarget starts a markdown target in status planned.
func NewMarkdownTarget(code string, name string) *MarkdownTarget {
	return &MarkdownTarget{
		Code:         code,
		Name:         name,
		Segment:      "",
		Limit:        0,
		ExternalRef:  "",
		DiscountRate: 0.0,
		Source:       "",
		Summary:      "",
		Status:       MarkdownTargetStatusPlanned,
	}
}

// MarkdownTargetRule is a rule a markdown target must pass. Check returns its problems, or none.
type MarkdownTargetRule interface {
	Check(item *MarkdownTarget) []string
}

type MarkdownTargetDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ MarkdownTargetRule = (*MarkdownTargetDiscountRateRangeRule)(nil)

func (m *MarkdownTargetDiscountRateRangeRule) Check(item *MarkdownTarget) []string {
	value := item.DiscountRate
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type MarkdownTargetSegmentLengthRule struct {
	MaxLength int
}

var _ MarkdownTargetRule = (*MarkdownTargetSegmentLengthRule)(nil)

func (m *MarkdownTargetSegmentLengthRule) Check(item *MarkdownTarget) []string {
	size := len(item.Segment)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownTargetCodeLengthRule struct {
	MaxLength int
}

var _ MarkdownTargetRule = (*MarkdownTargetCodeLengthRule)(nil)

func (m *MarkdownTargetCodeLengthRule) Check(item *MarkdownTarget) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownTargetExternalRefLengthRule struct {
	MaxLength int
}

var _ MarkdownTargetRule = (*MarkdownTargetExternalRefLengthRule)(nil)

func (m *MarkdownTargetExternalRefLengthRule) Check(item *MarkdownTarget) []string {
	size := len(item.ExternalRef)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// MarkdownTargetValidator runs every rule of a markdown target.
type MarkdownTargetValidator struct {
	Rules []MarkdownTargetRule
}

func (m *MarkdownTargetValidator) Validate(item *MarkdownTarget) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *MarkdownTargetValidator) RequireValid(item *MarkdownTarget) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownTargetValidator) ValidateAll(items []*MarkdownTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownTargetValidator() *MarkdownTargetValidator {
	return &MarkdownTargetValidator{
		Rules: []MarkdownTargetRule{
			&MarkdownTargetDiscountRateRangeRule{Min: 6.7, Max: 4869.3},
			&MarkdownTargetSegmentLengthRule{MaxLength: 32},
			&MarkdownTargetCodeLengthRule{MaxLength: 32},
			&MarkdownTargetExternalRefLengthRule{MaxLength: 16},
		},
	}
}

// MarkdownTargetStore keeps markdown targets by code.
type MarkdownTargetStore interface {
	Find(code string) (*MarkdownTarget, bool)
	Save(item *MarkdownTarget)
	Remove(code string) bool
	List() []*MarkdownTarget
}

// MemoryMarkdownTargetStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownTargetStore struct {
	Items map[string]*MarkdownTarget
	Order []string
}

var _ MarkdownTargetStore = (*MemoryMarkdownTargetStore)(nil)

func (m *MemoryMarkdownTargetStore) Find(code string) (*MarkdownTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownTargetStore) Save(item *MarkdownTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownTargetStore) Remove(code string) bool {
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

func (m *MemoryMarkdownTargetStore) List() []*MarkdownTarget {
	out := []*MarkdownTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownTargetStore() MarkdownTargetStore {
	return &MemoryMarkdownTargetStore{Items: map[string]*MarkdownTarget{}, Order: []string{}}
}

// CachedMarkdownTargetStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownTargetStore struct {
	Inner  MarkdownTargetStore
	Cache  *cache.TTLCache[*MarkdownTarget]
	Hits   int
	Misses int
}

var _ MarkdownTargetStore = (*CachedMarkdownTargetStore)(nil)

func (c *CachedMarkdownTargetStore) Find(code string) (*MarkdownTarget, bool) {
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

func (c *CachedMarkdownTargetStore) Save(item *MarkdownTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownTargetStore) List() []*MarkdownTarget {
	return c.Inner.List()
}

func NewCachedMarkdownTargetStore(inner MarkdownTargetStore, ttl int, clockValue clock.Clock) MarkdownTargetStore {
	return &CachedMarkdownTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownTarget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownTargetQuery selects markdown targets. Empty fields match all.
type MarkdownTargetQuery struct {
	Segment  string
	MinLimit int
	Statuses []string
	Limit    int
}

func (m *MarkdownTargetQuery) Matches(item *MarkdownTarget) bool {
	if m.Segment != "" && text.Normalize(item.Segment) != text.Normalize(m.Segment) {
		return false
	}
	if item.Limit < m.MinLimit {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownTargetQuery) Apply(items []*MarkdownTarget) []*MarkdownTarget {
	matched := collections.Filter(items, func(candidate *MarkdownTarget) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownTargets(store MarkdownTargetStore, query *MarkdownTargetQuery) []*MarkdownTarget {
	return query.Apply(store.List())
}

// MarkdownTargetView how screens and exports show a markdown target.
type MarkdownTargetView struct {
	Code         string
	Name         string
	Segment      string
	LimitText    string
	ExternalRef  string
	DiscountRate string
	Source       string
	Summary      string
	StatusLabel  string
}

func ToMarkdownTargetView(item *MarkdownTarget) *MarkdownTargetView {
	return &MarkdownTargetView{
		Code:         item.Code,
		Name:         item.Name,
		Segment:      text.Truncate(item.Segment, 80),
		LimitText:    strconv.Itoa(item.Limit),
		ExternalRef:  item.ExternalRef,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Source:       item.Source,
		Summary:      item.Summary,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownTargetViews(items []*MarkdownTarget) []*MarkdownTargetView {
	views := []*MarkdownTargetView{}
	for _, item := range items {
		views = append(views, ToMarkdownTargetView(item))
	}
	return views
}

func SumMarkdownTargetView(view *MarkdownTargetView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedLimit) + parsedDiscountRate, nil
}

// MarkdownTargetReport totals of markdown targets by segment.
type MarkdownTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *MarkdownTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *MarkdownTargetReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildMarkdownTargetReport(title string, items []*MarkdownTarget, clockValue clock.Clock) *MarkdownTargetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &MarkdownTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// MarkdownTargetDesk moves markdown targets through their life cycle and keeps a journal of what it did.
type MarkdownTargetDesk struct {
	Store     MarkdownTargetStore
	Validator *MarkdownTargetValidator
	Clock     clock.Clock
	Journal   []string
}

func (m *MarkdownTargetDesk) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownTargetDesk) Start(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown target %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownTargetStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (m *MarkdownTargetDesk) Close(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown target %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownTargetStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (m *MarkdownTargetDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewMarkdownTargetDesk(store MarkdownTargetStore, clockValue clock.Clock) *MarkdownTargetDesk {
	return &MarkdownTargetDesk{
		Store:     store,
		Validator: DefaultMarkdownTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MarkdownTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ClassifyMarkdownTarget names the band a markdown target score falls in.
func ClassifyMarkdownTarget(score float64) string {
	if score < 8.7 {
		return "critical"
	}
	if score < 28.2 {
		return "high"
	}
	if score < 53.2 {
		return "low"
	}
	if score < 84.7 {
		return "watch"
	}
	return "medium"
}

func MergeMarkdownTargetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
