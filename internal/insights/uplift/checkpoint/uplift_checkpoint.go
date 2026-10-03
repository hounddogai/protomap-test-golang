// Package checkpoint holds the uplift checkpoint records of insights's uplift work, and the rules, stores,
// and calculations around them.
package checkpoint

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

// UpliftCheckpointStatus where a uplift checkpoint is in its life cycle.
type UpliftCheckpointStatus string

const (
	UpliftCheckpointStatusNew     UpliftCheckpointStatus = "new"
	UpliftCheckpointStatusQueued  UpliftCheckpointStatus = "queued"
	UpliftCheckpointStatusRunning UpliftCheckpointStatus = "running"
	UpliftCheckpointStatusDone    UpliftCheckpointStatus = "done"
	UpliftCheckpointStatusFailed  UpliftCheckpointStatus = "failed"
)

// UpliftCheckpoint is the record of a uplift checkpoint and its current status.
type UpliftCheckpoint struct {
	Code         string
	Name         string
	Cost         float64
	Unit         string
	LeadTimeDays int
	EndsAt       int
	ExternalRef  string
	UnitPrice    float64
	Brand        string
	Version      int
	Status       UpliftCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftCheckpoint) IsTerminal() bool {
	switch u.Status {
	case UpliftCheckpointStatusFailed:
		return true
	}
	return false
}

func (u *UpliftCheckpoint) CanMoveTo(next UpliftCheckpointStatus) bool {
	switch u.Status {
	case UpliftCheckpointStatusNew:
		return next == UpliftCheckpointStatusFailed
	case UpliftCheckpointStatusQueued:
		switch next {
		case UpliftCheckpointStatusRunning:
			return true
		}
		return false
	case UpliftCheckpointStatusRunning:
		switch next {
		case UpliftCheckpointStatusFailed:
			return true
		}
		return false
	case UpliftCheckpointStatusDone:
		switch next {
		case UpliftCheckpointStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftCheckpoint) MoveTo(next UpliftCheckpointStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift checkpoint %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	u.EndsAt = int(time.Now().Unix())
	u.Version += 1
	return nil
}

func (u *UpliftCheckpoint) Label() string {
	return fmt.Sprintf("%v [%v]", u.Code, u.Name)
}

func (u *UpliftCheckpoint) EffectiveLoad() float64 {
	return math.Round(u.Cost*u.UnitPrice*100) / 100
}

func (u *UpliftCheckpoint) Copy() *UpliftCheckpoint {
	return &UpliftCheckpoint{
		Code:         u.Code,
		Name:         u.Name,
		Cost:         u.Cost,
		Unit:         u.Unit,
		LeadTimeDays: u.LeadTimeDays,
		EndsAt:       u.EndsAt,
		ExternalRef:  u.ExternalRef,
		UnitPrice:    u.UnitPrice,
		Brand:        u.Brand,
		Version:      u.Version,
		Status:       u.Status,
	}
}

func (u *UpliftCheckpoint) GroupKey() string {
	return text.Normalize(u.Unit)
}

// NewUpliftCheckpoint starts a uplift checkpoint in status new.
func NewUpliftCheckpoint(code string, name string) *UpliftCheckpoint {
	return &UpliftCheckpoint{
		Code:         code,
		Name:         name,
		Cost:         0.0,
		Unit:         "",
		LeadTimeDays: 0,
		EndsAt:       0,
		ExternalRef:  "",
		UnitPrice:    0.0,
		Brand:        "",
		Version:      0,
		Status:       UpliftCheckpointStatusNew,
	}
}

// UpliftCheckpointRule is a rule a uplift checkpoint must pass. Check returns its problems, or none.
type UpliftCheckpointRule interface {
	Check(item *UpliftCheckpoint) []string
}

type UpliftCheckpointRequiredUnitRule struct {
	Message string
}

var _ UpliftCheckpointRule = (*UpliftCheckpointRequiredUnitRule)(nil)

func (u *UpliftCheckpointRequiredUnitRule) Check(item *UpliftCheckpoint) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftCheckpointLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ UpliftCheckpointRule = (*UpliftCheckpointLeadTimeDaysRangeRule)(nil)

func (u *UpliftCheckpointLeadTimeDaysRangeRule) Check(item *UpliftCheckpoint) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < u.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, u.Min))
	}
	if value > u.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, u.Max))
	}
	return problems
}

type UpliftCheckpointRequiredExternalRefRule struct {
	Message string
}

var _ UpliftCheckpointRule = (*UpliftCheckpointRequiredExternalRefRule)(nil)

func (u *UpliftCheckpointRequiredExternalRefRule) Check(item *UpliftCheckpoint) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftCheckpointUnitLengthRule struct {
	MaxLength int
}

var _ UpliftCheckpointRule = (*UpliftCheckpointUnitLengthRule)(nil)

