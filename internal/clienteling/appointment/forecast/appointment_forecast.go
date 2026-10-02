// Package forecast holds the appointment forecast records of clienteling's appointment work, and the rules,
// stores, and calculations around them.
package forecast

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

// AppointmentForecastStatus where a appointment forecast is in its life cycle.
type AppointmentForecastStatus string

const (
	AppointmentForecastStatusRequested AppointmentForecastStatus = "requested"
	AppointmentForecastStatusGranted   AppointmentForecastStatus = "granted"
	AppointmentForecastStatusRevoked   AppointmentForecastStatus = "revoked"
	AppointmentForecastStatusExpired   AppointmentForecastStatus = "expired"
)

// AppointmentForecast is a appointment forecast as the appointment team keeps it.
type AppointmentForecast struct {
	Code         string
	Label        string
	Margin       float64
	Priority     int
	ShelfCode    string
	ReorderPoint int
	Minimum      float64
	Status       AppointmentForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentForecast) IsTerminal() bool {
	switch a.Status {
	case AppointmentForecastStatusExpired:
		return true
	}
	return false
}

func (a *AppointmentForecast) CanMoveTo(next AppointmentForecastStatus) bool {
	switch a.Status {
	case AppointmentForecastStatusRequested:
		switch next {
		case AppointmentForecastStatusExpired:
			return true
		}
		return false
	case AppointmentForecastStatusGranted:
		switch next {
		case AppointmentForecastStatusRevoked:
			return true
		}
		return false
	case AppointmentForecastStatusRevoked:
		switch next {
		case AppointmentForecastStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (a *AppointmentForecast) MoveTo(next AppointmentForecastStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment forecast %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AppointmentForecast) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "appointment forecast", a.Code)
}

func (a *AppointmentForecast) EffectiveExposure() float64 {
	return math.Round((float64(a.ReorderPoint)-float64(a.Priority))*100) / 100
}

func (a *AppointmentForecast) Copy() *AppointmentForecast {
	return &AppointmentForecast{
		Code:         a.Code,
		Label:        a.Label,
		Margin:       a.Margin,
		Priority:     a.Priority,
		ShelfCode:    a.ShelfCode,
		ReorderPoint: a.ReorderPoint,
		Minimum:      a.Minimum,
		Status:       a.Status,
	}
}

func (a *AppointmentForecast) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAppointmentForecast starts a appointment forecast in status requested.
func NewAppointmentForecast(code string, label string) *AppointmentForecast {
	return &AppointmentForecast{
		Code:         code,
		Label:        label,
		Margin:       0.0,
		Priority:     0,
		ShelfCode:    "",
		ReorderPoint: 0,
		Minimum:      0.0,
		Status:       AppointmentForecastStatusRequested,
	}
}

// AppointmentForecastRule is a rule a appointment forecast must pass. Check returns its problems, or none.
type AppointmentForecastRule interface {
	Check(item *AppointmentForecast) []string
}

type AppointmentForecastMarginRangeRule struct {
	Min float64
	Max float64
}

var _ AppointmentForecastRule = (*AppointmentForecastMarginRangeRule)(nil)

func (a *AppointmentForecastMarginRangeRule) Check(item *AppointmentForecast) []string {
	value := item.Margin
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, a.Max))
	}
	return problems
}

type AppointmentForecastAllowedLabelRule struct {
	Allowed []string
}

var _ AppointmentForecastRule = (*AppointmentForecastAllowedLabelRule)(nil)

func (a *AppointmentForecastAllowedLabelRule) Check(item *AppointmentForecast) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is expired", item.Label)}
	}
	return []string{}
}

type AppointmentForecastRequiredCodeRule struct {
	Message string
}

var _ AppointmentForecastRule = (*AppointmentForecastRequiredCodeRule)(nil)

func (a *AppointmentForecastRequiredCodeRule) Check(item *AppointmentForecast) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AppointmentForecastValidator runs every rule of a appointment forecast.
type AppointmentForecastValidator struct {
	Rules []AppointmentForecastRule
}

