// Package budget holds the curbside budget records of omnichannel's curbside work, and the rules, stores, and
// calculations around them.
package budget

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

// CurbsideBudgetStatus where a curbside budget is in its life cycle.
type CurbsideBudgetStatus string

const (
	CurbsideBudgetStatusNew     CurbsideBudgetStatus = "new"
	CurbsideBudgetStatusQueued  CurbsideBudgetStatus = "queued"
	CurbsideBudgetStatusRunning CurbsideBudgetStatus = "running"
	CurbsideBudgetStatusDone    CurbsideBudgetStatus = "done"
	CurbsideBudgetStatusFailed  CurbsideBudgetStatus = "failed"
)

// CurbsideBudget is a curbside budget. Its code is unique within a tenant.
type CurbsideBudget struct {
	Code       string
	Name       string
	WindowDays int
	Label      string
	Approved   bool
	Retries    int
	StoreID    string
	Country    string
	Status     CurbsideBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideBudget) IsTerminal() bool {
	switch c.Status {
	case CurbsideBudgetStatusFailed:
		return true
	}
	return false
}

func (c *CurbsideBudget) CanMoveTo(next CurbsideBudgetStatus) bool {
	switch c.Status {
	case CurbsideBudgetStatusNew:
		return next == CurbsideBudgetStatusRunning || next == CurbsideBudgetStatusFailed
	case CurbsideBudgetStatusQueued:
		switch next {
		case CurbsideBudgetStatusDone:
			return true
		}
		return false
	case CurbsideBudgetStatusRunning:
		return next == CurbsideBudgetStatusDone
	case CurbsideBudgetStatusDone:
		return next == CurbsideBudgetStatusFailed
	}
	return false
}

func (c *CurbsideBudget) MoveTo(next CurbsideBudgetStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside budget %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CurbsideBudget) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Name)
}

func (c *CurbsideBudget) AdjustedVolume() float64 {
	return math.Round(float64(c.Retries)*float64(c.WindowDays)*100) / 100
}

func (c *CurbsideBudget) Copy() *CurbsideBudget {
	return &CurbsideBudget{
		Code:       c.Code,
		Name:       c.Name,
		WindowDays: c.WindowDays,
		Label:      c.Label,
		Approved:   c.Approved,
		Retries:    c.Retries,
		StoreID:    c.StoreID,
		Country:    c.Country,
		Status:     c.Status,
	}
}

func (c *CurbsideBudget) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewCurbsideBudget starts a curbside budget in status new.
func NewCurbsideBudget(code string, name string) *CurbsideBudget {
	return &CurbsideBudget{
		Code:       code,
		Name:       name,
		WindowDays: 0,
		Label:      "",
		Approved:   false,
		Retries:    0,
		StoreID:    "",
		Country:    "",
		Status:     CurbsideBudgetStatusNew,
	}
}

// CurbsideBudgetRule is a rule a curbside budget must pass. Check returns its problems, or none.
type CurbsideBudgetRule interface {
	Check(item *CurbsideBudget) []string
}

type CurbsideBudgetRequiredCodeRule struct {
	Message string
}

var _ CurbsideBudgetRule = (*CurbsideBudgetRequiredCodeRule)(nil)

func (c *CurbsideBudgetRequiredCodeRule) Check(item *CurbsideBudget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideBudgetLabelLengthRule struct {
	MaxLength int
}

var _ CurbsideBudgetRule = (*CurbsideBudgetLabelLengthRule)(nil)

func (c *CurbsideBudgetLabelLengthRule) Check(item *CurbsideBudget) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideBudgetNameLengthRule struct {
	MaxLength int
}

var _ CurbsideBudgetRule = (*CurbsideBudgetNameLengthRule)(nil)

func (c *CurbsideBudgetNameLengthRule) Check(item *CurbsideBudget) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CurbsideBudgetValidator runs every rule of a curbside budget.
type CurbsideBudgetValidator struct {
	Rules []CurbsideBudgetRule
}

func (c *CurbsideBudgetValidator) Validate(item *CurbsideBudget) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CurbsideBudgetValidator) RequireValid(item *CurbsideBudget) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideBudgetValidator) ValidateAll(items []*CurbsideBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideBudgetValidator() *CurbsideBudgetValidator {
	return &CurbsideBudgetValidator{
		Rules: []CurbsideBudgetRule{
			&CurbsideBudgetRequiredCodeRule{Message: "curbside budget needs this field"},
			&CurbsideBudgetLabelLengthRule{MaxLength: 64},
			&CurbsideBudgetNameLengthRule{MaxLength: 16},
		},
	}
}

// CurbsideBudgetStore keeps curbside budgets by code.
type CurbsideBudgetStore interface {
	Find(code string) (*CurbsideBudget, bool)
	Save(item *CurbsideBudget)
	Remove(code string) bool
	List() []*CurbsideBudget
}

// MemoryCurbsideBudgetStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideBudgetStore struct {
	Items map[string]*CurbsideBudget
	Order []string
}

