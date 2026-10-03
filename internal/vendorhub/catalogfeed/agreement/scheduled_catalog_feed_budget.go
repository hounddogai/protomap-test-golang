package agreement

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledCatalogFeedBudgetStatus where a scheduled catalog feed budget is in its life cycle.
type ScheduledCatalogFeedBudgetStatus string

const (
	ScheduledCatalogFeedBudgetStatusIdle     ScheduledCatalogFeedBudgetStatus = "idle"
	ScheduledCatalogFeedBudgetStatusWarming  ScheduledCatalogFeedBudgetStatus = "warming"
	ScheduledCatalogFeedBudgetStatusReady    ScheduledCatalogFeedBudgetStatus = "ready"
	ScheduledCatalogFeedBudgetStatusDraining ScheduledCatalogFeedBudgetStatus = "draining"
	ScheduledCatalogFeedBudgetStatusStopped  ScheduledCatalogFeedBudgetStatus = "stopped"
)

// ScheduledCatalogFeedBudget is a scheduled catalog feed budget as the catalog feed team keeps it.
type ScheduledCatalogFeedBudget struct {
	Code        string
	Title       string
	TaxCode     string
	Channel     string
	ExternalRef string
	Score       float64
	Status      ScheduledCatalogFeedBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledCatalogFeedBudget) IsTerminal() bool {
	switch s.Status {
	case ScheduledCatalogFeedBudgetStatusStopped:
		return true
	}
	return false
}

func (s *ScheduledCatalogFeedBudget) CanMoveTo(next ScheduledCatalogFeedBudgetStatus) bool {
	switch s.Status {
	case ScheduledCatalogFeedBudgetStatusIdle:
		switch next {
		case ScheduledCatalogFeedBudgetStatusDraining, ScheduledCatalogFeedBudgetStatusStopped:
			return true
		}
		return false
	case ScheduledCatalogFeedBudgetStatusWarming:
		switch next {
		case ScheduledCatalogFeedBudgetStatusDraining:
			return true
		}
		return false
	case ScheduledCatalogFeedBudgetStatusReady:
		switch next {
		case ScheduledCatalogFeedBudgetStatusDraining:
			return true
		}
		return false
	case ScheduledCatalogFeedBudgetStatusDraining:
		return next == ScheduledCatalogFeedBudgetStatusStopped
	}
	return false
}

func (s *ScheduledCatalogFeedBudget) MoveTo(next ScheduledCatalogFeedBudgetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled catalog feed budget %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledCatalogFeedBudget) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *ScheduledCatalogFeedBudget) MeasuredValue() float64 {
	return s.Score
}

func (s *ScheduledCatalogFeedBudget) Copy() *ScheduledCatalogFeedBudget {
	return &ScheduledCatalogFeedBudget{
		Code:        s.Code,
		Title:       s.Title,
		TaxCode:     s.TaxCode,
		Channel:     s.Channel,
		ExternalRef: s.ExternalRef,
		Score:       s.Score,
		Status:      s.Status,
	}
}

func (s *ScheduledCatalogFeedBudget) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewScheduledCatalogFeedBudget starts a scheduled catalog feed budget in status idle.
func NewScheduledCatalogFeedBudget(code string, title string) *ScheduledCatalogFeedBudget {
	return &ScheduledCatalogFeedBudget{
		Code:        code,
		Title:       title,
		TaxCode:     "",
		Channel:     "",
		ExternalRef: "",
		Score:       0.0,
		Status:      ScheduledCatalogFeedBudgetStatusIdle,
	}
}

// ScheduledCatalogFeedBudgetRule is a rule a scheduled catalog feed budget must pass. Check returns its
// problems, or none.
type ScheduledCatalogFeedBudgetRule interface {
	Check(item *ScheduledCatalogFeedBudget) []string
}

type ScheduledCatalogFeedBudgetTitleLengthRule struct {
	MaxLength int
}

var _ ScheduledCatalogFeedBudgetRule = (*ScheduledCatalogFeedBudgetTitleLengthRule)(nil)

func (s *ScheduledCatalogFeedBudgetTitleLengthRule) Check(item *ScheduledCatalogFeedBudget) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledCatalogFeedBudgetRequiredTitleRule struct {
	Message string
}