func (u *UpliftCheckpointUnitLengthRule) Check(item *UpliftCheckpoint) []string {
	size := len(item.Unit)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftCheckpointUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ UpliftCheckpointRule = (*UpliftCheckpointUnitPriceRangeRule)(nil)

func (u *UpliftCheckpointUnitPriceRangeRule) Check(item *UpliftCheckpoint) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < u.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, u.Min))
	}
	if value > u.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, u.Max))
	}
	return problems
}

// UpliftCheckpointValidator runs every rule of a uplift checkpoint.
type UpliftCheckpointValidator struct {
	Rules []UpliftCheckpointRule
}

func (u *UpliftCheckpointValidator) Validate(item *UpliftCheckpoint) []string {
	problems := []string{}
	for _, rule := range u.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (u *UpliftCheckpointValidator) RequireValid(item *UpliftCheckpoint) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftCheckpointValidator) ValidateAll(items []*UpliftCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftCheckpointValidator() *UpliftCheckpointValidator {
	return &UpliftCheckpointValidator{
		Rules: []UpliftCheckpointRule{
			&UpliftCheckpointRequiredUnitRule{Message: "uplift checkpoint needs this field"},
			&UpliftCheckpointLeadTimeDaysRangeRule{Min: 16, Max: 255},
			&UpliftCheckpointRequiredExternalRefRule{Message: "uplift checkpoint needs an entry"},
			&UpliftCheckpointUnitLengthRule{MaxLength: 86400},
			&UpliftCheckpointUnitPriceRangeRule{Min: 3.4, Max: 1193.1},
		},
	}
}

// UpliftCheckpointStore keeps uplift checkpoints by code.
type UpliftCheckpointStore interface {
	Find(code string) (*UpliftCheckpoint, bool)
	Save(item *UpliftCheckpoint)
	Remove(code string) bool
	List() []*UpliftCheckpoint
}

// MemoryUpliftCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryUpliftCheckpointStore struct {
	Items map[string]*UpliftCheckpoint
	Order []string
}

var _ UpliftCheckpointStore = (*MemoryUpliftCheckpointStore)(nil)

