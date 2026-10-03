// Package draft holds the accrual draft records of ledgerops's accrual work, and the rules, stores, and
// calculations around them.
package draft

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

// AccrualDraftStatus where a accrual draft is in its life cycle.
type AccrualDraftStatus string

const (
	AccrualDraftStatusPlanned    AccrualDraftStatus = "planned"
	AccrualDraftStatusScheduled  AccrualDraftStatus = "scheduled"
	AccrualDraftStatusInProgress AccrualDraftStatus = "in_progress"
	AccrualDraftStatusCompleted  AccrualDraftStatus = "completed"
	AccrualDraftStatusCancelled  AccrualDraftStatus = "cancelled"
)

// AccrualDraft is one accrual draft, with what the planners need to act on it.
type AccrualDraft struct {
	Code      string
	Label     string
	Notes     string
	CreatedAt int
	Rate      float64
	StoreID   string
	Category  string
	Version   int
	Visible   bool
	Revision  int
	Timezone  string
	Status    AccrualDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualDraft) IsTerminal() bool {
	switch a.Status {
	case AccrualDraftStatusCancelled:
		return true
	}
	return false
}

func (a *AccrualDraft) CanMoveTo(next AccrualDraftStatus) bool {
	switch a.Status {
	case AccrualDraftStatusPlanned:
		return next == AccrualDraftStatusInProgress || next == AccrualDraftStatusCompleted
	case AccrualDraftStatusScheduled:
		switch next {
		case AccrualDraftStatusCompleted:
			return true
		}
		return false
	case AccrualDraftStatusInProgress:
		switch next {
		case AccrualDraftStatusCancelled:
			return true
		}
		return false
	case AccrualDraftStatusCompleted:
		return next == AccrualDraftStatusCancelled
	}
	return false
}

func (a *AccrualDraft) MoveTo(next AccrualDraftStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual draft %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.CreatedAt = int(time.Now().Unix())
	a.Version += 1
	return nil
}

func (a *AccrualDraft) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Label)
}

func (a *AccrualDraft) ProjectedVolume() float64 {
	return math.Round((float64(a.Version)+float64(a.CreatedAt))*100) / 100
}

func (a *AccrualDraft) Copy() *AccrualDraft {
	return &AccrualDraft{
		Code:      a.Code,
		Label:     a.Label,
		Notes:     a.Notes,
		CreatedAt: a.CreatedAt,
		Rate:      a.Rate,
		StoreID:   a.StoreID,
		Category:  a.Category,
		Version:   a.Version,
		Visible:   a.Visible,
		Revision:  a.Revision,
		Timezone:  a.Timezone,
		Status:    a.Status,
	}
}

func (a *AccrualDraft) GroupKey() string {
	return text.Normalize(a.Category)
}

// NewAccrualDraft starts a accrual draft in status planned.
func NewAccrualDraft(code string, label string) *AccrualDraft {
	return &AccrualDraft{
		Code:      code,
		Label:     label,
		Notes:     "",
		CreatedAt: 0,
		Rate:      0.0,
		StoreID:   "",
		Category:  "",
		Version:   0,
		Visible:   false,
		Revision:  0,
		Timezone:  "",
		Status:    AccrualDraftStatusPlanned,
	}
}

// AccrualDraftRule is a rule a accrual draft must pass. Check returns its problems, or none.
type AccrualDraftRule interface {
	Check(item *AccrualDraft) []string
}

type AccrualDraftRequiredStoreIDRule struct {
	Message string
}

var _ AccrualDraftRule = (*AccrualDraftRequiredStoreIDRule)(nil)

func (a *AccrualDraftRequiredStoreIDRule) Check(item *AccrualDraft) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualDraftRequiredNotesRule struct {
	Message string
}

var _ AccrualDraftRule = (*AccrualDraftRequiredNotesRule)(nil)

func (a *AccrualDraftRequiredNotesRule) Check(item *AccrualDraft) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualDraftVisibleGuardRule struct {
	Limit int
}

var _ AccrualDraftRule = (*AccrualDraftVisibleGuardRule)(nil)

func (a *AccrualDraftVisibleGuardRule) Check(item *AccrualDraft) []string {
	if item.Visible && item.CreatedAt > a.Limit {
		return []string{fmt.Sprintf("created at %v exceeds %v while visible", item.CreatedAt, a.Limit)}
	}
	return []string{}
}