var _ ScheduledCatalogFeedBudgetRule = (*ScheduledCatalogFeedBudgetRequiredTitleRule)(nil)

func (s *ScheduledCatalogFeedBudgetRequiredTitleRule) Check(item *ScheduledCatalogFeedBudget) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledCatalogFeedBudgetCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledCatalogFeedBudgetRule = (*ScheduledCatalogFeedBudgetCodeLengthRule)(nil)

func (s *ScheduledCatalogFeedBudgetCodeLengthRule) Check(item *ScheduledCatalogFeedBudget) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScheduledCatalogFeedBudgetValidator runs every rule of a scheduled catalog feed budget.
type ScheduledCatalogFeedBudgetValidator struct {
	Rules []ScheduledCatalogFeedBudgetRule
}

func (s *ScheduledCatalogFeedBudgetValidator) Validate(item *ScheduledCatalogFeedBudget) []string {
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

func (s *ScheduledCatalogFeedBudgetValidator) RequireValid(item *ScheduledCatalogFeedBudget) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledCatalogFeedBudgetValidator) ValidateAll(items []*ScheduledCatalogFeedBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledCatalogFeedBudgetValidator() *ScheduledCatalogFeedBudgetValidator {
	return &ScheduledCatalogFeedBudgetValidator{
		Rules: []ScheduledCatalogFeedBudgetRule{
			&ScheduledCatalogFeedBudgetTitleLengthRule{MaxLength: 1000},
			&ScheduledCatalogFeedBudgetRequiredTitleRule{
				Message: "scheduled catalog feed budget needs an entry",
			},
			&ScheduledCatalogFeedBudgetCodeLengthRule{MaxLength: 1000},
		},
	}
}

// ScheduledCatalogFeedBudgetStore keeps scheduled catalog feed budgets by code.
type ScheduledCatalogFeedBudgetStore interface {
	Find(code string) (*ScheduledCatalogFeedBudget, bool)
	Save(item *ScheduledCatalogFeedBudget)
	Remove(code string) bool
	List() []*ScheduledCatalogFeedBudget
}

// MemoryScheduledCatalogFeedBudgetStore keeps records in memory, in the order they were first saved.
type MemoryScheduledCatalogFeedBudgetStore struct {
	Items map[string]*ScheduledCatalogFeedBudget
	Order []string
}

var _ ScheduledCatalogFeedBudgetStore = (*MemoryScheduledCatalogFeedBudgetStore)(nil)

func (m *MemoryScheduledCatalogFeedBudgetStore) Find(code string) (*ScheduledCatalogFeedBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledCatalogFeedBudgetStore) Save(item *ScheduledCatalogFeedBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledCatalogFeedBudgetStore) Remove(code string) bool {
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

func (m *MemoryScheduledCatalogFeedBudgetStore) List() []*ScheduledCatalogFeedBudget {
	out := []*ScheduledCatalogFeedBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledCatalogFeedBudgetStore() ScheduledCatalogFeedBudgetStore {
	return &MemoryScheduledCatalogFeedBudgetStore{
		Items: map[string]*ScheduledCatalogFeedBudget{},
		Order: []string{},
	}
}

// CachedScheduledCatalogFeedBudgetStore serves reads from a short-lived cache in front of another store.
type CachedScheduledCatalogFeedBudgetStore struct {
	Inner  ScheduledCatalogFeedBudgetStore
	Cache  *cache.TTLCache[*ScheduledCatalogFeedBudget]
	Hits   int
	Misses int
}

var _ ScheduledCatalogFeedBudgetStore = (*CachedScheduledCatalogFeedBudgetStore)(nil)

func (c *CachedScheduledCatalogFeedBudgetStore) Find(code string) (*ScheduledCatalogFeedBudget, bool) {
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

func (c *CachedScheduledCatalogFeedBudgetStore) Save(item *ScheduledCatalogFeedBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledCatalogFeedBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledCatalogFeedBudgetStore) List() []*ScheduledCatalogFeedBudget {
	return c.Inner.List()
}

func NewCachedScheduledCatalogFeedBudgetStore(inner ScheduledCatalogFeedBudgetStore, ttl int, clockValue clock.Clock) ScheduledCatalogFeedBudgetStore {
	return &CachedScheduledCatalogFeedBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledCatalogFeedBudget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledCatalogFeedBudgetQuery selects scheduled catalog feed budgets. Empty fields match all.
type ScheduledCatalogFeedBudgetQuery struct {
	Channel  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (s *ScheduledCatalogFeedBudgetQuery) Matches(item *ScheduledCatalogFeedBudget) bool {
	if s.Channel != "" && text.Normalize(item.Channel) != text.Normalize(s.Channel) {
		return false
	}
	if item.Score < s.MinScore {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledCatalogFeedBudgetQuery) Apply(items []*ScheduledCatalogFeedBudget) []*ScheduledCatalogFeedBudget {
	matched := collections.Filter(items, func(candidate *ScheduledCatalogFeedBudget) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledCatalogFeedBudgets(store ScheduledCatalogFeedBudgetStore, query *ScheduledCatalogFeedBudgetQuery) []*ScheduledCatalogFeedBudget {
	return query.Apply(store.List())
}

// ScheduledCatalogFeedBudgetFactor is one step of the scheduled catalog feed budget calculation.
type ScheduledCatalogFeedBudgetFactor interface {
	Describe() string
	Adjust(item *ScheduledCatalogFeedBudget, value float64) float64
}

type ScheduledCatalogFeedBudgetScoreOffsetAdjuster struct {
	Weight float64
}

var _ ScheduledCatalogFeedBudgetFactor = (*ScheduledCatalogFeedBudgetScoreOffsetAdjuster)(nil)

func (s *ScheduledCatalogFeedBudgetScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", s.Weight)
}

func (s *ScheduledCatalogFeedBudgetScoreOffsetAdjuster) Adjust(item *ScheduledCatalogFeedBudget, value float64) float64 {
	return value + item.Score*s.Weight
}

type FlaggedScheduledCatalogFeedBudgetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledCatalogFeedBudgetFactor = (*FlaggedScheduledCatalogFeedBudgetAdjuster)(nil)

func (f *FlaggedScheduledCatalogFeedBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledCatalogFeedBudgetAdjuster) Adjust(item *ScheduledCatalogFeedBudget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ChannelScheduledCatalogFeedBudgetAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledCatalogFeedBudgetFactor = (*ChannelScheduledCatalogFeedBudgetAdjuster)(nil)

func (c *ChannelScheduledCatalogFeedBudgetAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelScheduledCatalogFeedBudgetAdjuster) Adjust(item *ScheduledCatalogFeedBudget, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentScheduledCatalogFeedBudgetAdjuster struct {
	Percent float64
}

var _ ScheduledCatalogFeedBudgetFactor = (*PercentScheduledCatalogFeedBudgetAdjuster)(nil)

func (p *PercentScheduledCatalogFeedBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledCatalogFeedBudgetAdjuster) Adjust(item *ScheduledCatalogFeedBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapScheduledCatalogFeedBudgetAdjuster struct {
	Cap float64
}

var _ ScheduledCatalogFeedBudgetFactor = (*CapScheduledCatalogFeedBudgetAdjuster)(nil)

func (c *CapScheduledCatalogFeedBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledCatalogFeedBudgetAdjuster) Adjust(item *ScheduledCatalogFeedBudget, value float64) float64 {
	return min(value, c.Cap)
}

// ScheduledCatalogFeedBudgetEngine runs the scheduled catalog feed budget steps in order and keeps a trace of
// each.
type ScheduledCatalogFeedBudgetEngine struct {
	Steps   []ScheduledCatalogFeedBudgetFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledCatalogFeedBudgetEngine) Run(item *ScheduledCatalogFeedBudget) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledCatalogFeedBudgetEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledCatalogFeedBudgetEngine) EvaluateAll(items []*ScheduledCatalogFeedBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultScheduledCatalogFeedBudgetEngine(flagsValue *flags.Registry) *ScheduledCatalogFeedBudgetEngine {
	return &ScheduledCatalogFeedBudgetEngine{
		Steps: []ScheduledCatalogFeedBudgetFactor{
			&ScheduledCatalogFeedBudgetScoreOffsetAdjuster{Weight: 1.34},
			&FlaggedScheduledCatalogFeedBudgetAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-catalog-feed-budget-legacy",
				Percent: -2.1,
			},
			&ChannelScheduledCatalogFeedBudgetAdjuster{Factors: map[string]float64{"east": 1.09, "west": 1.06}},
			&PercentScheduledCatalogFeedBudgetAdjuster{Percent: -7.9},
			&CapScheduledCatalogFeedBudgetAdjuster{Cap: 16733.0},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 11446.8,
	}
}

// ScheduledCatalogFeedBudgetView how screens and exports show a scheduled catalog feed budget.
type ScheduledCatalogFeedBudgetView struct {
	CodeText        string
	Title           string
	TaxCodeText     string
	ChannelText     string
	ExternalRefText string
	Score           string
	StatusLabel     string
}

func ToScheduledCatalogFeedBudgetView(item *ScheduledCatalogFeedBudget) *ScheduledCatalogFeedBudgetView {
	return &ScheduledCatalogFeedBudgetView{
		CodeText:        item.Code,
		Title:           item.Title,
		TaxCodeText:     item.TaxCode,
		ChannelText:     item.Channel,
		ExternalRefText: item.ExternalRef,
		Score:           strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledCatalogFeedBudgetViews(items []*ScheduledCatalogFeedBudget) []*ScheduledCatalogFeedBudgetView {
	views := []*ScheduledCatalogFeedBudgetView{}
	for _, item := range items {
		views = append(views, ToScheduledCatalogFeedBudgetView(item))
	}
	return views
}

func SumScheduledCatalogFeedBudgetView(view *ScheduledCatalogFeedBudgetView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

// ScheduledCatalogFeedBudgetReport totals of scheduled catalog feed budgets by channel.
type ScheduledCatalogFeedBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledCatalogFeedBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledCatalogFeedBudgetReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"channel", "count", "total", "share"})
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

func BuildScheduledCatalogFeedBudgetReport(title string, items []*ScheduledCatalogFeedBudget, clockValue clock.Clock) *ScheduledCatalogFeedBudgetReport {
	groups := collections.GroupBy(items, func(entry *ScheduledCatalogFeedBudget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScheduledCatalogFeedBudget) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ScheduledCatalogFeedBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScheduledCatalogFeedBudgetManager moves scheduled catalog feed budgets through their life cycle and keeps a
// journal of what it did.
type ScheduledCatalogFeedBudgetManager struct {
	Store     ScheduledCatalogFeedBudgetStore
	Validator *ScheduledCatalogFeedBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScheduledCatalogFeedBudgetEngine
}

func (s *ScheduledCatalogFeedBudgetManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledCatalogFeedBudgetManager) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled catalog feed budget %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledCatalogFeedBudgetStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ScheduledCatalogFeedBudgetManager) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled catalog feed budget %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledCatalogFeedBudgetStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ScheduledCatalogFeedBudgetManager) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scheduled catalog feed budget %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScheduledCatalogFeedBudgetManager) Sweep(cutoff int) int {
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

func NewScheduledCatalogFeedBudgetManager(store ScheduledCatalogFeedBudgetStore, clockValue clock.Clock, flagsValue *flags.Registry) *ScheduledCatalogFeedBudgetManager {
	return &ScheduledCatalogFeedBudgetManager{
		Store:     store,
		Validator: DefaultScheduledCatalogFeedBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScheduledCatalogFeedBudgetEngine(flagsValue),
	}
}

func ScheduledCatalogFeedBudgetBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ScheduledCatalogFeedBudgetBudgetFit counts how many amounts fit in a budget of 80963.0, in order.
func ScheduledCatalogFeedBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80963.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeScheduledCatalogFeedBudgetCode puts a scheduled catalog feed budget code in its canonical SCFB-
// form.
func NormalizeScheduledCatalogFeedBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SCFB-") {
		return clean
	}
	return fmt.Sprintf("SCFB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeScheduledCatalogFeedBudget runs the default retry policy against a probe that succeeds late.
func ProbeScheduledCatalogFeedBudget() int {
	policy := retry.DefaultPolicy("scheduled-catalog-feed-budget")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
