package agreement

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

// ScorecardLedgerStatus where a scorecard ledger is in its life cycle.
type ScorecardLedgerStatus string

const (
	ScorecardLedgerStatusCreated   ScorecardLedgerStatus = "created"
	ScorecardLedgerStatusValidated ScorecardLedgerStatus = "validated"
	ScorecardLedgerStatusPublished ScorecardLedgerStatus = "published"
	ScorecardLedgerStatusRetired   ScorecardLedgerStatus = "retired"
)

// ScorecardLedger is a scorecard ledger as the scorecard team keeps it.
type ScorecardLedger struct {
	Code         string
	Label        string
	TaxCode      string
	LeadTimeDays int
	Aisle        string
	Status       ScorecardLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardLedger) IsTerminal() bool {
	switch s.Status {
	case ScorecardLedgerStatusRetired:
		return true
	}
	return false
}

func (s *ScorecardLedger) CanMoveTo(next ScorecardLedgerStatus) bool {
	switch s.Status {
	case ScorecardLedgerStatusCreated:
		switch next {
		case ScorecardLedgerStatusValidated, ScorecardLedgerStatusRetired:
			return true
		}
		return false
	case ScorecardLedgerStatusValidated:
		return next == ScorecardLedgerStatusRetired
	case ScorecardLedgerStatusPublished:
		return next == ScorecardLedgerStatusRetired
	}
	return false
}

func (s *ScorecardLedger) MoveTo(next ScorecardLedgerStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard ledger %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardLedger) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "scorecard ledger", s.Code)
}

func (s *ScorecardLedger) MeasuredValue() float64 {
	return float64(s.LeadTimeDays)
}

func (s *ScorecardLedger) Copy() *ScorecardLedger {
	return &ScorecardLedger{
		Code:         s.Code,
		Label:        s.Label,
		TaxCode:      s.TaxCode,
		LeadTimeDays: s.LeadTimeDays,
		Aisle:        s.Aisle,
		Status:       s.Status,
	}
}

func (s *ScorecardLedger) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScorecardLedger starts a scorecard ledger in status created.
func NewScorecardLedger(code string, label string) *ScorecardLedger {
	return &ScorecardLedger{
		Code:         code,
		Label:        label,
		TaxCode:      "",
		LeadTimeDays: 0,
		Aisle:        "",
		Status:       ScorecardLedgerStatusCreated,
	}
}

// ScorecardLedgerRule is a rule a scorecard ledger must pass. Check returns its problems, or none.
type ScorecardLedgerRule interface {
	Check(item *ScorecardLedger) []string
}

type ScorecardLedgerLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ ScorecardLedgerRule = (*ScorecardLedgerLeadTimeDaysRangeRule)(nil)

