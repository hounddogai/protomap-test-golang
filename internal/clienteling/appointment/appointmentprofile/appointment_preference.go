package appointmentprofile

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AppointmentPreferenceStatus where a appointment preference is in its life cycle.
type AppointmentPreferenceStatus string

const (
	AppointmentPreferenceStatusIdle     AppointmentPreferenceStatus = "idle"
	AppointmentPreferenceStatusWarming  AppointmentPreferenceStatus = "warming"
	AppointmentPreferenceStatusReady    AppointmentPreferenceStatus = "ready"
	AppointmentPreferenceStatusDraining AppointmentPreferenceStatus = "draining"
	AppointmentPreferenceStatusStopped  AppointmentPreferenceStatus = "stopped"
)

// AppointmentPreference is one appointment preference, with what the planners need to act on it.
type AppointmentPreference struct {
	Code         string
	Name         string
	Discount     float64
	Budget       float64
	ContactEmail string
	Status       AppointmentPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentPreference) IsTerminal() bool {
	switch a.Status {
	case AppointmentPreferenceStatusStopped:
		return true
	}
	return false
}

func (a *AppointmentPreference) CanMoveTo(next AppointmentPreferenceStatus) bool {
	switch a.Status {
	case AppointmentPreferenceStatusIdle:
		switch next {
		case AppointmentPreferenceStatusWarming, AppointmentPreferenceStatusReady:
			return true
		}
		return false
	case AppointmentPreferenceStatusWarming:
		return next == AppointmentPreferenceStatusReady || next == AppointmentPreferenceStatusStopped
	case AppointmentPreferenceStatusReady:
		return next == AppointmentPreferenceStatusStopped
	case AppointmentPreferenceStatusDraining:
		switch next {
		case AppointmentPreferenceStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (a *AppointmentPreference) MoveTo(next AppointmentPreferenceStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment preference %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AppointmentPreference) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Name)
}

func (a *AppointmentPreference) EffectiveVolume() float64 {
	return math.Round((a.Discount-a.Budget)*100) / 100
}

func (a *AppointmentPreference) Copy() *AppointmentPreference {
	return &AppointmentPreference{
		Code:         a.Code,
		Name:         a.Name,
		Discount:     a.Discount,
		Budget:       a.Budget,
		ContactEmail: a.ContactEmail,
		Status:       a.Status,
	}
}

func (a *AppointmentPreference) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAppointmentPreference starts a appointment preference in status idle.
func NewAppointmentPreference(code string, name string) *AppointmentPreference {
	return &AppointmentPreference{
		Code:         code,
		Name:         name,
		Discount:     0.0,
		Budget:       0.0,
		ContactEmail: "",
		Status:       AppointmentPreferenceStatusIdle,
	}
}

// AppointmentPreferenceRule is a rule a appointment preference must pass. Check returns its problems, or
// none.
type AppointmentPreferenceRule interface {
	Check(item *AppointmentPreference) []string
}

type AppointmentPreferenceRequiredContactEmailRule struct {
	Message string
}

var _ AppointmentPreferenceRule = (*AppointmentPreferenceRequiredContactEmailRule)(nil)

func (a *AppointmentPreferenceRequiredContactEmailRule) Check(item *AppointmentPreference) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentPreferenceAllowedCodeRule struct {
	Allowed []string
}

var _ AppointmentPreferenceRule = (*AppointmentPreferenceAllowedCodeRule)(nil)

func (a *AppointmentPreferenceAllowedCodeRule) Check(item *AppointmentPreference) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is above maximum", item.Code)}
	}
	return []string{}
}

type AppointmentPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ AppointmentPreferenceRule = (*AppointmentPreferenceCodeLengthRule)(nil)

func (a *AppointmentPreferenceCodeLengthRule) Check(item *AppointmentPreference) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AppointmentPreferenceValidator runs every rule of a appointment preference.
type AppointmentPreferenceValidator struct {
	Rules []AppointmentPreferenceRule
}

func (a *AppointmentPreferenceValidator) Validate(item *AppointmentPreference) []string {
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

func (a *AppointmentPreferenceValidator) RequireValid(item *AppointmentPreference) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentPreferenceValidator) ValidateAll(items []*AppointmentPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentPreferenceValidator() *AppointmentPreferenceValidator {
	return &AppointmentPreferenceValidator{
		Rules: []AppointmentPreferenceRule{
			&AppointmentPreferenceRequiredContactEmailRule{Message: "appointment preference needs an entry"},
			&AppointmentPreferenceAllowedCodeRule{Allowed: []string{"legacy", "weighted"}},
			&AppointmentPreferenceCodeLengthRule{MaxLength: 32},
		},
	}
}

// AppointmentPreferenceStore keeps appointment preferences by code.
type AppointmentPreferenceStore interface {
	Find(code string) (*AppointmentPreference, bool)
	Save(item *AppointmentPreference)
	Remove(code string) bool
	List() []*AppointmentPreference
}

// MemoryAppointmentPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentPreferenceStore struct {
	Items map[string]*AppointmentPreference
	Order []string
}