type AccrualDraftLabelLengthRule struct {
	MaxLength int
}

var _ AccrualDraftRule = (*AccrualDraftLabelLengthRule)(nil)

func (a *AccrualDraftLabelLengthRule) Check(item *AccrualDraft) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AccrualDraftValidator runs every rule of a accrual draft.
type AccrualDraftValidator struct {
	Rules []AccrualDraftRule
}

func (a *AccrualDraftValidator) Validate(item *AccrualDraft) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AccrualDraftValidator) RequireValid(item *AccrualDraft) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualDraftValidator) ValidateAll(items []*AccrualDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualDraftValidator() *AccrualDraftValidator {
	return &AccrualDraftValidator{
		Rules: []AccrualDraftRule{
			&AccrualDraftRequiredStoreIDRule{Message: "accrual draft needs a value"},
			&AccrualDraftRequiredNotesRule{Message: "accrual draft needs this field"},
			&AccrualDraftVisibleGuardRule{Limit: 64},
			&AccrualDraftLabelLengthRule{MaxLength: 1000},
		},
	}
}

// AccrualDraftStore keeps accrual drafts by code.
type AccrualDraftStore interface {
	Find(code string) (*AccrualDraft, bool)
	Save(item *AccrualDraft)
	Remove(code string) bool
	List() []*AccrualDraft
}

// MemoryAccrualDraftStore keeps records in memory, in the order they were first saved.
type MemoryAccrualDraftStore struct {
	Items map[string]*AccrualDraft
	Order []string
}

var _ AccrualDraftStore = (*MemoryAccrualDraftStore)(nil)

func (m *MemoryAccrualDraftStore) Find(code string) (*AccrualDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualDraftStore) Save(item *AccrualDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualDraftStore) Remove(code string) bool {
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

func (m *MemoryAccrualDraftStore) List() []*AccrualDraft {
	out := []*AccrualDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualDraftStore() AccrualDraftStore {
	return &MemoryAccrualDraftStore{Items: map[string]*AccrualDraft{}, Order: []string{}}
}

// CachedAccrualDraftStore serves reads from a short-lived cache in front of another store.
type CachedAccrualDraftStore struct {
	Inner  AccrualDraftStore
	Cache  *cache.TTLCache[*AccrualDraft]
	Hits   int
	Misses int
}

var _ AccrualDraftStore = (*CachedAccrualDraftStore)(nil)

func (c *CachedAccrualDraftStore) Find(code string) (*AccrualDraft, bool) {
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

func (c *CachedAccrualDraftStore) Save(item *AccrualDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualDraftStore) List() []*AccrualDraft {
	return c.Inner.List()
}

func NewCachedAccrualDraftStore(inner AccrualDraftStore, ttl int, clockValue clock.Clock) AccrualDraftStore {
	return &CachedAccrualDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualDraft](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualDraftQuery selects accrual drafts. Empty fields match all.
type AccrualDraftQuery struct {
	Category     string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (a *AccrualDraftQuery) Matches(item *AccrualDraft) bool {
	if a.Category != "" && text.Normalize(item.Category) != text.Normalize(a.Category) {
		return false
	}
	if item.CreatedAt < a.MinCreatedAt {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualDraftQuery) Apply(items []*AccrualDraft) []*AccrualDraft {
	matched := collections.Filter(items, func(candidate *AccrualDraft) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualDrafts(store AccrualDraftStore, query *AccrualDraftQuery) []*AccrualDraft {
	return query.Apply(store.List())
}

// AccrualDraftAdjuster is one step of the accrual draft calculation.
type AccrualDraftAdjuster interface {
	Describe() string
	Adjust(item *AccrualDraft, value float64) float64
}

type MinimumAccrualDraftAdjuster struct {
	Minimum float64
}

var _ AccrualDraftAdjuster = (*MinimumAccrualDraftAdjuster)(nil)

func (m *MinimumAccrualDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAccrualDraftAdjuster) Adjust(item *AccrualDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CategoryAccrualDraftAdjuster struct {
	Factors map[string]float64
}

var _ AccrualDraftAdjuster = (*CategoryAccrualDraftAdjuster)(nil)

func (c *CategoryAccrualDraftAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryAccrualDraftAdjuster) Adjust(item *AccrualDraft, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedAccrualDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AccrualDraftAdjuster = (*FlaggedAccrualDraftAdjuster)(nil)

func (f *FlaggedAccrualDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAccrualDraftAdjuster) Adjust(item *AccrualDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredAccrualDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AccrualDraftAdjuster = (*TieredAccrualDraftAdjuster)(nil)

func (tada *TieredAccrualDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tada.Bounds))
}

func (tada *TieredAccrualDraftAdjuster) Adjust(item *AccrualDraft, value float64) float64 {
	for index := range len(tada.Bounds) {
		if value <= tada.Bounds[index] && index < len(tada.Rates) {
			return value * tada.Rates[index]
		}
	}
	return value
}

type AccrualDraftRateOffsetAdjuster struct {
	Weight float64
}

var _ AccrualDraftAdjuster = (*AccrualDraftRateOffsetAdjuster)(nil)

func (a *AccrualDraftRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", a.Weight)
}

func (a *AccrualDraftRateOffsetAdjuster) Adjust(item *AccrualDraft, value float64) float64 {
	return value + item.Rate*a.Weight
}

type CapAccrualDraftAdjuster struct {
	Cap float64
}

var _ AccrualDraftAdjuster = (*CapAccrualDraftAdjuster)(nil)

func (c *CapAccrualDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAccrualDraftAdjuster) Adjust(item *AccrualDraft, value float64) float64 {
	return min(value, c.Cap)
}

// AccrualDraftEngine runs the accrual draft steps in order and keeps a trace of each.
type AccrualDraftEngine struct {
	Steps   []AccrualDraftAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualDraftEngine) Evaluate(item *AccrualDraft) float64 {
	current := item.ProjectedVolume()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AccrualDraftEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualDraftEngine) EvaluateAll(items []*AccrualDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAccrualDraftEngine(flagsValue *flags.Registry) *AccrualDraftEngine {
	return &AccrualDraftEngine{
		Steps: []AccrualDraftAdjuster{
			&MinimumAccrualDraftAdjuster{Minimum: 26.2},
			&CategoryAccrualDraftAdjuster{Factors: map[string]float64{"south": 1.2, "east": 1.0, "north": 1.12}},
			&FlaggedAccrualDraftAdjuster{Flags: flagsValue, Flag: "accrual-draft-strict", Percent: -4.0},
			&TieredAccrualDraftAdjuster{Bounds: []float64{5556.0, 5871.0}, Rates: []float64{0.94, 1.19}},
			&AccrualDraftRateOffsetAdjuster{Weight: 0.78},
			&CapAccrualDraftAdjuster{Cap: 42276.0},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 57729.1,
	}
}

// AccrualDraftReport totals of accrual drafts by category.
type AccrualDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualDraftReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAccrualDraftReport(title string, items []*AccrualDraft, clockValue clock.Clock) *AccrualDraftReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &AccrualDraftReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// AccrualDraftDesk moves accrual drafts through their life cycle and keeps a journal of what it did.
type AccrualDraftDesk struct {
	Store     AccrualDraftStore
	Validator *AccrualDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AccrualDraftEngine
}

func (a *AccrualDraftDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AccrualDraftDesk) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual draft %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AccrualDraftStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (a *AccrualDraftDesk) Finish(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual draft %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AccrualDraftStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (a *AccrualDraftDesk) Quote(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("accrual draft %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AccrualDraftDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAccrualDraftDesk(store AccrualDraftStore, clockValue clock.Clock, flagsValue *flags.Registry) *AccrualDraftDesk {
	return &AccrualDraftDesk{
		Store:     store,
		Validator: DefaultAccrualDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAccrualDraftEngine(flagsValue),
	}
}

func AccrualDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// NormalizeAccrualDraftCode puts a accrual draft code in its canonical AD- form.
func NormalizeAccrualDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AD-") {
		return clean
	}
	return fmt.Sprintf("AD-%v", strings.ReplaceAll(clean, " ", "-"))
}

// AccrualDraftBudgetFit counts how many amounts fit in a budget of 38967.0, in order.
func AccrualDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 38967.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
