// Package variance holds the appointment variance records of clienteling's appointment work, and the rules,
// stores, and calculations around them.
package variance

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AppointmentVarianceStatus where a appointment variance is in its life cycle.
type AppointmentVarianceStatus string

const (
	AppointmentVarianceStatusProposed  AppointmentVarianceStatus = "proposed"
	AppointmentVarianceStatusApproved  AppointmentVarianceStatus = "approved"
	AppointmentVarianceStatusRejected  AppointmentVarianceStatus = "rejected"
	AppointmentVarianceStatusWithdrawn AppointmentVarianceStatus = "withdrawn"
)

// AppointmentVariance is the record of a appointment variance and its current status.
type AppointmentVariance struct {
	Code            string
	Name            string
	Region          string
	LeadTimeDays    int
	Capacity        int
	DurationMinutes int
	CreatedAt       int
	Tags            []string
	Status          AppointmentVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentVariance) IsTerminal() bool {
	switch a.Status {
	case AppointmentVarianceStatusWithdrawn:
		return true
	}
	return false
}

func (a *AppointmentVariance) CanMoveTo(next AppointmentVarianceStatus) bool {
	switch a.Status {
	case AppointmentVarianceStatusProposed:
		return next == AppointmentVarianceStatusApproved || next == AppointmentVarianceStatusRejected
	case AppointmentVarianceStatusApproved:
		return next == AppointmentVarianceStatusRejected || next == AppointmentVarianceStatusWithdrawn
	case AppointmentVarianceStatusRejected:
		return next == AppointmentVarianceStatusWithdrawn
	}
	return false
}

func (a *AppointmentVariance) MoveTo(next AppointmentVarianceStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment variance %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.CreatedAt = int(time.Now().Unix())
	return nil
}

func (a *AppointmentVariance) Label() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Name)
}