func (s *ScorecardLedgerLeadTimeDaysRangeRule) Check(item *ScorecardLedger) []string {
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

type ScorecardLedgerRequiredLabelRule struct {
	Message string
}

var _ ScorecardLedgerRule = (*ScorecardLedgerRequiredLabelRule)(nil)

func (s *ScorecardLedgerRequiredLabelRule) Check(item *ScorecardLedger) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardLedgerCodeLengthRule struct {
	MaxLength int
}

var _ ScorecardLedgerRule = (*ScorecardLedgerCodeLengthRule)(nil)

func (s *ScorecardLedgerCodeLengthRule) Check(item *ScorecardLedger) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardLedgerAisleLengthRule struct {
	MaxLength int
}

var _ ScorecardLedgerRule = (*ScorecardLedgerAisleLengthRule)(nil)

func (s *ScorecardLedgerAisleLengthRule) Check(item *ScorecardLedger) []string {
	size := len(item.Aisle)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardLedgerCodePrefixRule struct {
	Prefix string
}

var _ ScorecardLedgerRule = (*ScorecardLedgerCodePrefixRule)(nil)

func (s *ScorecardLedgerCodePrefixRule) Check(item *ScorecardLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScorecardLedgerRequiredTaxCodeRule struct {
	Message string
}

var _ ScorecardLedgerRule = (*ScorecardLedgerRequiredTaxCodeRule)(nil)

func (s *ScorecardLedgerRequiredTaxCodeRule) Check(item *ScorecardLedger) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScorecardLedgerValidator runs every rule of a scorecard ledger.
type ScorecardLedgerValidator struct {
	Rules []ScorecardLedgerRule
}

func (s *ScorecardLedgerValidator) Validate(item *ScorecardLedger) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScorecardLedgerValidator) RequireValid(item *ScorecardLedger) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardLedgerValidator) ValidateAll(items []*ScorecardLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardLedgerValidator() *ScorecardLedgerValidator {
	return &ScorecardLedgerValidator{
		Rules: []ScorecardLedgerRule{
			&ScorecardLedgerLeadTimeDaysRangeRule{Min: 80, Max: 86400},
			&ScorecardLedgerRequiredLabelRule{Message: "scorecard ledger needs a value"},
			&ScorecardLedgerCodeLengthRule{MaxLength: 3600},
			&ScorecardLedgerAisleLengthRule{MaxLength: 255},
			&ScorecardLedgerCodePrefixRule{Prefix: "OPS"},
			&ScorecardLedgerRequiredTaxCodeRule{Message: "scorecard ledger needs this field"},
		},
	}
}

// ScorecardLedgerStore keeps scorecard ledgers by code.
type ScorecardLedgerStore interface {
	Find(code string) (*ScorecardLedger, bool)
	Save(item *ScorecardLedger)
	Remove(code string) bool
	List() []*ScorecardLedger
}

// MemoryScorecardLedgerStore keeps records in memory, in the order they were first saved.
type MemoryScorecardLedgerStore struct {
	Items map[string]*ScorecardLedger
	Order []string
}

var _ ScorecardLedgerStore = (*MemoryScorecardLedgerStore)(nil)

func (m *MemoryScorecardLedgerStore) Find(code string) (*ScorecardLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardLedgerStore) Save(item *ScorecardLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardLedgerStore) Remove(code string) bool {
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

func (m *MemoryScorecardLedgerStore) List() []*ScorecardLedger {
	out := []*ScorecardLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardLedgerStore() ScorecardLedgerStore {
	return &MemoryScorecardLedgerStore{Items: map[string]*ScorecardLedger{}, Order: []string{}}
}

// CachedScorecardLedgerStore serves reads from a short-lived cache in front of another store.
type CachedScorecardLedgerStore struct {
	Inner  ScorecardLedgerStore
	Cache  *cache.TTLCache[*ScorecardLedger]
	Hits   int
	Misses int
}

var _ ScorecardLedgerStore = (*CachedScorecardLedgerStore)(nil)

func (c *CachedScorecardLedgerStore) Find(code string) (*ScorecardLedger, bool) {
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

func (c *CachedScorecardLedgerStore) Save(item *ScorecardLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardLedgerStore) List() []*ScorecardLedger {
	return c.Inner.List()
}

func NewCachedScorecardLedgerStore(inner ScorecardLedgerStore, ttl int, clockValue clock.Clock) ScorecardLedgerStore {
	return &CachedScorecardLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardLedger](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardLedgerQuery selects scorecard ledgers. Empty fields match all.
type ScorecardLedgerQuery struct {
	Label           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (s *ScorecardLedgerQuery) Matches(item *ScorecardLedger) bool {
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

func (s *ScorecardLedgerQuery) Apply(items []*ScorecardLedger) []*ScorecardLedger {
	matched := collections.Filter(items, func(candidate *ScorecardLedger) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardLedgers(store ScorecardLedgerStore, query *ScorecardLedgerQuery) []*ScorecardLedger {
	return query.Apply(store.List())
}

// ScorecardLedgerView how screens and exports show a scorecard ledger.
type ScorecardLedgerView struct {
	CodeText     string
	Label        string
	TaxCodeText  string
	LeadTimeDays string
	Aisle        string
	StatusLabel  string
}

func ToScorecardLedgerView(item *ScorecardLedger) *ScorecardLedgerView {
	return &ScorecardLedgerView{
		CodeText:     text.Truncate(item.Code, 80),
		Label:        item.Label,
		TaxCodeText:  item.TaxCode,
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Aisle:        text.Truncate(item.Aisle, 40),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardLedgerViews(items []*ScorecardLedger) []*ScorecardLedgerView {
	views := []*ScorecardLedgerView{}
	for _, item := range items {
		views = append(views, ToScorecardLedgerView(item))
	}
	return views
}

func SumScorecardLedgerView(view *ScorecardLedgerView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedLeadTimeDays), nil
}

// ScorecardLedgerReport totals of scorecard ledgers by label.
type ScorecardLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardLedgerReport) Render() string {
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

func BuildScorecardLedgerReport(title string, items []*ScorecardLedger, clockValue clock.Clock) *ScorecardLedgerReport {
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
	return &ScorecardLedgerReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ScorecardLedgerDesk moves scorecard ledgers through their life cycle and keeps a journal of what it did.
type ScorecardLedgerDesk struct {
	Store     ScorecardLedgerStore
	Validator *ScorecardLedgerValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ScorecardLedgerDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScorecardLedgerDesk) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard ledger %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScorecardLedgerStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *ScorecardLedgerDesk) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard ledger %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScorecardLedgerStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *ScorecardLedgerDesk) Scan(cutoff int) int {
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

func NewScorecardLedgerDesk(store ScorecardLedgerStore, clockValue clock.Clock) *ScorecardLedgerDesk {
	return &ScorecardLedgerDesk{
		Store:     store,
		Validator: DefaultScorecardLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ScorecardLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// ClassifyScorecardLedger names the band a scorecard ledger score falls in.
func ClassifyScorecardLedger(score float64) string {
	if score < 25.2 {
		return "high"
	}
	if score < 32.7 {
		return "minimal"
	}
	if score < 47.8 {
		return "watch"
	}
	if score < 47.9 {
		return "medium"
	}
	return "ok"
}

// ScorecardLedgerBudgetFit counts how many amounts fit in a budget of 34290.0, in order.
func ScorecardLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 34290.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