var _ CurbsideBudgetStore = (*MemoryCurbsideBudgetStore)(nil)

func (m *MemoryCurbsideBudgetStore) Find(code string) (*CurbsideBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideBudgetStore) Save(item *CurbsideBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideBudgetStore) Remove(code string) bool {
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

func (m *MemoryCurbsideBudgetStore) List() []*CurbsideBudget {
	out := []*CurbsideBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideBudgetStore() CurbsideBudgetStore {
	return &MemoryCurbsideBudgetStore{Items: map[string]*CurbsideBudget{}, Order: []string{}}
}

// CachedCurbsideBudgetStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideBudgetStore struct {
	Inner  CurbsideBudgetStore
	Cache  *cache.TTLCache[*CurbsideBudget]
	Hits   int
	Misses int
}

var _ CurbsideBudgetStore = (*CachedCurbsideBudgetStore)(nil)

func (c *CachedCurbsideBudgetStore) Find(code string) (*CurbsideBudget, bool) {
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

func (c *CachedCurbsideBudgetStore) Save(item *CurbsideBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideBudgetStore) List() []*CurbsideBudget {
	return c.Inner.List()
}

func NewCachedCurbsideBudgetStore(inner CurbsideBudgetStore, ttl int, clockValue clock.Clock) CurbsideBudgetStore {
	return &CachedCurbsideBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideBudget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideBudgetQuery selects curbside budgets. Empty fields match all.
type CurbsideBudgetQuery struct {
	Country    string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (c *CurbsideBudgetQuery) Matches(item *CurbsideBudget) bool {
	if c.Country != "" && text.Normalize(item.Country) != text.Normalize(c.Country) {
		return false
	}
	if item.Retries < c.MinRetries {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideBudgetQuery) Apply(items []*CurbsideBudget) []*CurbsideBudget {
	matched := collections.Filter(items, func(candidate *CurbsideBudget) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideBudgets(store CurbsideBudgetStore, query *CurbsideBudgetQuery) []*CurbsideBudget {
	return query.Apply(store.List())
}

// CurbsideBudgetView how screens and exports show a curbside budget.
type CurbsideBudgetView struct {
	CodeText    string
	Name        string
	WindowDays  string
	LabelText   string
	Approved    string
	Retries     string
	StoreID     string
	Country     string
	StatusLabel string
}

func ToCurbsideBudgetView(item *CurbsideBudget) *CurbsideBudgetView {
	return &CurbsideBudgetView{
		CodeText:    item.Code,
		Name:        item.Name,
		WindowDays:  strconv.Itoa(item.WindowDays),
		LabelText:   item.Label,
		Approved:    fmt.Sprintf("%v", item.Approved),
		Retries:     strconv.Itoa(item.Retries),
		StoreID:     item.StoreID,
		Country:     item.Country,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideBudgetViews(items []*CurbsideBudget) []*CurbsideBudgetView {
	views := []*CurbsideBudgetView{}
	for _, item := range items {
		views = append(views, ToCurbsideBudgetView(item))
	}
	return views
}

func SumCurbsideBudgetView(view *CurbsideBudgetView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedRetries), nil
}

// CurbsideBudgetReport totals of curbside budgets by country.
type CurbsideBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CurbsideBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CurbsideBudgetReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCurbsideBudgetReport(title string, items []*CurbsideBudget, clockValue clock.Clock) *CurbsideBudgetReport {
	groups := collections.GroupBy(items, func(entry *CurbsideBudget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CurbsideBudget) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &CurbsideBudgetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CurbsideBudgetManager moves curbside budgets through their life cycle and keeps a journal of what it did.
type CurbsideBudgetManager struct {
	Store     CurbsideBudgetStore
	Validator *CurbsideBudgetValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CurbsideBudgetManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CurbsideBudgetManager) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside budget %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CurbsideBudgetStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CurbsideBudgetManager) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside budget %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CurbsideBudgetStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CurbsideBudgetManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCurbsideBudgetManager(store CurbsideBudgetStore, clockValue clock.Clock) *CurbsideBudgetManager {
	return &CurbsideBudgetManager{
		Store:     store,
		Validator: DefaultCurbsideBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyCurbsideBudget names the band a curbside budget score falls in.
func ClassifyCurbsideBudget(score float64) string {
	if score < 29.0 {
		return "minimal"
	}
	if score < 52.4 {
		return "medium"
	}
	if score < 56.6 {
		return "elevated"
	}
	return "critical"
}

// CurbsideBudgetBudgetFit counts how many amounts fit in a budget of 22036.0, in order.
func CurbsideBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 22036.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeCurbsideBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CurbsideBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.27
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
