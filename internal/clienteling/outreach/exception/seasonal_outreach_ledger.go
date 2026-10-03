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

// SeasonalOutreachLedgerStatus where a seasonal outreach ledger is in its life cycle.
type SeasonalOutreachLedgerStatus string

const (
	SeasonalOutreachLedgerStatusPlanned    SeasonalOutreachLedgerStatus = "planned"
	SeasonalOutreachLedgerStatusScheduled  SeasonalOutreachLedgerStatus = "scheduled"
	SeasonalOutreachLedgerStatusInProgress SeasonalOutreachLedgerStatus = "in_progress"
	SeasonalOutreachLedgerStatusCompleted  SeasonalOutreachLedgerStatus = "completed"
	SeasonalOutreachLedgerStatusCancelled  SeasonalOutreachLedgerStatus = "cancelled"
)

// SeasonalOutreachLedger is one seasonal outreach ledger, with what the planners need to act on it.
type SeasonalOutreachLedger struct {
	Code      string
	Title     string
	Margin    float64
	GraceDays int
	Phone     string
	Checksum  string
	Country   string
	Attempts  int
	Status    SeasonalOutreachLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalOutreachLedger) IsTerminal() bool {
	switch s.Status {
	case SeasonalOutreachLedgerStatusCancelled:
		return true
	}
	return false
}

func (s *SeasonalOutreachLedger) CanMoveTo(next SeasonalOutreachLedgerStatus) bool {
	switch s.Status {
	case SeasonalOutreachLedgerStatusPlanned:
		switch next {
		case SeasonalOutreachLedgerStatusCancelled:
			return true
		}
		return false
	case SeasonalOutreachLedgerStatusScheduled:
		switch next {
		case SeasonalOutreachLedgerStatusInProgress, SeasonalOutreachLedgerStatusCancelled:
			return true
		}
		return false
	case SeasonalOutreachLedgerStatusInProgress:
		return next == SeasonalOutreachLedgerStatusCompleted || next == SeasonalOutreachLedgerStatusCancelled
	case SeasonalOutreachLedgerStatusCompleted:
		return next == SeasonalOutreachLedgerStatusCancelled
	}
	return false
}

func (s *SeasonalOutreachLedger) MoveTo(next SeasonalOutreachLedgerStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal outreach ledger %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalOutreachLedger) Label() string {
	return fmt.Sprintf("%v %v", "seasonal outreach ledger", s.Code)
}

func (s *SeasonalOutreachLedger) WeightedTotal() float64 {
	return math.Round((s.Margin+float64(s.Attempts))*100) / 100
}

func (s *SeasonalOutreachLedger) Copy() *SeasonalOutreachLedger {
	return &SeasonalOutreachLedger{
		Code:      s.Code,
		Title:     s.Title,
		Margin:    s.Margin,
		GraceDays: s.GraceDays,
		Phone:     s.Phone,
		Checksum:  s.Checksum,
		Country:   s.Country,
		Attempts:  s.Attempts,
		Status:    s.Status,
	}
}

func (s *SeasonalOutreachLedger) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewSeasonalOutreachLedger starts a seasonal outreach ledger in status planned.
func NewSeasonalOutreachLedger(code string, title string) *SeasonalOutreachLedger {
	return &SeasonalOutreachLedger{
		Code:      code,
		Title:     title,
		Margin:    0.0,
		GraceDays: 0,
		Phone:     "",
		Checksum:  "",
		Country:   "",
		Attempts:  0,
		Status:    SeasonalOutreachLedgerStatusPlanned,
	}
}

// SeasonalOutreachLedgerRule is a rule a seasonal outreach ledger must pass. Check returns its problems, or
// none.
type SeasonalOutreachLedgerRule interface {
	Check(item *SeasonalOutreachLedger) []string
}

type SeasonalOutreachLedgerAttemptsRangeRule struct {
	Min int
	Max int
}

var _ SeasonalOutreachLedgerRule = (*SeasonalOutreachLedgerAttemptsRangeRule)(nil)