func (a *AppointmentForecastValidator) Validate(item *AppointmentForecast) []string {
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

func (a *AppointmentForecastValidator) RequireValid(item *AppointmentForecast) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentForecastValidator) ValidateAll(items []*AppointmentForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentForecastValidator() *AppointmentForecastValidator {
	return &AppointmentForecastValidator{
		Rules: []AppointmentForecastRule{
			&AppointmentForecastMarginRangeRule{Min: 9.1, Max: 4567.0},
			&AppointmentForecastAllowedLabelRule{Allowed: []string{"pending", "manual"}},
			&AppointmentForecastRequiredCodeRule{Message: "appointment forecast needs an entry"},
		},
	}
}

// AppointmentForecastStore keeps appointment forecasts by code.
type AppointmentForecastStore interface {
	Find(code string) (*AppointmentForecast, bool)
	Save(item *AppointmentForecast)
	Remove(code string) bool
	List() []*AppointmentForecast
}

// MemoryAppointmentForecastStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentForecastStore struct {
	Items map[string]*AppointmentForecast
	Order []string
}

var _ AppointmentForecastStore = (*MemoryAppointmentForecastStore)(nil)

func (m *MemoryAppointmentForecastStore) Find(code string) (*AppointmentForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentForecastStore) Save(item *AppointmentForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentForecastStore) Remove(code string) bool {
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

func (m *MemoryAppointmentForecastStore) List() []*AppointmentForecast {
	out := []*AppointmentForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentForecastStore() AppointmentForecastStore {
	return &MemoryAppointmentForecastStore{Items: map[string]*AppointmentForecast{}, Order: []string{}}
}

// CachedAppointmentForecastStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentForecastStore struct {
	Inner  AppointmentForecastStore
	Cache  *cache.TTLCache[*AppointmentForecast]
	Hits   int
	Misses int
}

var _ AppointmentForecastStore = (*CachedAppointmentForecastStore)(nil)

func (c *CachedAppointmentForecastStore) Find(code string) (*AppointmentForecast, bool) {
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

func (c *CachedAppointmentForecastStore) Save(item *AppointmentForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentForecastStore) List() []*AppointmentForecast {
	return c.Inner.List()
}

func NewCachedAppointmentForecastStore(inner AppointmentForecastStore, ttl int, clockValue clock.Clock) AppointmentForecastStore {
	return &CachedAppointmentForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentForecast](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentForecastQuery selects appointment forecasts. Empty fields match all.
type AppointmentForecastQuery struct {
	Label       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (a *AppointmentForecastQuery) Matches(item *AppointmentForecast) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.Priority < a.MinPriority {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentForecastQuery) Apply(items []*AppointmentForecast) []*AppointmentForecast {
	matched := collections.Filter(items, func(candidate *AppointmentForecast) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentForecasts(store AppointmentForecastStore, query *AppointmentForecastQuery) []*AppointmentForecast {
	return query.Apply(store.List())
}

// AppointmentForecastReport totals of appointment forecasts by label.
type AppointmentForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentForecastReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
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

func BuildAppointmentForecastReport(title string, items []*AppointmentForecast, clockValue clock.Clock) *AppointmentForecastReport {
	groups := collections.GroupBy(items, func(entry *AppointmentForecast) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AppointmentForecast) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &AppointmentForecastReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AppointmentForecastCoordinator moves appointment forecasts through their life cycle and keeps a journal of
// what it did.
type AppointmentForecastCoordinator struct {
	Store     AppointmentForecastStore
	Validator *AppointmentForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AppointmentForecastCoordinator) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AppointmentForecastCoordinator) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment forecast %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AppointmentForecastStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (a *AppointmentForecastCoordinator) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment forecast %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AppointmentForecastStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (a *AppointmentForecastCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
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

func NewAppointmentForecastCoordinator(store AppointmentForecastStore, clockValue clock.Clock) *AppointmentForecastCoordinator {
	return &AppointmentForecastCoordinator{
		Store:     store,
		Validator: DefaultAppointmentForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// AppointmentForecastBudgetFit counts how many amounts fit in a budget of 38015.0, in order.
func AppointmentForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 38015.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeAppointmentForecast runs the default retry policy against a probe that succeeds late.
func ProbeAppointmentForecast() int {
	policy := retry.DefaultPolicy("appointment-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func AppointmentForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.45
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
