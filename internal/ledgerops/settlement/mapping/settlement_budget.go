package mapping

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

// SettlementBudgetStatus where a settlement budget is in its life cycle.
type SettlementBudgetStatus string

const (
	SettlementBudgetStatusPlanned    SettlementBudgetStatus = "planned"
	SettlementBudgetStatusScheduled  SettlementBudgetStatus = "scheduled"
	SettlementBudgetStatusInProgress SettlementBudgetStatus = "in_progress"
	SettlementBudgetStatusCompleted  SettlementBudgetStatus = "completed"
	SettlementBudgetStatusCancelled  SettlementBudgetStatus = "cancelled"
)

// SettlementBudget is a settlement budget. Its code is unique within a tenant.
type SettlementBudget struct {
	Code         string
	Title        string
	Checksum     string
	Budget       float64
	Margin       float64
	GraceDays    int
	Timezone     string
	DiscountRate float64
	Sequence     int
	Phone        string
	Status       SettlementBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementBudget) IsTerminal() bool {
	switch s.Status {
	case SettlementBudgetStatusCancelled:
		return true
	}
	return false
}

func (s *SettlementBudget) CanMoveTo(next SettlementBudgetStatus) bool {
	switch s.Status {
	case SettlementBudgetStatusPlanned:
		return next == SettlementBudgetStatusInProgress || next == SettlementBudgetStatusCancelled
	case SettlementBudgetStatusScheduled:
		return next == SettlementBudgetStatusCancelled
	case SettlementBudgetStatusInProgress:
		return next == SettlementBudgetStatusCompleted || next == SettlementBudgetStatusCancelled
	case SettlementBudgetStatusCompleted:
		switch next {
		case SettlementBudgetStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementBudget) MoveTo(next SettlementBudgetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement budget %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SettlementBudget) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *SettlementBudget) AdjustedValue() float64 {
	return math.Round((s.DiscountRate-float64(s.GraceDays))*100) / 100
}

func (s *SettlementBudget) Copy() *SettlementBudget {
	return &SettlementBudget{
		Code:         s.Code,
		Title:        s.Title,
		Checksum:     s.Checksum,
		Budget:       s.Budget,
		Margin:       s.Margin,
		GraceDays:    s.GraceDays,
		Timezone:     s.Timezone,
		DiscountRate: s.DiscountRate,
		Sequence:     s.Sequence,
		Phone:        s.Phone,
		Status:       s.Status,
	}
}

func (s *SettlementBudget) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSettlementBudget starts a settlement budget in status planned.
func NewSettlementBudget(code string, title string) *SettlementBudget {
	return &SettlementBudget{
		Code:         code,
		Title:        title,
		Checksum:     "",
		Budget:       0.0,
		Margin:       0.0,
		GraceDays:    0,
		Timezone:     "",
		DiscountRate: 0.0,
		Sequence:     0,
		Phone:        "",
		Status:       SettlementBudgetStatusPlanned,
	}
}

// SettlementBudgetRule is a rule a settlement budget must pass. Check returns its problems, or none.
type SettlementBudgetRule interface {
	Check(item *SettlementBudget) []string
}

type SettlementBudgetCodePrefixRule struct {
	Prefix string
}

var _ SettlementBudgetRule = (*SettlementBudgetCodePrefixRule)(nil)

func (s *SettlementBudgetCodePrefixRule) Check(item *SettlementBudget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SettlementBudgetRequiredTimezoneRule struct {
	Message string
}

var _ SettlementBudgetRule = (*SettlementBudgetRequiredTimezoneRule)(nil)

func (s *SettlementBudgetRequiredTimezoneRule) Check(item *SettlementBudget) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementBudgetGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ SettlementBudgetRule = (*SettlementBudgetGraceDaysRangeRule)(nil)

func (s *SettlementBudgetGraceDaysRangeRule) Check(item *SettlementBudget) []string {
	value := item.GraceDays
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, s.Max))
	}
	return problems
}

type SettlementBudgetRequiredTitleRule struct {
	Message string
}

var _ SettlementBudgetRule = (*SettlementBudgetRequiredTitleRule)(nil)

func (s *SettlementBudgetRequiredTitleRule) Check(item *SettlementBudget) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SettlementBudgetValidator runs every rule of a settlement budget.
type SettlementBudgetValidator struct {
	Rules []SettlementBudgetRule
}