func (s *SeasonalOutreachLedgerAttemptsRangeRule) Check(item *SeasonalOutreachLedger) []string {
	value := item.Attempts
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, s.Max))
	}
	return problems
}

type SeasonalOutreachLedgerPhoneLengthRule struct {
	MaxLength int
}

var _ SeasonalOutreachLedgerRule = (*SeasonalOutreachLedgerPhoneLengthRule)(nil)

func (s *SeasonalOutreachLedgerPhoneLengthRule) Check(item *SeasonalOutreachLedger) []string {
	size := len(item.Phone)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalOutreachLedgerCodePrefixRule struct {
	Prefix string
}

var _ SeasonalOutreachLedgerRule = (*SeasonalOutreachLedgerCodePrefixRule)(nil)

func (s *SeasonalOutreachLedgerCodePrefixRule) Check(item *SeasonalOutreachLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SeasonalOutreachLedgerAllowedCodeRule struct {
	Allowed []string
}

var _ SeasonalOutreachLedgerRule = (*SeasonalOutreachLedgerAllowedCodeRule)(nil)

func (s *SeasonalOutreachLedgerAllowedCodeRule) Check(item *SeasonalOutreachLedger) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

// SeasonalOutreachLedgerValidator runs every rule of a seasonal outreach ledger.
type SeasonalOutreachLedgerValidator struct {
	Rules []SeasonalOutreachLedgerRule
}

func (s *SeasonalOutreachLedgerValidator) Validate(item *SeasonalOutreachLedger) []string {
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

func (s *SeasonalOutreachLedgerValidator) RequireValid(item *SeasonalOutreachLedger) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalOutreachLedgerValidator) ValidateAll(items []*SeasonalOutreachLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalOutreachLedgerValidator() *SeasonalOutreachLedgerValidator {
	return &SeasonalOutreachLedgerValidator{
		Rules: []SeasonalOutreachLedgerRule{
			&SeasonalOutreachLedgerAttemptsRangeRule{Min: 80, Max: 3600},
			&SeasonalOutreachLedgerPhoneLengthRule{MaxLength: 1000},
			&SeasonalOutreachLedgerCodePrefixRule{Prefix: "OPS"},
			&SeasonalOutreachLedgerAllowedCodeRule{Allowed: []string{}},
		},
	}
}

// SeasonalOutreachLedgerStore keeps seasonal outreach ledgers by code.
type SeasonalOutreachLedgerStore interface {
	Find(code string) (*SeasonalOutreachLedger, bool)
	Save(item *SeasonalOutreachLedger)
	Remove(code string) bool
	List() []*SeasonalOutreachLedger
}

// MemorySeasonalOutreachLedgerStore keeps records in memory, in the order they were first saved.
type MemorySeasonalOutreachLedgerStore struct {
	Items map[string]*SeasonalOutreachLedger
	Order []string
}

var _ SeasonalOutreachLedgerStore = (*MemorySeasonalOutreachLedgerStore)(nil)

func (m *MemorySeasonalOutreachLedgerStore) Find(code string) (*SeasonalOutreachLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalOutreachLedgerStore) Save(item *SeasonalOutreachLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalOutreachLedgerStore) Remove(code string) bool {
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

func (m *MemorySeasonalOutreachLedgerStore) List() []*SeasonalOutreachLedger {
	out := []*SeasonalOutreachLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalOutreachLedgerStore() SeasonalOutreachLedgerStore {
	return &MemorySeasonalOutreachLedgerStore{Items: map[string]*SeasonalOutreachLedger{}, Order: []string{}}
}

// CachedSeasonalOutreachLedgerStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalOutreachLedgerStore struct {
	Inner  SeasonalOutreachLedgerStore
	Cache  *cache.TTLCache[*SeasonalOutreachLedger]
	Hits   int
	Misses int
}

var _ SeasonalOutreachLedgerStore = (*CachedSeasonalOutreachLedgerStore)(nil)

func (c *CachedSeasonalOutreachLedgerStore) Find(code string) (*SeasonalOutreachLedger, bool) {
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

func (c *CachedSeasonalOutreachLedgerStore) Save(item *SeasonalOutreachLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalOutreachLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalOutreachLedgerStore) List() []*SeasonalOutreachLedger {
	return c.Inner.List()
}

func NewCachedSeasonalOutreachLedgerStore(inner SeasonalOutreachLedgerStore, ttl int, clockValue clock.Clock) SeasonalOutreachLedgerStore {
	return &CachedSeasonalOutreachLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalOutreachLedger](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalOutreachLedgerQuery selects seasonal outreach ledgers. Empty fields match all.
type SeasonalOutreachLedgerQuery struct {
	Country     string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (s *SeasonalOutreachLedgerQuery) Matches(item *SeasonalOutreachLedger) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
		return false
	}
	if item.Attempts < s.MinAttempts {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalOutreachLedgerQuery) Apply(items []*SeasonalOutreachLedger) []*SeasonalOutreachLedger {
	matched := collections.Filter(items, func(candidate *SeasonalOutreachLedger) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalOutreachLedgers(store SeasonalOutreachLedgerStore, query *SeasonalOutreachLedgerQuery) []*SeasonalOutreachLedger {
	return query.Apply(store.List())
}

// SeasonalOutreachLedgerView how screens and exports show a seasonal outreach ledger.
type SeasonalOutreachLedgerView struct {
	CodeText     string
	TitleText    string
	Margin       string
	GraceDays    string
	Phone        string
	Checksum     string
	Country      string
	AttemptsText string
	StatusLabel  string
}

func ToSeasonalOutreachLedgerView(item *SeasonalOutreachLedger) *SeasonalOutreachLedgerView {
	return &SeasonalOutreachLedgerView{
		CodeText:     item.Code,
		TitleText:    item.Title,
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		GraceDays:    strconv.Itoa(item.GraceDays),
		Phone:        text.Truncate(item.Phone, 80),
		Checksum:     item.Checksum,
		Country:      text.Truncate(item.Country, 40),
		AttemptsText: strconv.Itoa(item.Attempts),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalOutreachLedgerViews(items []*SeasonalOutreachLedger) []*SeasonalOutreachLedgerView {
	views := []*SeasonalOutreachLedgerView{}
	for _, item := range items {
		views = append(views, ToSeasonalOutreachLedgerView(item))
	}
	return views
}

func SumSeasonalOutreachLedgerView(view *SeasonalOutreachLedgerView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return parsedMargin + float64(parsedGraceDays) + float64(parsedAttempts), nil
}

// SeasonalOutreachLedgerReport totals of seasonal outreach ledgers by country.
type SeasonalOutreachLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalOutreachLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalOutreachLedgerReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"country", "count", "total", "share"})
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

func BuildSeasonalOutreachLedgerReport(title string, items []*SeasonalOutreachLedger, clockValue clock.Clock) *SeasonalOutreachLedgerReport {
	groups := collections.GroupBy(items, func(entry *SeasonalOutreachLedger) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SeasonalOutreachLedger) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &SeasonalOutreachLedgerReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SeasonalOutreachLedgerManager moves seasonal outreach ledgers through their life cycle and keeps a journal
// of what it did.
type SeasonalOutreachLedgerManager struct {
	Store     SeasonalOutreachLedgerStore
	Validator *SeasonalOutreachLedgerValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SeasonalOutreachLedgerManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalOutreachLedgerManager) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal outreach ledger %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalOutreachLedgerStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *SeasonalOutreachLedgerManager) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal outreach ledger %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalOutreachLedgerStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *SeasonalOutreachLedgerManager) Sweep(cutoff int) int {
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

func NewSeasonalOutreachLedgerManager(store SeasonalOutreachLedgerStore, clockValue clock.Clock) *SeasonalOutreachLedgerManager {
	return &SeasonalOutreachLedgerManager{
		Store:     store,
		Validator: DefaultSeasonalOutreachLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func SeasonalOutreachLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.94
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func SeasonalOutreachLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