func (a *AppointmentVariance) HasTag(tag string) bool {
	for _, candidate := range a.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (a *AppointmentVariance) NetLoad() float64 {
	return math.Round(float64(a.Capacity)*float64(a.CreatedAt)*100) / 100
}

func (a *AppointmentVariance) Copy() *AppointmentVariance {
	return &AppointmentVariance{
		Code:            a.Code,
		Name:            a.Name,
		Region:          a.Region,
		LeadTimeDays:    a.LeadTimeDays,
		Capacity:        a.Capacity,
		DurationMinutes: a.DurationMinutes,
		CreatedAt:       a.CreatedAt,
		Tags:            a.Tags,
		Status:          a.Status,
	}
}

func (a *AppointmentVariance) GroupKey() string {
	return text.Normalize(a.Region)
}

// NewAppointmentVariance starts a appointment variance in status proposed.
func NewAppointmentVariance(code string, name string) *AppointmentVariance {
	return &AppointmentVariance{
		Code:            code,
		Name:            name,
		Region:          "",
		LeadTimeDays:    0,
		Capacity:        0,
		DurationMinutes: 0,
		CreatedAt:       0,
		Tags:            []string{},
		Status:          AppointmentVarianceStatusProposed,
	}
}

// AppointmentVarianceRule is a rule a appointment variance must pass. Check returns its problems, or none.
type AppointmentVarianceRule interface {
	Check(item *AppointmentVariance) []string
}

type AppointmentVarianceLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ AppointmentVarianceRule = (*AppointmentVarianceLeadTimeDaysRangeRule)(nil)

func (a *AppointmentVarianceLeadTimeDaysRangeRule) Check(item *AppointmentVariance) []string {
	value := item.LeadTimeDays
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AppointmentVarianceRequiredNameRule struct {
	Message string
}

var _ AppointmentVarianceRule = (*AppointmentVarianceRequiredNameRule)(nil)

func (a *AppointmentVarianceRequiredNameRule) Check(item *AppointmentVariance) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentVarianceNameLengthRule struct {
	MaxLength int
}

var _ AppointmentVarianceRule = (*AppointmentVarianceNameLengthRule)(nil)

func (a *AppointmentVarianceNameLengthRule) Check(item *AppointmentVariance) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentVarianceRequiredRegionRule struct {
	Message string
}

var _ AppointmentVarianceRule = (*AppointmentVarianceRequiredRegionRule)(nil)

func (a *AppointmentVarianceRequiredRegionRule) Check(item *AppointmentVariance) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentVarianceDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ AppointmentVarianceRule = (*AppointmentVarianceDurationMinutesRangeRule)(nil)

func (a *AppointmentVarianceDurationMinutesRangeRule) Check(item *AppointmentVariance) []string {
	value := item.DurationMinutes
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AppointmentVarianceValidator runs every rule of a appointment variance.
type AppointmentVarianceValidator struct {
	Rules []AppointmentVarianceRule
}

func (a *AppointmentVarianceValidator) Validate(item *AppointmentVariance) []string {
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

func (a *AppointmentVarianceValidator) RequireValid(item *AppointmentVariance) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentVarianceValidator) ValidateAll(items []*AppointmentVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentVarianceValidator() *AppointmentVarianceValidator {
	return &AppointmentVarianceValidator{
		Rules: []AppointmentVarianceRule{
			&AppointmentVarianceLeadTimeDaysRangeRule{Min: 80, Max: 1000},
			&AppointmentVarianceRequiredNameRule{Message: "appointment variance needs a value"},
			&AppointmentVarianceNameLengthRule{MaxLength: 16},
			&AppointmentVarianceRequiredRegionRule{Message: "appointment variance needs a value"},
			&AppointmentVarianceDurationMinutesRangeRule{Min: 16, Max: 64},
		},
	}
}

// AppointmentVarianceStore keeps appointment variances by code.
type AppointmentVarianceStore interface {
	Find(code string) (*AppointmentVariance, bool)
	Save(item *AppointmentVariance)
	Remove(code string) bool
	List() []*AppointmentVariance
}

// MemoryAppointmentVarianceStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentVarianceStore struct {
	Items map[string]*AppointmentVariance
	Order []string
}

var _ AppointmentVarianceStore = (*MemoryAppointmentVarianceStore)(nil)

func (m *MemoryAppointmentVarianceStore) Find(code string) (*AppointmentVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentVarianceStore) Save(item *AppointmentVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentVarianceStore) Remove(code string) bool {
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

func (m *MemoryAppointmentVarianceStore) List() []*AppointmentVariance {
	out := []*AppointmentVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentVarianceStore() AppointmentVarianceStore {
	return &MemoryAppointmentVarianceStore{Items: map[string]*AppointmentVariance{}, Order: []string{}}
}

// CachedAppointmentVarianceStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentVarianceStore struct {
	Inner  AppointmentVarianceStore
	Cache  *cache.TTLCache[*AppointmentVariance]
	Hits   int
	Misses int
}

var _ AppointmentVarianceStore = (*CachedAppointmentVarianceStore)(nil)

func (c *CachedAppointmentVarianceStore) Find(code string) (*AppointmentVariance, bool) {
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

func (c *CachedAppointmentVarianceStore) Save(item *AppointmentVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentVarianceStore) List() []*AppointmentVariance {
	return c.Inner.List()
}

func NewCachedAppointmentVarianceStore(inner AppointmentVarianceStore, ttl int, clockValue clock.Clock) AppointmentVarianceStore {
	return &CachedAppointmentVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentVariance](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentVarianceQuery selects appointment variances. Empty fields match all.
type AppointmentVarianceQuery struct {
	Region       string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (a *AppointmentVarianceQuery) Matches(item *AppointmentVariance) bool {
	if a.Region != "" && text.Normalize(item.Region) != text.Normalize(a.Region) {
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

func (a *AppointmentVarianceQuery) Apply(items []*AppointmentVariance) []*AppointmentVariance {
	matched := collections.Filter(items, func(candidate *AppointmentVariance) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentVariances(store AppointmentVarianceStore, query *AppointmentVarianceQuery) []*AppointmentVariance {
	return query.Apply(store.List())
}

// AppointmentVarianceAdjuster is one step of the appointment variance calculation.
type AppointmentVarianceAdjuster interface {
	Describe() string
	Adjust(item *AppointmentVariance, value float64) float64
}

type CapAppointmentVarianceAdjuster struct {
	Cap float64
}

var _ AppointmentVarianceAdjuster = (*CapAppointmentVarianceAdjuster)(nil)

func (c *CapAppointmentVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAppointmentVarianceAdjuster) Adjust(item *AppointmentVariance, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedAppointmentVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AppointmentVarianceAdjuster = (*FlaggedAppointmentVarianceAdjuster)(nil)

func (f *FlaggedAppointmentVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAppointmentVarianceAdjuster) Adjust(item *AppointmentVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RegionAppointmentVarianceAdjuster struct {
	Factors map[string]float64
}

var _ AppointmentVarianceAdjuster = (*RegionAppointmentVarianceAdjuster)(nil)

func (r *RegionAppointmentVarianceAdjuster) Describe() string {
	return "by region"
}

func (r *RegionAppointmentVarianceAdjuster) Adjust(item *AppointmentVariance, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingAppointmentVarianceAdjuster struct {
	Step float64
}

var _ AppointmentVarianceAdjuster = (*RoundingAppointmentVarianceAdjuster)(nil)

func (r *RoundingAppointmentVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAppointmentVarianceAdjuster) Adjust(item *AppointmentVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredAppointmentVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AppointmentVarianceAdjuster = (*TieredAppointmentVarianceAdjuster)(nil)

func (tava *TieredAppointmentVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tava.Bounds))
}

func (tava *TieredAppointmentVarianceAdjuster) Adjust(item *AppointmentVariance, value float64) float64 {
	for index := range len(tava.Bounds) {
		if value <= tava.Bounds[index] && index < len(tava.Rates) {
			return value * tava.Rates[index]
		}
	}
	return value
}

type PercentAppointmentVarianceAdjuster struct {
	Percent float64
}

var _ AppointmentVarianceAdjuster = (*PercentAppointmentVarianceAdjuster)(nil)

func (p *PercentAppointmentVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAppointmentVarianceAdjuster) Adjust(item *AppointmentVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AppointmentVarianceEngine runs the appointment variance steps in order and keeps a trace of each.
type AppointmentVarianceEngine struct {
	Steps   []AppointmentVarianceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentVarianceEngine) Evaluate(item *AppointmentVariance) float64 {
	current := item.NetLoad()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AppointmentVarianceEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentVarianceEngine) EvaluateAll(items []*AppointmentVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAppointmentVarianceEngine(flagsValue *flags.Registry) *AppointmentVarianceEngine {
	return &AppointmentVarianceEngine{
		Steps: []AppointmentVarianceAdjuster{
			&CapAppointmentVarianceAdjuster{Cap: 21762.0},
			&FlaggedAppointmentVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "appointment-variance-scheduled",
				Percent: 5.4,
			},
			&RegionAppointmentVarianceAdjuster{Factors: map[string]float64{"online": 0.96, "retail": 1.03}},
			&RoundingAppointmentVarianceAdjuster{Step: 0.1},
			&TieredAppointmentVarianceAdjuster{
				Bounds: []float64{3389.0, 4032.0, 5133.0},
				Rates:  []float64{0.87, 0.97, 0.81},
			},
			&PercentAppointmentVarianceAdjuster{Percent: 11.5},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 83833.9,
	}
}

// AppointmentVarianceView how screens and exports show a appointment variance.
type AppointmentVarianceView struct {
	Code                string
	Name                string
	Region              string
	LeadTimeDays        string
	Capacity            string
	DurationMinutesText string
	CreatedAt           string
	StatusLabel         string
}

func ToAppointmentVarianceView(item *AppointmentVariance) *AppointmentVarianceView {
	return &AppointmentVarianceView{
		Code:                item.Code,
		Name:                item.Name,
		Region:              text.Truncate(item.Region, 80),
		LeadTimeDays:        strconv.Itoa(item.LeadTimeDays),
		Capacity:            strconv.Itoa(item.Capacity),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		CreatedAt:           strconv.Itoa(item.CreatedAt),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentVarianceViews(items []*AppointmentVariance) []*AppointmentVarianceView {
	views := []*AppointmentVarianceView{}
	for _, item := range items {
		views = append(views, ToAppointmentVarianceView(item))
	}
	return views
}

func SumAppointmentVarianceView(view *AppointmentVarianceView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedCapacity) + float64(parsedDurationMinutes), nil
}

// AppointmentVarianceService moves appointment variances through their life cycle and keeps a journal of what
// it did.
type AppointmentVarianceService struct {
	Store     AppointmentVarianceStore
	Validator *AppointmentVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AppointmentVarianceEngine
}

func (a *AppointmentVarianceService) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AppointmentVarianceService) Advance(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment variance %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AppointmentVarianceStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (a *AppointmentVarianceService) Complete(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment variance %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AppointmentVarianceStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (a *AppointmentVarianceService) Score(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("appointment variance %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AppointmentVarianceService) Sweep(cutoff int) int {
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

func NewAppointmentVarianceService(store AppointmentVarianceStore, clockValue clock.Clock, flagsValue *flags.Registry) *AppointmentVarianceService {
	return &AppointmentVarianceService{
		Store:     store,
		Validator: DefaultAppointmentVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAppointmentVarianceEngine(flagsValue),
	}
}

func MergeAppointmentVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AppointmentVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.49
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