func (s *SettlementBudgetValidator) Validate(item *SettlementBudget) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SettlementBudgetValidator) RequireValid(item *SettlementBudget) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementBudgetValidator) ValidateAll(items []*SettlementBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementBudgetValidator() *SettlementBudgetValidator {
	return &SettlementBudgetValidator{
		Rules: []SettlementBudgetRule{
			&SettlementBudgetCodePrefixRule{Prefix: "OPS"},
			&SettlementBudgetRequiredTimezoneRule{Message: "settlement budget needs an entry"},
			&SettlementBudgetGraceDaysRangeRule{Min: 32, Max: 86400},
			&SettlementBudgetRequiredTitleRule{Message: "settlement budget needs an entry"},
		},
	}
}

// SettlementBudgetStore keeps settlement budgets by code.
type SettlementBudgetStore interface {
	Find(code string) (*SettlementBudget, bool)
	Save(item *SettlementBudget)
	Remove(code string) bool
	List() []*SettlementBudget
}

// MemorySettlementBudgetStore keeps records in memory, in the order they were first saved.
type MemorySettlementBudgetStore struct {
	Items map[string]*SettlementBudget
	Order []string
}

var _ SettlementBudgetStore = (*MemorySettlementBudgetStore)(nil)

func (m *MemorySettlementBudgetStore) Find(code string) (*SettlementBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementBudgetStore) Save(item *SettlementBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementBudgetStore) Remove(code string) bool {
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

func (m *MemorySettlementBudgetStore) List() []*SettlementBudget {
	out := []*SettlementBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementBudgetStore() SettlementBudgetStore {
	return &MemorySettlementBudgetStore{Items: map[string]*SettlementBudget{}, Order: []string{}}
}

// CachedSettlementBudgetStore serves reads from a short-lived cache in front of another store.
type CachedSettlementBudgetStore struct {
	Inner  SettlementBudgetStore
	Cache  *cache.TTLCache[*SettlementBudget]
	Hits   int
	Misses int
}

var _ SettlementBudgetStore = (*CachedSettlementBudgetStore)(nil)

func (c *CachedSettlementBudgetStore) Find(code string) (*SettlementBudget, bool) {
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

func (c *CachedSettlementBudgetStore) Save(item *SettlementBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementBudgetStore) List() []*SettlementBudget {
	return c.Inner.List()
}

func NewCachedSettlementBudgetStore(inner SettlementBudgetStore, ttl int, clockValue clock.Clock) SettlementBudgetStore {
	return &CachedSettlementBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementBudget](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementBudgetQuery selects settlement budgets. Empty fields match all.
type SettlementBudgetQuery struct {
	Title     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (s *SettlementBudgetQuery) Matches(item *SettlementBudget) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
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

func (s *SettlementBudgetQuery) Apply(items []*SettlementBudget) []*SettlementBudget {
	matched := collections.Filter(items, func(candidate *SettlementBudget) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementBudgets(store SettlementBudgetStore, query *SettlementBudgetQuery) []*SettlementBudget {
	return query.Apply(store.List())
}

// SettlementBudgetView how screens and exports show a settlement budget.
type SettlementBudgetView struct {
	Code             string
	Title            string
	Checksum         string
	Budget           string
	Margin           string
	GraceDaysText    string
	Timezone         string
	DiscountRateText string
	SequenceText     string
	PhoneText        string
	StatusLabel      string
}

func ToSettlementBudgetView(item *SettlementBudget) *SettlementBudgetView {
	return &SettlementBudgetView{
		Code:             item.Code,
		Title:            item.Title,
		Checksum:         text.Truncate(item.Checksum, 40),
		Budget:           strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Margin:           strconv.FormatFloat(item.Margin, 'f', 2, 64),
		GraceDaysText:    strconv.Itoa(item.GraceDays),
		Timezone:         item.Timezone,
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		SequenceText:     strconv.Itoa(item.Sequence),
		PhoneText:        item.Phone,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementBudgetViews(items []*SettlementBudget) []*SettlementBudgetView {
	views := []*SettlementBudgetView{}
	for _, item := range items {
		views = append(views, ToSettlementBudgetView(item))
	}
	return views
}

func SumSettlementBudgetView(view *SettlementBudgetView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return parsedBudget + parsedMargin + float64(parsedGraceDays), nil
}

// SettlementBudgetReport totals of settlement budgets by title.
type SettlementBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SettlementBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SettlementBudgetReport) Render() string {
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

func BuildSettlementBudgetReport(title string, items []*SettlementBudget, clockValue clock.Clock) *SettlementBudgetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &SettlementBudgetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// SettlementBudgetDesk moves settlement budgets through their life cycle and keeps a journal of what it did.
type SettlementBudgetDesk struct {
	Store     SettlementBudgetStore
	Validator *SettlementBudgetValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SettlementBudgetDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SettlementBudgetDesk) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement budget %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SettlementBudgetStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *SettlementBudgetDesk) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement budget %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SettlementBudgetStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *SettlementBudgetDesk) Sweep(cutoff int) int {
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

func NewSettlementBudgetDesk(store SettlementBudgetStore, clockValue clock.Clock) *SettlementBudgetDesk {
	return &SettlementBudgetDesk{
		Store:     store,
		Validator: DefaultSettlementBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// SettlementBudgetBudgetFit counts how many amounts fit in a budget of 55683.0, in order.
func SettlementBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55683.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifySettlementBudget names the band a settlement budget score falls in.
func ClassifySettlementBudget(score float64) string {
	if score < 58.5 {
		return "elevated"
	}
	if score < 72.1 {
		return "critical"
	}
	if score < 82.7 {
		return "minimal"
	}
	return "medium"
}

func SettlementBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func SettlementBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.75
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
