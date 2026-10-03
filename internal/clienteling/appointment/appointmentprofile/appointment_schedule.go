package appointmentprofile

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AppointmentScheduleStatus where a appointment schedule is in its life cycle.
type AppointmentScheduleStatus string

const (
	AppointmentScheduleStatusNew     AppointmentScheduleStatus = "new"
	AppointmentScheduleStatusQueued  AppointmentScheduleStatus = "queued"
	AppointmentScheduleStatusRunning AppointmentScheduleStatus = "running"
	AppointmentScheduleStatusDone    AppointmentScheduleStatus = "done"
	AppointmentScheduleStatusFailed  AppointmentScheduleStatus = "failed"
)

// AppointmentSchedule is a appointment schedule. Its code is unique within a tenant.
type AppointmentSchedule struct {
	Code      string
	Name      string
	Rate      float64
	Brand     string
	UpdatedAt int
	Notes     string
	Capacity  int
	PromoCode string
	Status    AppointmentScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentSchedule) IsTerminal() bool {
	switch a.Status {
	case AppointmentScheduleStatusFailed:
		return true
	}
	return false
}

func (a *AppointmentSchedule) CanMoveTo(next AppointmentScheduleStatus) bool {
	switch a.Status {
	case AppointmentScheduleStatusNew:
		switch next {
		case AppointmentScheduleStatusRunning, AppointmentScheduleStatusDone:
			return true
		}
		return false
	case AppointmentScheduleStatusQueued:
		switch next {
		case AppointmentScheduleStatusFailed:
			return true
		}
		return false
	case AppointmentScheduleStatusRunning:
		return next == AppointmentScheduleStatusFailed
	case AppointmentScheduleStatusDone:
		switch next {
		case AppointmentScheduleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (a *AppointmentSchedule) MoveTo(next AppointmentScheduleStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment schedule %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (a *AppointmentSchedule) Label() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Name)
}

func (a *AppointmentSchedule) AdjustedValue() float64 {
	return math.Round((float64(a.UpdatedAt)+a.Rate)*100) / 100
}

func (a *AppointmentSchedule) Copy() *AppointmentSchedule {
	return &AppointmentSchedule{
		Code:      a.Code,
		Name:      a.Name,
		Rate:      a.Rate,
		Brand:     a.Brand,
		UpdatedAt: a.UpdatedAt,
		Notes:     a.Notes,
		Capacity:  a.Capacity,
		PromoCode: a.PromoCode,
		Status:    a.Status,
	}
}

func (a *AppointmentSchedule) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAppointmentSchedule starts a appointment schedule in status new.
func NewAppointmentSchedule(code string, name string) *AppointmentSchedule {
	return &AppointmentSchedule{
		Code:      code,
		Name:      name,
		Rate:      0.0,
		Brand:     "",
		UpdatedAt: 0,
		Notes:     "",
		Capacity:  0,
		PromoCode: "",
		Status:    AppointmentScheduleStatusNew,
	}
}

// AppointmentScheduleRule is a rule a appointment schedule must pass. Check returns its problems, or none.
type AppointmentScheduleRule interface {
	Check(item *AppointmentSchedule) []string
}

type AppointmentScheduleCodePrefixRule struct {
	Prefix string
}

var _ AppointmentScheduleRule = (*AppointmentScheduleCodePrefixRule)(nil)

func (a *AppointmentScheduleCodePrefixRule) Check(item *AppointmentSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AppointmentScheduleRequiredNotesRule struct {
	Message string
}

var _ AppointmentScheduleRule = (*AppointmentScheduleRequiredNotesRule)(nil)

func (a *AppointmentScheduleRequiredNotesRule) Check(item *AppointmentSchedule) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentScheduleNotesLengthRule struct {
	MaxLength int
}

var _ AppointmentScheduleRule = (*AppointmentScheduleNotesLengthRule)(nil)

func (a *AppointmentScheduleNotesLengthRule) Check(item *AppointmentSchedule) []string {
	size := len(item.Notes)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentScheduleNameLengthRule struct {
	MaxLength int
}

var _ AppointmentScheduleRule = (*AppointmentScheduleNameLengthRule)(nil)

func (a *AppointmentScheduleNameLengthRule) Check(item *AppointmentSchedule) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AppointmentScheduleValidator runs every rule of a appointment schedule.
type AppointmentScheduleValidator struct {
	Rules []AppointmentScheduleRule
}

func (a *AppointmentScheduleValidator) Validate(item *AppointmentSchedule) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AppointmentScheduleValidator) RequireValid(item *AppointmentSchedule) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentScheduleValidator) ValidateAll(items []*AppointmentSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentScheduleValidator() *AppointmentScheduleValidator {
	return &AppointmentScheduleValidator{
		Rules: []AppointmentScheduleRule{
			&AppointmentScheduleCodePrefixRule{Prefix: "ACM"},
			&AppointmentScheduleRequiredNotesRule{Message: "appointment schedule needs a value"},
			&AppointmentScheduleNotesLengthRule{MaxLength: 80},
			&AppointmentScheduleNameLengthRule{MaxLength: 64},
		},
	}
}

// AppointmentScheduleStore keeps appointment schedules by code.
type AppointmentScheduleStore interface {
	Find(code string) (*AppointmentSchedule, bool)
	Save(item *AppointmentSchedule)
	Remove(code string) bool
	List() []*AppointmentSchedule
}

// MemoryAppointmentScheduleStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentScheduleStore struct {
	Items map[string]*AppointmentSchedule
	Order []string
}

var _ AppointmentScheduleStore = (*MemoryAppointmentScheduleStore)(nil)

func (m *MemoryAppointmentScheduleStore) Find(code string) (*AppointmentSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentScheduleStore) Save(item *AppointmentSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentScheduleStore) Remove(code string) bool {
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

func (m *MemoryAppointmentScheduleStore) List() []*AppointmentSchedule {
	out := []*AppointmentSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentScheduleStore() AppointmentScheduleStore {
	return &MemoryAppointmentScheduleStore{Items: map[string]*AppointmentSchedule{}, Order: []string{}}
}

// CachedAppointmentScheduleStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentScheduleStore struct {
	Inner  AppointmentScheduleStore
	Cache  *cache.TTLCache[*AppointmentSchedule]
	Hits   int
	Misses int
}

var _ AppointmentScheduleStore = (*CachedAppointmentScheduleStore)(nil)

func (c *CachedAppointmentScheduleStore) Find(code string) (*AppointmentSchedule, bool) {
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

func (c *CachedAppointmentScheduleStore) Save(item *AppointmentSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentScheduleStore) List() []*AppointmentSchedule {
	return c.Inner.List()
}

func NewCachedAppointmentScheduleStore(inner AppointmentScheduleStore, ttl int, clockValue clock.Clock) AppointmentScheduleStore {
	return &CachedAppointmentScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentSchedule](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentScheduleQuery selects appointment schedules. Empty fields match all.
type AppointmentScheduleQuery struct {
	Name     string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (a *AppointmentScheduleQuery) Matches(item *AppointmentSchedule) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
		return false
	}
	if item.Rate < a.MinRate {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentScheduleQuery) Apply(items []*AppointmentSchedule) []*AppointmentSchedule {
	matched := collections.Filter(items, func(candidate *AppointmentSchedule) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentSchedules(store AppointmentScheduleStore, query *AppointmentScheduleQuery) []*AppointmentSchedule {
	return query.Apply(store.List())
}

// AppointmentScheduleFactor is one step of the appointment schedule calculation.
type AppointmentScheduleFactor interface {
	Describe() string
	Adjust(item *AppointmentSchedule, value float64) float64
}

type CapAppointmentScheduleAdjuster struct {
	Cap float64
}

var _ AppointmentScheduleFactor = (*CapAppointmentScheduleAdjuster)(nil)

func (c *CapAppointmentScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAppointmentScheduleAdjuster) Adjust(item *AppointmentSchedule, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingAppointmentScheduleAdjuster struct {
	Step float64
}

var _ AppointmentScheduleFactor = (*RoundingAppointmentScheduleAdjuster)(nil)

func (r *RoundingAppointmentScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAppointmentScheduleAdjuster) Adjust(item *AppointmentSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumAppointmentScheduleAdjuster struct {
	Minimum float64
}

var _ AppointmentScheduleFactor = (*MinimumAppointmentScheduleAdjuster)(nil)

func (m *MinimumAppointmentScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAppointmentScheduleAdjuster) Adjust(item *AppointmentSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredAppointmentScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AppointmentScheduleFactor = (*TieredAppointmentScheduleAdjuster)(nil)

func (tasa *TieredAppointmentScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tasa.Bounds))
}

func (tasa *TieredAppointmentScheduleAdjuster) Adjust(item *AppointmentSchedule, value float64) float64 {
	for index := range len(tasa.Bounds) {
		if value <= tasa.Bounds[index] && index < len(tasa.Rates) {
			return value * tasa.Rates[index]
		}
	}
	return value
}

type AppointmentScheduleRateOffsetAdjuster struct {
	Weight float64
}

var _ AppointmentScheduleFactor = (*AppointmentScheduleRateOffsetAdjuster)(nil)

func (a *AppointmentScheduleRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", a.Weight)
}

func (a *AppointmentScheduleRateOffsetAdjuster) Adjust(item *AppointmentSchedule, value float64) float64 {
	return value + item.Rate*a.Weight
}

// AppointmentScheduleEngine runs the appointment schedule steps in order and keeps a trace of each.
type AppointmentScheduleEngine struct {
	Steps   []AppointmentScheduleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentScheduleEngine) Run(item *AppointmentSchedule) float64 {
	current := item.AdjustedValue()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AppointmentScheduleEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentScheduleEngine) EvaluateAll(items []*AppointmentSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAppointmentScheduleEngine() *AppointmentScheduleEngine {
	return &AppointmentScheduleEngine{
		Steps: []AppointmentScheduleFactor{
			&CapAppointmentScheduleAdjuster{Cap: 35792.0},
			&RoundingAppointmentScheduleAdjuster{Step: 0.25},
			&MinimumAppointmentScheduleAdjuster{Minimum: 11.8},
			&TieredAppointmentScheduleAdjuster{
				Bounds: []float64{5102.0, 5192.0, 7927.0, 9299.0},
				Rates:  []float64{0.88, 1.01, 1.18, 1.17},
			},
			&AppointmentScheduleRateOffsetAdjuster{Weight: 0.15},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 9367.6,
	}
}

// AppointmentScheduleReport totals of appointment schedules by name.
type AppointmentScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentScheduleReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"name", "count", "total", "share"})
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

func BuildAppointmentScheduleReport(title string, items []*AppointmentSchedule, clockValue clock.Clock) *AppointmentScheduleReport {
	groups := collections.GroupBy(items, func(entry *AppointmentSchedule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AppointmentSchedule) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &AppointmentScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AppointmentScheduleService moves appointment schedules through their life cycle and keeps a journal of what
// it did.
type AppointmentScheduleService struct {
	Store     AppointmentScheduleStore
	Validator *AppointmentScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AppointmentScheduleEngine
}

func (a *AppointmentScheduleService) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AppointmentScheduleService) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment schedule %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AppointmentScheduleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (a *AppointmentScheduleService) Finish(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment schedule %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AppointmentScheduleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (a *AppointmentScheduleService) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("appointment schedule %v not found", code)
	}
	result := a.Engine.Run(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AppointmentScheduleService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewAppointmentScheduleService(store AppointmentScheduleStore, clockValue clock.Clock) *AppointmentScheduleService {
	return &AppointmentScheduleService{
		Store:     store,
		Validator: DefaultAppointmentScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAppointmentScheduleEngine(),
	}
}

func AppointmentScheduleBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergeAppointmentScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
