package target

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// MarkdownDraftStatus where a markdown draft is in its life cycle.
type MarkdownDraftStatus string

const (
	MarkdownDraftStatusPlanned    MarkdownDraftStatus = "planned"
	MarkdownDraftStatusScheduled  MarkdownDraftStatus = "scheduled"
	MarkdownDraftStatusInProgress MarkdownDraftStatus = "in_progress"
	MarkdownDraftStatusCompleted  MarkdownDraftStatus = "completed"
	MarkdownDraftStatusCancelled  MarkdownDraftStatus = "cancelled"
)

// MarkdownDraft is one markdown draft, with what the planners need to act on it.
type MarkdownDraft struct {
	Code       string
	Label      string
	Weight     float64
	Priority   int
	Region     string
	MarginRate float64
	Rate       float64
	ExpiresAt  int
	StoreID    string
	BasketSize int
	Title      string
	Status     MarkdownDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownDraft) IsTerminal() bool {
	switch m.Status {
	case MarkdownDraftStatusCancelled:
		return true
	}
	return false
}

func (m *MarkdownDraft) CanMoveTo(next MarkdownDraftStatus) bool {
	switch m.Status {
	case MarkdownDraftStatusPlanned:
		return next == MarkdownDraftStatusCompleted
	case MarkdownDraftStatusScheduled:
		switch next {
		case MarkdownDraftStatusInProgress:
			return true
		}
		return false
	case MarkdownDraftStatusInProgress:
		return next == MarkdownDraftStatusCompleted || next == MarkdownDraftStatusCancelled
	case MarkdownDraftStatusCompleted:
		switch next {
		case MarkdownDraftStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownDraft) MoveTo(next MarkdownDraftStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown draft %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (m *MarkdownDraft) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", m.Code, m.Label)
}

func (m *MarkdownDraft) EffectiveTotal() float64 {
	return math.Round((float64(m.ExpiresAt)+float64(m.Priority))*100) / 100
}

func (m *MarkdownDraft) Copy() *MarkdownDraft {
	return &MarkdownDraft{
		Code:       m.Code,
		Label:      m.Label,
		Weight:     m.Weight,
		Priority:   m.Priority,
		Region:     m.Region,
		MarginRate: m.MarginRate,
		Rate:       m.Rate,
		ExpiresAt:  m.ExpiresAt,
		StoreID:    m.StoreID,
		BasketSize: m.BasketSize,
		Title:      m.Title,
		Status:     m.Status,
	}
}

func (m *MarkdownDraft) GroupKey() string {
	return text.Normalize(m.Region)
}

// NewMarkdownDraft starts a markdown draft in status planned.
func NewMarkdownDraft(code string, label string) *MarkdownDraft {
	return &MarkdownDraft{
		Code:       code,
		Label:      label,
		Weight:     0.0,
		Priority:   0,
		Region:     "",
		MarginRate: 0.0,
		Rate:       0.0,
		ExpiresAt:  0,
		StoreID:    "",
		BasketSize: 0,
		Title:      "",
		Status:     MarkdownDraftStatusPlanned,
	}
}

// MarkdownDraftRule is a rule a markdown draft must pass. Check returns its problems, or none.
type MarkdownDraftRule interface {
	Check(item *MarkdownDraft) []string
}

type MarkdownDraftRequiredCodeRule struct {
	Message string
}

var _ MarkdownDraftRule = (*MarkdownDraftRequiredCodeRule)(nil)

func (m *MarkdownDraftRequiredCodeRule) Check(item *MarkdownDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownDraftStoreIDLengthRule struct {
	MaxLength int
}

var _ MarkdownDraftRule = (*MarkdownDraftStoreIDLengthRule)(nil)

func (m *MarkdownDraftStoreIDLengthRule) Check(item *MarkdownDraft) []string {
	size := len(item.StoreID)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownDraftRateRangeRule struct {
	Min float64
	Max float64
}

var _ MarkdownDraftRule = (*MarkdownDraftRateRangeRule)(nil)

func (m *MarkdownDraftRateRangeRule) Check(item *MarkdownDraft) []string {
	value := item.Rate
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, m.Max))
	}
	return problems
}

type MarkdownDraftRequiredStoreIDRule struct {
	Message string
}

var _ MarkdownDraftRule = (*MarkdownDraftRequiredStoreIDRule)(nil)

func (m *MarkdownDraftRequiredStoreIDRule) Check(item *MarkdownDraft) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownDraftCodeLengthRule struct {
	MaxLength int
}

var _ MarkdownDraftRule = (*MarkdownDraftCodeLengthRule)(nil)

func (m *MarkdownDraftCodeLengthRule) Check(item *MarkdownDraft) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownDraftPriorityRangeRule struct {
	Min int
	Max int
}

var _ MarkdownDraftRule = (*MarkdownDraftPriorityRangeRule)(nil)

func (m *MarkdownDraftPriorityRangeRule) Check(item *MarkdownDraft) []string {
	value := item.Priority
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

// MarkdownDraftValidator runs every rule of a markdown draft.
type MarkdownDraftValidator struct {
	Rules []MarkdownDraftRule
}

func (m *MarkdownDraftValidator) Validate(item *MarkdownDraft) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *MarkdownDraftValidator) RequireValid(item *MarkdownDraft) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownDraftValidator) ValidateAll(items []*MarkdownDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownDraftValidator() *MarkdownDraftValidator {
	return &MarkdownDraftValidator{
		Rules: []MarkdownDraftRule{
			&MarkdownDraftRequiredCodeRule{Message: "markdown draft needs an entry"},
			&MarkdownDraftStoreIDLengthRule{MaxLength: 3600},
			&MarkdownDraftRateRangeRule{Min: 5.8, Max: 4448.1},
			&MarkdownDraftRequiredStoreIDRule{Message: "markdown draft needs an entry"},
			&MarkdownDraftCodeLengthRule{MaxLength: 255},
			&MarkdownDraftPriorityRangeRule{Min: 32, Max: 3600},
		},
	}
}

// MarkdownDraftStore keeps markdown drafts by code.
type MarkdownDraftStore interface {
	Find(code string) (*MarkdownDraft, bool)
	Save(item *MarkdownDraft)
	Remove(code string) bool
	List() []*MarkdownDraft
}

// MemoryMarkdownDraftStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownDraftStore struct {
	Items map[string]*MarkdownDraft
	Order []string
}

