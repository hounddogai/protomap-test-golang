package segment

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockEntryStatus where a safety stock entry is in its life cycle.
type SafetyStockEntryStatus string

const (
	SafetyStockEntryStatusPlanned    SafetyStockEntryStatus = "planned"
	SafetyStockEntryStatusScheduled  SafetyStockEntryStatus = "scheduled"
	SafetyStockEntryStatusInProgress SafetyStockEntryStatus = "in_progress"
	SafetyStockEntryStatusCompleted  SafetyStockEntryStatus = "completed"
	SafetyStockEntryStatusCancelled  SafetyStockEntryStatus = "cancelled"
)

// SafetyStockEntry is one safety stock entry, with what the planners need to act on it.
type SafetyStockEntry struct {
	Code        string
	Label       string
	Source      string
	EndsAt      int
	ExternalRef string
	Status      SafetyStockEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockEntry) IsTerminal() bool {
	switch s.Status {
	case SafetyStockEntryStatusCancelled:
		return true
	}
	return false
}

func (s *SafetyStockEntry) CanMoveTo(next SafetyStockEntryStatus) bool {
	switch s.Status {
	case SafetyStockEntryStatusPlanned:
		return next == SafetyStockEntryStatusInProgress
	case SafetyStockEntryStatusScheduled:
		switch next {
		case SafetyStockEntryStatusCompleted:
			return true
		}
		return false
	case SafetyStockEntryStatusInProgress:
		return next == SafetyStockEntryStatusCompleted || next == SafetyStockEntryStatusCancelled
	case SafetyStockEntryStatusCompleted:
		switch next {
		case SafetyStockEntryStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *SafetyStockEntry) MoveTo(next SafetyStockEntryStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock entry %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *SafetyStockEntry) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *SafetyStockEntry) MeasuredValue() float64 {
	return float64(s.EndsAt)
}

func (s *SafetyStockEntry) Copy() *SafetyStockEntry {
	return &SafetyStockEntry{
		Code:        s.Code,
		Label:       s.Label,
		Source:      s.Source,
		EndsAt:      s.EndsAt,
		ExternalRef: s.ExternalRef,
		Status:      s.Status,
	}
}

func (s *SafetyStockEntry) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewSafetyStockEntry starts a safety stock entry in status planned.
func NewSafetyStockEntry(code string, label string) *SafetyStockEntry {
	return &SafetyStockEntry{
		Code:        code,
		Label:       label,
		Source:      "",
		EndsAt:      0,
		ExternalRef: "",
		Status:      SafetyStockEntryStatusPlanned,
	}
}

// SafetyStockEntryRule is a rule a safety stock entry must pass. Check returns its problems, or none.
type SafetyStockEntryRule interface {
	Check(item *SafetyStockEntry) []string
}

type SafetyStockEntryExternalRefLengthRule struct {
	MaxLength int
}

var _ SafetyStockEntryRule = (*SafetyStockEntryExternalRefLengthRule)(nil)

func (s *SafetyStockEntryExternalRefLengthRule) Check(item *SafetyStockEntry) []string {
	size := len(item.ExternalRef)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockEntryRequiredSourceRule struct {
	Message string
}

var _ SafetyStockEntryRule = (*SafetyStockEntryRequiredSourceRule)(nil)

func (s *SafetyStockEntryRequiredSourceRule) Check(item *SafetyStockEntry) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockEntryEndsAtRangeRule struct {
	Min int
	Max int
}

var _ SafetyStockEntryRule = (*SafetyStockEntryEndsAtRangeRule)(nil)

func (s *SafetyStockEntryEndsAtRangeRule) Check(item *SafetyStockEntry) []string {
	value := item.EndsAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SafetyStockEntryAllowedLabelRule struct {
	Allowed []string
}

var _ SafetyStockEntryRule = (*SafetyStockEntryAllowedLabelRule)(nil)

func (s *SafetyStockEntryAllowedLabelRule) Check(item *SafetyStockEntry) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is too long", item.Label)}
	}
	return []string{}
}

type SafetyStockEntryCodePrefixRule struct {
	Prefix string
}

var _ SafetyStockEntryRule = (*SafetyStockEntryCodePrefixRule)(nil)

func (s *SafetyStockEntryCodePrefixRule) Check(item *SafetyStockEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SafetyStockEntryRequiredCodeRule struct {
	Message string
}

var _ SafetyStockEntryRule = (*SafetyStockEntryRequiredCodeRule)(nil)

func (s *SafetyStockEntryRequiredCodeRule) Check(item *SafetyStockEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SafetyStockEntryValidator runs every rule of a safety stock entry.
type SafetyStockEntryValidator struct {
	Rules []SafetyStockEntryRule
}

func (s *SafetyStockEntryValidator) Validate(item *SafetyStockEntry) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SafetyStockEntryValidator) RequireValid(item *SafetyStockEntry) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockEntryValidator) ValidateAll(items []*SafetyStockEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockEntryValidator() *SafetyStockEntryValidator {
	return &SafetyStockEntryValidator{
		Rules: []SafetyStockEntryRule{
			&SafetyStockEntryExternalRefLengthRule{MaxLength: 64},
			&SafetyStockEntryRequiredSourceRule{Message: "safety stock entry needs a value"},
			&SafetyStockEntryEndsAtRangeRule{Min: 32, Max: 255},
			&SafetyStockEntryAllowedLabelRule{Allowed: []string{}},
			&SafetyStockEntryCodePrefixRule{Prefix: "X"},
			&SafetyStockEntryRequiredCodeRule{Message: "safety stock entry needs an entry"},
		},
	}
}

// SafetyStockEntryStore keeps safety stock entries by code.
type SafetyStockEntryStore interface {
	Find(code string) (*SafetyStockEntry, bool)
	Save(item *SafetyStockEntry)
	Remove(code string) bool
	List() []*SafetyStockEntry
}

// MemorySafetyStockEntryStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockEntryStore struct {
	Items map[string]*SafetyStockEntry
	Order []string
}

var _ SafetyStockEntryStore = (*MemorySafetyStockEntryStore)(nil)

func (m *MemorySafetyStockEntryStore) Find(code string) (*SafetyStockEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockEntryStore) Save(item *SafetyStockEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockEntryStore) Remove(code string) bool {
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

func (m *MemorySafetyStockEntryStore) List() []*SafetyStockEntry {
	out := []*SafetyStockEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockEntryStore() SafetyStockEntryStore {
	return &MemorySafetyStockEntryStore{Items: map[string]*SafetyStockEntry{}, Order: []string{}}
}

// CachedSafetyStockEntryStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockEntryStore struct {
	Inner  SafetyStockEntryStore
	Cache  *cache.TTLCache[*SafetyStockEntry]
	Hits   int
	Misses int
}

var _ SafetyStockEntryStore = (*CachedSafetyStockEntryStore)(nil)

func (c *CachedSafetyStockEntryStore) Find(code string) (*SafetyStockEntry, bool) {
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

func (c *CachedSafetyStockEntryStore) Save(item *SafetyStockEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockEntryStore) List() []*SafetyStockEntry {
	return c.Inner.List()
}

func NewCachedSafetyStockEntryStore(inner SafetyStockEntryStore, ttl int, clockValue clock.Clock) SafetyStockEntryStore {
	return &CachedSafetyStockEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockEntry](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockEntryQuery selects safety stock entries. Empty fields match all.
type SafetyStockEntryQuery struct {
	Source    string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (s *SafetyStockEntryQuery) Matches(item *SafetyStockEntry) bool {
	if s.Source != "" && text.Normalize(item.Source) != text.Normalize(s.Source) {
		return false
	}
	if item.EndsAt < s.MinEndsAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockEntryQuery) Apply(items []*SafetyStockEntry) []*SafetyStockEntry {
	matched := collections.Filter(items, func(candidate *SafetyStockEntry) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockEntries(store SafetyStockEntryStore, query *SafetyStockEntryQuery) []*SafetyStockEntry {
	return query.Apply(store.List())
}

// SafetyStockEntryView how screens and exports show a safety stock entry.
type SafetyStockEntryView struct {
	Code        string
	Label       string
	Source      string
	EndsAt      string
	ExternalRef string
	StatusLabel string
}

func ToSafetyStockEntryView(item *SafetyStockEntry) *SafetyStockEntryView {
	return &SafetyStockEntryView{
		Code:        item.Code,
		Label:       text.Truncate(item.Label, 40),
		Source:      item.Source,
		EndsAt:      strconv.Itoa(item.EndsAt),
		ExternalRef: item.ExternalRef,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockEntryViews(items []*SafetyStockEntry) []*SafetyStockEntryView {
	views := []*SafetyStockEntryView{}
	for _, item := range items {
		views = append(views, ToSafetyStockEntryView(item))
	}
	return views
}

func SumSafetyStockEntryView(view *SafetyStockEntryView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedEndsAt), nil
}

// SafetyStockEntryReport totals of safety stock entries by source.
type SafetyStockEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockEntryReport) Render() string {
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

func BuildSafetyStockEntryReport(title string, items []*SafetyStockEntry, clockValue clock.Clock) *SafetyStockEntryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &SafetyStockEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func SafetyStockEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func SafetyStockEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ProbeSafetyStockEntry runs the default retry policy against a probe that succeeds late.
func ProbeSafetyStockEntry() int {
	policy := retry.DefaultPolicy("safety-stock-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SafetyStockEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.77
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