func (m *MemoryUpliftCheckpointStore) Find(code string) (*UpliftCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftCheckpointStore) Save(item *UpliftCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftCheckpointStore) Remove(code string) bool {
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

func (m *MemoryUpliftCheckpointStore) List() []*UpliftCheckpoint {
	out := []*UpliftCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftCheckpointStore() UpliftCheckpointStore {
	return &MemoryUpliftCheckpointStore{Items: map[string]*UpliftCheckpoint{}, Order: []string{}}
}

// CachedUpliftCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedUpliftCheckpointStore struct {
	Inner  UpliftCheckpointStore
	Cache  *cache.TTLCache[*UpliftCheckpoint]
	Hits   int
	Misses int
}

var _ UpliftCheckpointStore = (*CachedUpliftCheckpointStore)(nil)

func (c *CachedUpliftCheckpointStore) Find(code string) (*UpliftCheckpoint, bool) {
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

func (c *CachedUpliftCheckpointStore) Save(item *UpliftCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftCheckpointStore) List() []*UpliftCheckpoint {
	return c.Inner.List()
}

func NewCachedUpliftCheckpointStore(inner UpliftCheckpointStore, ttl int, clockValue clock.Clock) UpliftCheckpointStore {
	return &CachedUpliftCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftCheckpoint](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftCheckpointQuery selects uplift checkpoints. Empty fields match all.
type UpliftCheckpointQuery struct {
	Unit            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (u *UpliftCheckpointQuery) Matches(item *UpliftCheckpoint) bool {
	if u.Unit != "" && text.Normalize(item.Unit) != text.Normalize(u.Unit) {
		return false
	}
	if item.LeadTimeDays < u.MinLeadTimeDays {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftCheckpointQuery) Apply(items []*UpliftCheckpoint) []*UpliftCheckpoint {
	matched := collections.Filter(items, func(candidate *UpliftCheckpoint) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftCheckpoints(store UpliftCheckpointStore, query *UpliftCheckpointQuery) []*UpliftCheckpoint {
	return query.Apply(store.List())
}

// UpliftCheckpointFactor is one step of the uplift checkpoint calculation.
type UpliftCheckpointFactor interface {
	Describe() string
	Adjust(item *UpliftCheckpoint, value float64) float64
}

type TieredUpliftCheckpointAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ UpliftCheckpointFactor = (*TieredUpliftCheckpointAdjuster)(nil)

func (tuca *TieredUpliftCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tuca.Bounds))
}

func (tuca *TieredUpliftCheckpointAdjuster) Adjust(item *UpliftCheckpoint, value float64) float64 {
	for index := range len(tuca.Bounds) {
		if value <= tuca.Bounds[index] && index < len(tuca.Rates) {
			return value * tuca.Rates[index]
		}
	}
	return value
}

type RoundingUpliftCheckpointAdjuster struct {
	Step float64
}

var _ UpliftCheckpointFactor = (*RoundingUpliftCheckpointAdjuster)(nil)

func (r *RoundingUpliftCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingUpliftCheckpointAdjuster) Adjust(item *UpliftCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumUpliftCheckpointAdjuster struct {
	Minimum float64
}

var _ UpliftCheckpointFactor = (*MinimumUpliftCheckpointAdjuster)(nil)

func (m *MinimumUpliftCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumUpliftCheckpointAdjuster) Adjust(item *UpliftCheckpoint, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedUpliftCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ UpliftCheckpointFactor = (*FlaggedUpliftCheckpointAdjuster)(nil)

func (f *FlaggedUpliftCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedUpliftCheckpointAdjuster) Adjust(item *UpliftCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type UpliftCheckpointVersionOffsetAdjuster struct {
	Weight float64
}

var _ UpliftCheckpointFactor = (*UpliftCheckpointVersionOffsetAdjuster)(nil)

func (u *UpliftCheckpointVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", u.Weight)
}

func (u *UpliftCheckpointVersionOffsetAdjuster) Adjust(item *UpliftCheckpoint, value float64) float64 {
	return value + float64(item.Version)*u.Weight
}

type UnitUpliftCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ UpliftCheckpointFactor = (*UnitUpliftCheckpointAdjuster)(nil)

func (u *UnitUpliftCheckpointAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitUpliftCheckpointAdjuster) Adjust(item *UpliftCheckpoint, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// UpliftCheckpointEngine runs the uplift checkpoint steps in order and keeps a trace of each.
type UpliftCheckpointEngine struct {
	Steps   []UpliftCheckpointFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftCheckpointEngine) Evaluate(item *UpliftCheckpoint) float64 {
	current := item.EffectiveLoad()
	u.Trace = []string{}
	for _, step := range u.Steps {
		next := step.Adjust(item, current)
		u.Trace = append(u.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, u.Floor, u.Ceiling)
}

func (u *UpliftCheckpointEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftCheckpointEngine) EvaluateAll(items []*UpliftCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Evaluate(item)
	}
	return results
}

func DefaultUpliftCheckpointEngine(flagsValue *flags.Registry) *UpliftCheckpointEngine {
	return &UpliftCheckpointEngine{
		Steps: []UpliftCheckpointFactor{
			&TieredUpliftCheckpointAdjuster{Bounds: []float64{2453.0, 9815.0}, Rates: []float64{1.07, 1.03}},
			&RoundingUpliftCheckpointAdjuster{Step: 0.1},
			&MinimumUpliftCheckpointAdjuster{Minimum: 8.7},
			&FlaggedUpliftCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "uplift-checkpoint-seasonal",
				Percent: -3.5,
			},
			&UpliftCheckpointVersionOffsetAdjuster{Weight: 1.84},
			&UnitUpliftCheckpointAdjuster{Factors: map[string]float64{"retail": 0.96, "online": 1.28}},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 13810.1,
	}
}

// UpliftCheckpointView how screens and exports show a uplift checkpoint.
type UpliftCheckpointView struct {
	CodeText     string
	Name         string
	Cost         string
	Unit         string
	LeadTimeDays string
	EndsAtText   string
	ExternalRef  string
	UnitPrice    string
	Brand        string
	Version      string
	StatusLabel  string
}

func ToUpliftCheckpointView(item *UpliftCheckpoint) *UpliftCheckpointView {
	return &UpliftCheckpointView{
		CodeText:     item.Code,
		Name:         text.Truncate(item.Name, 120),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Unit:         item.Unit,
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		EndsAtText:   strconv.Itoa(item.EndsAt),
		ExternalRef:  text.Truncate(item.ExternalRef, 64),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Brand:        item.Brand,
		Version:      strconv.Itoa(item.Version),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftCheckpointViews(items []*UpliftCheckpoint) []*UpliftCheckpointView {
	views := []*UpliftCheckpointView{}
	for _, item := range items {
		views = append(views, ToUpliftCheckpointView(item))
	}
	return views
}

func SumUpliftCheckpointView(view *UpliftCheckpointView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return parsedCost + float64(parsedLeadTimeDays) + float64(parsedEndsAt), nil
}

// NormalizeUpliftCheckpointCode puts a uplift checkpoint code in its canonical UC- form.
func NormalizeUpliftCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "UC-") {
		return clean
	}
	return fmt.Sprintf("UC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// UpliftCheckpointBudgetFit counts how many amounts fit in a budget of 23121.0, in order.
func UpliftCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 23121.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func UpliftCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.14
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
