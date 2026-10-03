package checkpoint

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictRemittanceSummaryStatus where a strict remittance summary is in its life cycle.
type StrictRemittanceSummaryStatus string

const (
	StrictRemittanceSummaryStatusRequested StrictRemittanceSummaryStatus = "requested"
	StrictRemittanceSummaryStatusGranted   StrictRemittanceSummaryStatus = "granted"
	StrictRemittanceSummaryStatusRevoked   StrictRemittanceSummaryStatus = "revoked"
	StrictRemittanceSummaryStatusExpired   StrictRemittanceSummaryStatus = "expired"
)

// StrictRemittanceSummary is a strict remittance summary as the remittance team keeps it.
type StrictRemittanceSummary struct {
	Code      string
	Label     string
	Unit      string
	Timezone  string
	Pinned    bool
	Budget    float64
	ShelfCode string
	Status    StrictRemittanceSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictRemittanceSummary) IsTerminal() bool {
	switch s.Status {
	case StrictRemittanceSummaryStatusExpired:
		return true
	}
	return false
}

func (s *StrictRemittanceSummary) CanMoveTo(next StrictRemittanceSummaryStatus) bool {
	switch s.Status {
	case StrictRemittanceSummaryStatusRequested:
		switch next {
		case StrictRemittanceSummaryStatusGranted, StrictRemittanceSummaryStatusRevoked:
			return true
		}
		return false
	case StrictRemittanceSummaryStatusGranted:
		return next == StrictRemittanceSummaryStatusExpired
	case StrictRemittanceSummaryStatusRevoked:
		return next == StrictRemittanceSummaryStatusExpired
	}
	return false
}

func (s *StrictRemittanceSummary) MoveTo(next StrictRemittanceSummaryStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict remittance summary %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictRemittanceSummary) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "strict remittance summary", s.Code)
}

func (s *StrictRemittanceSummary) MeasuredValue() float64 {
	return s.Budget
}

func (s *StrictRemittanceSummary) Copy() *StrictRemittanceSummary {
	return &StrictRemittanceSummary{
		Code:      s.Code,
		Label:     s.Label,
		Unit:      s.Unit,
		Timezone:  s.Timezone,
		Pinned:    s.Pinned,
		Budget:    s.Budget,
		ShelfCode: s.ShelfCode,
		Status:    s.Status,
	}
}

func (s *StrictRemittanceSummary) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewStrictRemittanceSummary starts a strict remittance summary in status requested.
func NewStrictRemittanceSummary(code string, label string) *StrictRemittanceSummary {
	return &StrictRemittanceSummary{
		Code:      code,
		Label:     label,
		Unit:      "",
		Timezone:  "",
		Pinned:    false,
		Budget:    0.0,
		ShelfCode: "",
		Status:    StrictRemittanceSummaryStatusRequested,
	}
}

// StrictRemittanceSummaryRule is a rule a strict remittance summary must pass. Check returns its problems, or
// none.
type StrictRemittanceSummaryRule interface {
	Check(item *StrictRemittanceSummary) []string
}

type StrictRemittanceSummaryRequiredTimezoneRule struct {
	Message string
}

var _ StrictRemittanceSummaryRule = (*StrictRemittanceSummaryRequiredTimezoneRule)(nil)

func (s *StrictRemittanceSummaryRequiredTimezoneRule) Check(item *StrictRemittanceSummary) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictRemittanceSummaryTimezoneLengthRule struct {
	MaxLength int
}

var _ StrictRemittanceSummaryRule = (*StrictRemittanceSummaryTimezoneLengthRule)(nil)

func (s *StrictRemittanceSummaryTimezoneLengthRule) Check(item *StrictRemittanceSummary) []string {
	size := len(item.Timezone)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictRemittanceSummaryAllowedTimezoneRule struct {
	Allowed []string
}

var _ StrictRemittanceSummaryRule = (*StrictRemittanceSummaryAllowedTimezoneRule)(nil)

func (s *StrictRemittanceSummaryAllowedTimezoneRule) Check(item *StrictRemittanceSummary) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Timezone)) {
		return []string{fmt.Sprintf("timezone %v is missing", item.Timezone)}
	}
	return []string{}
}

// StrictRemittanceSummaryValidator runs every rule of a strict remittance summary.
type StrictRemittanceSummaryValidator struct {
	Rules []StrictRemittanceSummaryRule
}