var _ MarkdownDraftStore = (*MemoryMarkdownDraftStore)(nil)

func (m *MemoryMarkdownDraftStore) Find(code string) (*MarkdownDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownDraftStore) Save(item *MarkdownDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownDraftStore) Remove(code string) bool {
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

func (m *MemoryMarkdownDraftStore) List() []*MarkdownDraft {
	out := []*MarkdownDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownDraftStore() MarkdownDraftStore {
	return &MemoryMarkdownDraftStore{Items: map[string]*MarkdownDraft{}, Order: []string{}}
}

// CachedMarkdownDraftStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownDraftStore struct {
	Inner  MarkdownDraftStore
	Cache  *cache.TTLCache[*MarkdownDraft]
	Hits   int
	Misses int
}

var _ MarkdownDraftStore = (*CachedMarkdownDraftStore)(nil)

func (c *CachedMarkdownDraftStore) Find(code string) (*MarkdownDraft, bool) {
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

func (c *CachedMarkdownDraftStore) Save(item *MarkdownDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownDraftStore) List() []*MarkdownDraft {
	return c.Inner.List()
}

func NewCachedMarkdownDraftStore(inner MarkdownDraftStore, ttl int, clockValue clock.Clock) MarkdownDraftStore {
	return &CachedMarkdownDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownDraft](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownDraftQuery selects markdown drafts. Empty fields match all.
type MarkdownDraftQuery struct {
	Region      string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (m *MarkdownDraftQuery) Matches(item *MarkdownDraft) bool {
	if m.Region != "" && text.Normalize(item.Region) != text.Normalize(m.Region) {
		return false
	}
	if item.Priority < m.MinPriority {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownDraftQuery) Apply(items []*MarkdownDraft) []*MarkdownDraft {
	matched := collections.Filter(items, func(candidate *MarkdownDraft) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownDrafts(store MarkdownDraftStore, query *MarkdownDraftQuery) []*MarkdownDraft {
	return query.Apply(store.List())
}

// MarkdownDraftStep is one step of the markdown draft calculation.
type MarkdownDraftStep interface {
	Describe() string
	Adjust(item *MarkdownDraft, value float64) float64
}

type RegionMarkdownDraftAdjuster struct {
	Factors map[string]float64
}

var _ MarkdownDraftStep = (*RegionMarkdownDraftAdjuster)(nil)

func (r *RegionMarkdownDraftAdjuster) Describe() string {
	return "by region"
}

func (r *RegionMarkdownDraftAdjuster) Adjust(item *MarkdownDraft, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MarkdownDraftMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ MarkdownDraftStep = (*MarkdownDraftMarginRateOffsetAdjuster)(nil)

func (m *MarkdownDraftMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", m.Weight)
}

func (m *MarkdownDraftMarginRateOffsetAdjuster) Adjust(item *MarkdownDraft, value float64) float64 {
	return value + item.MarginRate*m.Weight
}

type TieredMarkdownDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ MarkdownDraftStep = (*TieredMarkdownDraftAdjuster)(nil)

func (tmda *TieredMarkdownDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmda.Bounds))
}

func (tmda *TieredMarkdownDraftAdjuster) Adjust(item *MarkdownDraft, value float64) float64 {
	for index := range len(tmda.Bounds) {
		if value <= tmda.Bounds[index] && index < len(tmda.Rates) {
			return value * tmda.Rates[index]
		}
	}
	return value
}

type FlaggedMarkdownDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownDraftStep = (*FlaggedMarkdownDraftAdjuster)(nil)

func (f *FlaggedMarkdownDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownDraftAdjuster) Adjust(item *MarkdownDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// MarkdownDraftEngine runs the markdown draft steps in order and keeps a trace of each.
type MarkdownDraftEngine struct {
	Steps   []MarkdownDraftStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownDraftEngine) Price(item *MarkdownDraft) float64 {
	current := item.EffectiveTotal()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *MarkdownDraftEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownDraftEngine) EvaluateAll(items []*MarkdownDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Price(item)
	}
	return results
}

func DefaultMarkdownDraftEngine(flagsValue *flags.Registry) *MarkdownDraftEngine {
	return &MarkdownDraftEngine{
		Steps: []MarkdownDraftStep{
			&RegionMarkdownDraftAdjuster{Factors: map[string]float64{"retail": 1.15, "south": 1.28}},
			&MarkdownDraftMarginRateOffsetAdjuster{Weight: 0.23},
			&TieredMarkdownDraftAdjuster{Bounds: []float64{5878.0, 6516.0}, Rates: []float64{1.14, 0.84}},
			&FlaggedMarkdownDraftAdjuster{Flags: flagsValue, Flag: "markdown-draft-primary", Percent: -9.3},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 40735.6,
	}
}

// MarkdownDraftView how screens and exports show a markdown draft.
type MarkdownDraftView struct {
	Code           string
	Label          string
	Weight         string
	Priority       string
	RegionText     string
	MarginRateText string
	Rate           string
	ExpiresAt      string
	StoreID        string
	BasketSize     string
	Title          string
	StatusLabel    string
}

func ToMarkdownDraftView(item *MarkdownDraft) *MarkdownDraftView {
	return &MarkdownDraftView{
		Code:           item.Code,
		Label:          item.Label,
		Weight:         strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Priority:       strconv.Itoa(item.Priority),
		RegionText:     item.Region,
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Rate:           strconv.FormatFloat(item.Rate, 'f', 2, 64),
		ExpiresAt:      strconv.Itoa(item.ExpiresAt),
		StoreID:        item.StoreID,
		BasketSize:     strconv.Itoa(item.BasketSize),
		Title:          item.Title,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownDraftViews(items []*MarkdownDraft) []*MarkdownDraftView {
	views := []*MarkdownDraftView{}
	for _, item := range items {
		views = append(views, ToMarkdownDraftView(item))
	}
	return views
}

func SumMarkdownDraftView(view *MarkdownDraftView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return parsedWeight + float64(parsedPriority) + parsedMarginRate, nil
}

// MarkdownDraftReport totals of markdown drafts by region.
type MarkdownDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *MarkdownDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *MarkdownDraftReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"region", "count", "total", "share"})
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

func BuildMarkdownDraftReport(title string, items []*MarkdownDraft, clockValue clock.Clock) *MarkdownDraftReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &MarkdownDraftReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// MarkdownDraftWorkflow moves markdown drafts through their life cycle and keeps a journal of what it did.
type MarkdownDraftWorkflow struct {
	Store     MarkdownDraftStore
	Validator *MarkdownDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *MarkdownDraftEngine
}

func (m *MarkdownDraftWorkflow) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownDraftWorkflow) Advance(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown draft %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownDraftStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (m *MarkdownDraftWorkflow) Settle(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown draft %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownDraftStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (m *MarkdownDraftWorkflow) Quote(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("markdown draft %v not found", code)
	}
	result := m.Engine.Price(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *MarkdownDraftWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewMarkdownDraftWorkflow(store MarkdownDraftStore, clockValue clock.Clock, flagsValue *flags.Registry) *MarkdownDraftWorkflow {
	return &MarkdownDraftWorkflow{
		Store:     store,
		Validator: DefaultMarkdownDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultMarkdownDraftEngine(flagsValue),
	}
}

// ClassifyMarkdownDraft names the band a markdown draft score falls in.
func ClassifyMarkdownDraft(score float64) string {
	if score < 13.6 {
		return "ok"
	}
	if score < 62.2 {
		return "low"
	}
	if score < 73.2 {
		return "high"
	}
	return "elevated"
}

func MarkdownDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// MarkdownDraftBudgetFit counts how many amounts fit in a budget of 25708.0, in order.
func MarkdownDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25708.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
