// Package ledger holds the stylist ledger records of clienteling's stylist work, and the rules, stores, and
// calculations around them.
package ledger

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

// StylistLedgerStatus where a stylist ledger is in its life cycle.
type StylistLedgerStatus string

const (
	StylistLedgerStatusPlanned    StylistLedgerStatus = "planned"
	StylistLedgerStatusScheduled  StylistLedgerStatus = "scheduled"
	StylistLedgerStatusInProgress StylistLedgerStatus = "in_progress"
	StylistLedgerStatusCompleted  StylistLedgerStatus = "completed"
	StylistLedgerStatusCancelled  StylistLedgerStatus = "cancelled"
)

// StylistLedger is a stylist ledger. Its code is unique within a tenant.
type StylistLedger struct {
	Code            string
	Title           string
	Minimum         float64
	DurationMinutes int
	UpdatedAt       int
	Status          StylistLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistLedger) IsTerminal() bool {
	switch s.Status {
	case StylistLedgerStatusCancelled:
		return true
	}
	return false
}

func (s *StylistLedger) CanMoveTo(next StylistLedgerStatus) bool {
	switch s.Status {
	case StylistLedgerStatusPlanned:
		switch next {
		case StylistLedgerStatusScheduled, StylistLedgerStatusInProgress:
			return true
		}
		return false
	case StylistLedgerStatusScheduled:
		return next == StylistLedgerStatusCompleted || next == StylistLedgerStatusCancelled
	case StylistLedgerStatusInProgress:
		return next == StylistLedgerStatusCompleted
	case StylistLedgerStatusCompleted:
		return next == StylistLedgerStatusCancelled
	}
	return false
}

func (s *StylistLedger) MoveTo(next StylistLedgerStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist ledger %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *StylistLedger) Label() string {
	return fmt.Sprintf("%v %v", "stylist ledger", s.Code)
}

func (s *StylistLedger) ProjectedValue() float64 {
	return math.Round(s.Minimum*float64(s.DurationMinutes)*100) / 100
}

func (s *StylistLedger) Copy() *StylistLedger {
	return &StylistLedger{
		Code:            s.Code,
		Title:           s.Title,
		Minimum:         s.Minimum,
		DurationMinutes: s.DurationMinutes,
		UpdatedAt:       s.UpdatedAt,
		Status:          s.Status,
	}
}

func (s *StylistLedger) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewStylistLedger starts a stylist ledger in status planned.
func NewStylistLedger(code string, title string) *StylistLedger {
	return &StylistLedger{
		Code:            code,
		Title:           title,
		Minimum:         0.0,
		DurationMinutes: 0,
		UpdatedAt:       0,
		Status:          StylistLedgerStatusPlanned,
	}
}

// StylistLedgerRule is a rule a stylist ledger must pass. Check returns its problems, or none.
type StylistLedgerRule interface {
	Check(item *StylistLedger) []string
}

type StylistLedgerTitleLengthRule struct {
	MaxLength int
}

var _ StylistLedgerRule = (*StylistLedgerTitleLengthRule)(nil)

func (s *StylistLedgerTitleLengthRule) Check(item *StylistLedger) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistLedgerDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ StylistLedgerRule = (*StylistLedgerDurationMinutesRangeRule)(nil)

func (s *StylistLedgerDurationMinutesRangeRule) Check(item *StylistLedger) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, s.Max))
	}
	return problems
}

type StylistLedgerCodePrefixRule struct {
	Prefix string
}

var _ StylistLedgerRule = (*StylistLedgerCodePrefixRule)(nil)