var _ AppointmentPreferenceStore = (*MemoryAppointmentPreferenceStore)(nil)

func (m *MemoryAppointmentPreferenceStore) Find(code string) (*AppointmentPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentPreferenceStore) Save(item *AppointmentPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentPreferenceStore) Remove(code string) bool {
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

func (m *MemoryAppointmentPreferenceStore) List() []*AppointmentPreference {
	out := []*AppointmentPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentPreferenceStore() AppointmentPreferenceStore {
	return &MemoryAppointmentPreferenceStore{Items: map[string]*AppointmentPreference{}, Order: []string{}}
}

// CachedAppointmentPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentPreferenceStore struct {
	Inner  AppointmentPreferenceStore
	Cache  *cache.TTLCache[*AppointmentPreference]
	Hits   int
	Misses int
}

var _ AppointmentPreferenceStore = (*CachedAppointmentPreferenceStore)(nil)

func (c *CachedAppointmentPreferenceStore) Find(code string) (*AppointmentPreference, bool) {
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

func (c *CachedAppointmentPreferenceStore) Save(item *AppointmentPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentPreferenceStore) List() []*AppointmentPreference {
	return c.Inner.List()
}

func NewCachedAppointmentPreferenceStore(inner AppointmentPreferenceStore, ttl int, clockValue clock.Clock) AppointmentPreferenceStore {
	return &CachedAppointmentPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentPreference](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentPreferenceQuery selects appointment preferences. Empty fields match all.
type AppointmentPreferenceQuery struct {
	Name      string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (a *AppointmentPreferenceQuery) Matches(item *AppointmentPreference) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
		return false
	}
	if item.Budget < a.MinBudget {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentPreferenceQuery) Apply(items []*AppointmentPreference) []*AppointmentPreference {
	matched := collections.Filter(items, func(candidate *AppointmentPreference) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentPreferences(store AppointmentPreferenceStore, query *AppointmentPreferenceQuery) []*AppointmentPreference {
	return query.Apply(store.List())
}

// AppointmentPreferenceModifier is one step of the appointment preference calculation.
type AppointmentPreferenceModifier interface {
	Describe() string
	Adjust(item *AppointmentPreference, value float64) float64
}

type MinimumAppointmentPreferenceAdjuster struct {
	Minimum float64
}

var _ AppointmentPreferenceModifier = (*MinimumAppointmentPreferenceAdjuster)(nil)

func (m *MinimumAppointmentPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAppointmentPreferenceAdjuster) Adjust(item *AppointmentPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapAppointmentPreferenceAdjuster struct {
	Cap float64
}

var _ AppointmentPreferenceModifier = (*CapAppointmentPreferenceAdjuster)(nil)

func (c *CapAppointmentPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAppointmentPreferenceAdjuster) Adjust(item *AppointmentPreference, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedAppointmentPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AppointmentPreferenceModifier = (*FlaggedAppointmentPreferenceAdjuster)(nil)

func (f *FlaggedAppointmentPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAppointmentPreferenceAdjuster) Adjust(item *AppointmentPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AppointmentPreferenceEngine runs the appointment preference steps in order and keeps a trace of each.
type AppointmentPreferenceEngine struct {
	Steps   []AppointmentPreferenceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentPreferenceEngine) Price(item *AppointmentPreference) float64 {
	current := item.EffectiveVolume()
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

func (a *AppointmentPreferenceEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentPreferenceEngine) EvaluateAll(items []*AppointmentPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAppointmentPreferenceEngine(flagsValue *flags.Registry) *AppointmentPreferenceEngine {
	return &AppointmentPreferenceEngine{
		Steps: []AppointmentPreferenceModifier{
			&MinimumAppointmentPreferenceAdjuster{Minimum: 9.8},
			&CapAppointmentPreferenceAdjuster{Cap: 12765.0},
			&FlaggedAppointmentPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "appointment-preference-fallback",
				Percent: 3.3,
			},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 27198.4,
	}
}

// AppointmentPreferenceReport totals of appointment preferences by name.
type AppointmentPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentPreferenceReport) Render() string {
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

func BuildAppointmentPreferenceReport(title string, items []*AppointmentPreference, clockValue clock.Clock) *AppointmentPreferenceReport {
	groups := collections.GroupBy(items, func(entry *AppointmentPreference) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AppointmentPreference) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &AppointmentPreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func AppointmentPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// AppointmentPreferenceBudgetFit counts how many amounts fit in a budget of 90838.0, in order.
func AppointmentPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 90838.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyAppointmentPreference names the band a appointment preference score falls in.
func ClassifyAppointmentPreference(score float64) string {
	if score < 10.0 {
		return "ok"
	}
	if score < 58.2 {
		return "high"
	}
	return "critical"
}