func (s *StrictRemittanceSummaryValidator) Validate(item *StrictRemittanceSummary) []string {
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

func (s *StrictRemittanceSummaryValidator) RequireValid(item *StrictRemittanceSummary) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictRemittanceSummaryValidator) ValidateAll(items []*StrictRemittanceSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictRemittanceSummaryValidator() *StrictRemittanceSummaryValidator {
	return &StrictRemittanceSummaryValidator{
		Rules: []StrictRemittanceSummaryRule{
			&StrictRemittanceSummaryRequiredTimezoneRule{Message: "strict remittance summary needs this field"},
			&StrictRemittanceSummaryTimezoneLengthRule{MaxLength: 255},
			&StrictRemittanceSummaryAllowedTimezoneRule{Allowed: []string{"seasonal", "regional", "weighted"}},
		},
	}
}

// StrictRemittanceSummaryStore keeps strict remittance summaries by code.
type StrictRemittanceSummaryStore interface {
	Find(code string) (*StrictRemittanceSummary, bool)
	Save(item *StrictRemittanceSummary)
	Remove(code string) bool
	List() []*StrictRemittanceSummary
}

// MemoryStrictRemittanceSummaryStore keeps records in memory, in the order they were first saved.
type MemoryStrictRemittanceSummaryStore struct {
	Items map[string]*StrictRemittanceSummary
	Order []string
}

var _ StrictRemittanceSummaryStore = (*MemoryStrictRemittanceSummaryStore)(nil)

func (m *MemoryStrictRemittanceSummaryStore) Find(code string) (*StrictRemittanceSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictRemittanceSummaryStore) Save(item *StrictRemittanceSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictRemittanceSummaryStore) Remove(code string) bool {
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

func (m *MemoryStrictRemittanceSummaryStore) List() []*StrictRemittanceSummary {
	out := []*StrictRemittanceSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictRemittanceSummaryStore() StrictRemittanceSummaryStore {
	return &MemoryStrictRemittanceSummaryStore{Items: map[string]*StrictRemittanceSummary{}, Order: []string{}}
}

// CachedStrictRemittanceSummaryStore serves reads from a short-lived cache in front of another store.
type CachedStrictRemittanceSummaryStore struct {
	Inner  StrictRemittanceSummaryStore
	Cache  *cache.TTLCache[*StrictRemittanceSummary]
	Hits   int
	Misses int
}

var _ StrictRemittanceSummaryStore = (*CachedStrictRemittanceSummaryStore)(nil)

func (c *CachedStrictRemittanceSummaryStore) Find(code string) (*StrictRemittanceSummary, bool) {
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

func (c *CachedStrictRemittanceSummaryStore) Save(item *StrictRemittanceSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictRemittanceSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictRemittanceSummaryStore) List() []*StrictRemittanceSummary {
	return c.Inner.List()
}

func NewCachedStrictRemittanceSummaryStore(inner StrictRemittanceSummaryStore, ttl int, clockValue clock.Clock) StrictRemittanceSummaryStore {
	return &CachedStrictRemittanceSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictRemittanceSummary](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictRemittanceSummaryQuery selects strict remittance summaries. Empty fields match all.
type StrictRemittanceSummaryQuery struct {
	Unit      string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (s *StrictRemittanceSummaryQuery) Matches(item *StrictRemittanceSummary) bool {
	if s.Unit != "" && text.Normalize(item.Unit) != text.Normalize(s.Unit) {
		return false
	}
	if item.Budget < s.MinBudget {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictRemittanceSummaryQuery) Apply(items []*StrictRemittanceSummary) []*StrictRemittanceSummary {
	matched := collections.Filter(items, func(candidate *StrictRemittanceSummary) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictRemittanceSummaries(store StrictRemittanceSummaryStore, query *StrictRemittanceSummaryQuery) []*StrictRemittanceSummary {
	return query.Apply(store.List())
}

// StrictRemittanceSummaryView how screens and exports show a strict remittance summary.
type StrictRemittanceSummaryView struct {
	Code         string
	Label        string
	UnitText     string
	TimezoneText string
	Pinned       string
	Budget       string
	ShelfCode    string
	StatusLabel  string
}

func ToStrictRemittanceSummaryView(item *StrictRemittanceSummary) *StrictRemittanceSummaryView {
	return &StrictRemittanceSummaryView{
		Code:         item.Code,
		Label:        text.Truncate(item.Label, 80),
		UnitText:     text.Truncate(item.Unit, 64),
		TimezoneText: item.Timezone,
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		ShelfCode:    item.ShelfCode,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStrictRemittanceSummaryViews(items []*StrictRemittanceSummary) []*StrictRemittanceSummaryView {
	views := []*StrictRemittanceSummaryView{}
	for _, item := range items {
		views = append(views, ToStrictRemittanceSummaryView(item))
	}
	return views
}

func SumStrictRemittanceSummaryView(view *StrictRemittanceSummaryView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedBudget, nil
}

// StrictRemittanceSummaryReport totals of strict remittance summaries by unit.
type StrictRemittanceSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictRemittanceSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictRemittanceSummaryReport) Render() string {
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

func BuildStrictRemittanceSummaryReport(title string, items []*StrictRemittanceSummary, clockValue clock.Clock) *StrictRemittanceSummaryReport {
	groups := collections.GroupBy(items, func(entry *StrictRemittanceSummary) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *StrictRemittanceSummary) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &StrictRemittanceSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// StrictRemittanceSummaryCoordinator moves strict remittance summaries through their life cycle and keeps a
// journal of what it did.
type StrictRemittanceSummaryCoordinator struct {
	Store     StrictRemittanceSummaryStore
	Validator *StrictRemittanceSummaryValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *StrictRemittanceSummaryCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StrictRemittanceSummaryCoordinator) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict remittance summary %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StrictRemittanceSummaryStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *StrictRemittanceSummaryCoordinator) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict remittance summary %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StrictRemittanceSummaryStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *StrictRemittanceSummaryCoordinator) Scan(cutoff int) int {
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

func NewStrictRemittanceSummaryCoordinator(store StrictRemittanceSummaryStore, clockValue clock.Clock) *StrictRemittanceSummaryCoordinator {
	return &StrictRemittanceSummaryCoordinator{
		Store:     store,
		Validator: DefaultStrictRemittanceSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// StrictRemittanceSummaryBudgetFit counts how many amounts fit in a budget of 20374.0, in order.
func StrictRemittanceSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 20374.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeStrictRemittanceSummary runs the default retry policy against a probe that succeeds late.
func ProbeStrictRemittanceSummary() int {
	policy := retry.DefaultPolicy("strict-remittance-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeStrictRemittanceSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyStrictRemittanceSummary names the band a strict remittance summary score falls in.
func ClassifyStrictRemittanceSummary(score float64) string {
	if score < 41.7 {
		return "medium"
	}
	if score < 95.6 {
		return "high"
	}
	return "elevated"
}