func (s *StylistLedgerCodePrefixRule) Check(item *StylistLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StylistLedgerCodeLengthRule struct {
	MaxLength int
}

var _ StylistLedgerRule = (*StylistLedgerCodeLengthRule)(nil)

func (s *StylistLedgerCodeLengthRule) Check(item *StylistLedger) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistLedgerUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ StylistLedgerRule = (*StylistLedgerUpdatedAtRangeRule)(nil)

func (s *StylistLedgerUpdatedAtRangeRule) Check(item *StylistLedger) []string {
	value := item.UpdatedAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// StylistLedgerValidator runs every rule of a stylist ledger.
type StylistLedgerValidator struct {
	Rules []StylistLedgerRule
}

func (s *StylistLedgerValidator) Validate(item *StylistLedger) []string {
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

func (s *StylistLedgerValidator) RequireValid(item *StylistLedger) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistLedgerValidator) ValidateAll(items []*StylistLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistLedgerValidator() *StylistLedgerValidator {
	return &StylistLedgerValidator{
		Rules: []StylistLedgerRule{
			&StylistLedgerTitleLengthRule{MaxLength: 80},
			&StylistLedgerDurationMinutesRangeRule{Min: 1000, Max: 3600},
			&StylistLedgerCodePrefixRule{Prefix: "X"},
			&StylistLedgerCodeLengthRule{MaxLength: 255},
			&StylistLedgerUpdatedAtRangeRule{Min: 120, Max: 120},
		},
	}
}

// StylistLedgerStore keeps stylist ledgers by code.
type StylistLedgerStore interface {
	Find(code string) (*StylistLedger, bool)
	Save(item *StylistLedger)
	Remove(code string) bool
	List() []*StylistLedger
}

// MemoryStylistLedgerStore keeps records in memory, in the order they were first saved.
type MemoryStylistLedgerStore struct {
	Items map[string]*StylistLedger
	Order []string
}

var _ StylistLedgerStore = (*MemoryStylistLedgerStore)(nil)

func (m *MemoryStylistLedgerStore) Find(code string) (*StylistLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistLedgerStore) Save(item *StylistLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistLedgerStore) Remove(code string) bool {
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

func (m *MemoryStylistLedgerStore) List() []*StylistLedger {
	out := []*StylistLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistLedgerStore() StylistLedgerStore {
	return &MemoryStylistLedgerStore{Items: map[string]*StylistLedger{}, Order: []string{}}
}

// CachedStylistLedgerStore serves reads from a short-lived cache in front of another store.
type CachedStylistLedgerStore struct {
	Inner  StylistLedgerStore
	Cache  *cache.TTLCache[*StylistLedger]
	Hits   int
	Misses int
}

var _ StylistLedgerStore = (*CachedStylistLedgerStore)(nil)

func (c *CachedStylistLedgerStore) Find(code string) (*StylistLedger, bool) {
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

func (c *CachedStylistLedgerStore) Save(item *StylistLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistLedgerStore) List() []*StylistLedger {
	return c.Inner.List()
}

func NewCachedStylistLedgerStore(inner StylistLedgerStore, ttl int, clockValue clock.Clock) StylistLedgerStore {
	return &CachedStylistLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistLedger](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistLedgerQuery selects stylist ledgers. Empty fields match all.
type StylistLedgerQuery struct {
	Title      string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (s *StylistLedgerQuery) Matches(item *StylistLedger) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Minimum < s.MinMinimum {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistLedgerQuery) Apply(items []*StylistLedger) []*StylistLedger {
	matched := collections.Filter(items, func(candidate *StylistLedger) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistLedgers(store StylistLedgerStore, query *StylistLedgerQuery) []*StylistLedger {
	return query.Apply(store.List())
}

// StylistLedgerView how screens and exports show a stylist ledger.
type StylistLedgerView struct {
	Code            string
	Title           string
	Minimum         string
	DurationMinutes string
	UpdatedAtText   string
	StatusLabel     string
}

func ToStylistLedgerView(item *StylistLedger) *StylistLedgerView {
	return &StylistLedgerView{
		Code:            item.Code,
		Title:           item.Title,
		Minimum:         strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		UpdatedAtText:   strconv.Itoa(item.UpdatedAt),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToStylistLedgerViews(items []*StylistLedger) []*StylistLedgerView {
	views := []*StylistLedgerView{}
	for _, item := range items {
		views = append(views, ToStylistLedgerView(item))
	}
	return views
}

func SumStylistLedgerView(view *StylistLedgerView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedMinimum + float64(parsedDurationMinutes) + float64(parsedUpdatedAt), nil
}

// StylistLedgerReport totals of stylist ledgers by title.
type StylistLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistLedgerReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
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

func BuildStylistLedgerReport(title string, items []*StylistLedger, clockValue clock.Clock) *StylistLedgerReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &StylistLedgerReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// StylistLedgerWorkflow moves stylist ledgers through their life cycle and keeps a journal of what it did.
type StylistLedgerWorkflow struct {
	Store     StylistLedgerStore
	Validator *StylistLedgerValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *StylistLedgerWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StylistLedgerWorkflow) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist ledger %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StylistLedgerStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *StylistLedgerWorkflow) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist ledger %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StylistLedgerStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *StylistLedgerWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewStylistLedgerWorkflow(store StylistLedgerStore, clockValue clock.Clock) *StylistLedgerWorkflow {
	return &StylistLedgerWorkflow{
		Store:     store,
		Validator: DefaultStylistLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func StylistLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ProbeStylistLedger runs the default retry policy against a probe that succeeds late.
func ProbeStylistLedger() int {
	policy := retry.DefaultPolicy("stylist-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
