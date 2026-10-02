package lenientupliftquota

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// UpliftRuleStatus where a uplift rule is in its life cycle.
type UpliftRuleStatus string

const (
	UpliftRuleStatusIdle     UpliftRuleStatus = "idle"
	UpliftRuleStatusWarming  UpliftRuleStatus = "warming"
	UpliftRuleStatusReady    UpliftRuleStatus = "ready"
	UpliftRuleStatusDraining UpliftRuleStatus = "draining"
	UpliftRuleStatusStopped  UpliftRuleStatus = "stopped"
)

// UpliftRule is a uplift rule. Its code is unique within a tenant.
type UpliftRule struct {
	Code       string
	Label      string
	Phone      string
	BasketSize int
	Currency   string
	Timezone   string
	Ratio      float64
	Weight     float64
	OwnerID    string
	Capacity   int
	Status     UpliftRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftRule) IsTerminal() bool {
	switch u.Status {
	case UpliftRuleStatusStopped:
		return true
	}
	return false
}

func (u *UpliftRule) CanMoveTo(next UpliftRuleStatus) bool {
	switch u.Status {
	case UpliftRuleStatusIdle:
		return next == UpliftRuleStatusReady
	case UpliftRuleStatusWarming:
		return next == UpliftRuleStatusReady || next == UpliftRuleStatusStopped
	case UpliftRuleStatusReady:
		return next == UpliftRuleStatusDraining || next == UpliftRuleStatusStopped
	case UpliftRuleStatusDraining:
		switch next {
		case UpliftRuleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftRule) MoveTo(next UpliftRuleStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift rule %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftRule) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", u.Code, u.Label)
}

func (u *UpliftRule) AdjustedValue() float64 {
	return math.Round(float64(u.BasketSize)*u.Weight*100) / 100
}

func (u *UpliftRule) Copy() *UpliftRule {
	return &UpliftRule{
		Code:       u.Code,
		Label:      u.Label,
		Phone:      u.Phone,
		BasketSize: u.BasketSize,
		Currency:   u.Currency,
		Timezone:   u.Timezone,
		Ratio:      u.Ratio,
		Weight:     u.Weight,
		OwnerID:    u.OwnerID,
		Capacity:   u.Capacity,
		Status:     u.Status,
	}
}

func (u *UpliftRule) GroupKey() string {
	return text.Normalize(u.Label)
}

// NewUpliftRule starts a uplift rule in status idle.
func NewUpliftRule(code string, label string) *UpliftRule {
	return &UpliftRule{
		Code:       code,
		Label:      label,
		Phone:      "",
		BasketSize: 0,
		Currency:   "",
		Timezone:   "",
		Ratio:      0.0,
		Weight:     0.0,
		OwnerID:    "",
		Capacity:   0,
		Status:     UpliftRuleStatusIdle,
	}
}

// UpliftRuleRule is a rule a uplift rule must pass. Check returns its problems, or none.
type UpliftRuleRule interface {
	Check(item *UpliftRule) []string
}

type UpliftRuleRequiredCurrencyRule struct {
	Message string
}

var _ UpliftRuleRule = (*UpliftRuleRequiredCurrencyRule)(nil)

func (u *UpliftRuleRequiredCurrencyRule) Check(item *UpliftRule) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftRuleCodeLengthRule struct {
	MaxLength int
}

var _ UpliftRuleRule = (*UpliftRuleCodeLengthRule)(nil)

func (u *UpliftRuleCodeLengthRule) Check(item *UpliftRule) []string {
	size := len(item.Code)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftRulePhoneLengthRule struct {
	MaxLength int
}

var _ UpliftRuleRule = (*UpliftRulePhoneLengthRule)(nil)

func (u *UpliftRulePhoneLengthRule) Check(item *UpliftRule) []string {
	size := len(item.Phone)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

// UpliftRuleValidator runs every rule of a uplift rule.
type UpliftRuleValidator struct {
	Rules []UpliftRuleRule
}

func (u *UpliftRuleValidator) Validate(item *UpliftRule) []string {
	problems := []string{}
	for _, rule := range u.Rules {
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

func (u *UpliftRuleValidator) RequireValid(item *UpliftRule) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftRuleValidator) ValidateAll(items []*UpliftRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftRuleValidator() *UpliftRuleValidator {
	return &UpliftRuleValidator{
		Rules: []UpliftRuleRule{
			&UpliftRuleRequiredCurrencyRule{Message: "uplift rule needs an entry"},
			&UpliftRuleCodeLengthRule{MaxLength: 64},
			&UpliftRulePhoneLengthRule{MaxLength: 255},
		},
	}
}

// UpliftRuleStore keeps uplift rules by code.
type UpliftRuleStore interface {
	Find(code string) (*UpliftRule, bool)
	Save(item *UpliftRule)
	Remove(code string) bool
	List() []*UpliftRule
}

// MemoryUpliftRuleStore keeps records in memory, in the order they were first saved.
type MemoryUpliftRuleStore struct {
	Items map[string]*UpliftRule
	Order []string
}

var _ UpliftRuleStore = (*MemoryUpliftRuleStore)(nil)

func (m *MemoryUpliftRuleStore) Find(code string) (*UpliftRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftRuleStore) Save(item *UpliftRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftRuleStore) Remove(code string) bool {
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

func (m *MemoryUpliftRuleStore) List() []*UpliftRule {
	out := []*UpliftRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftRuleStore() UpliftRuleStore {
	return &MemoryUpliftRuleStore{Items: map[string]*UpliftRule{}, Order: []string{}}
}

// CachedUpliftRuleStore serves reads from a short-lived cache in front of another store.
type CachedUpliftRuleStore struct {
	Inner  UpliftRuleStore
	Cache  *cache.TTLCache[*UpliftRule]
	Hits   int
	Misses int
}

var _ UpliftRuleStore = (*CachedUpliftRuleStore)(nil)

func (c *CachedUpliftRuleStore) Find(code string) (*UpliftRule, bool) {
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

func (c *CachedUpliftRuleStore) Save(item *UpliftRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftRuleStore) List() []*UpliftRule {
	return c.Inner.List()
}

func NewCachedUpliftRuleStore(inner UpliftRuleStore, ttl int, clockValue clock.Clock) UpliftRuleStore {
	return &CachedUpliftRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftRule](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftRuleQuery selects uplift rules. Empty fields match all.
type UpliftRuleQuery struct {
	Label         string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (u *UpliftRuleQuery) Matches(item *UpliftRule) bool {
	if u.Label != "" && text.Normalize(item.Label) != text.Normalize(u.Label) {
		return false
	}
	if item.BasketSize < u.MinBasketSize {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftRuleQuery) Apply(items []*UpliftRule) []*UpliftRule {
	matched := collections.Filter(items, func(candidate *UpliftRule) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftRules(store UpliftRuleStore, query *UpliftRuleQuery) []*UpliftRule {
	return query.Apply(store.List())
}

// UpliftRuleAdjuster is one step of the uplift rule calculation.
type UpliftRuleAdjuster interface {
	Describe() string
	Adjust(item *UpliftRule, value float64) float64
}

type MinimumUpliftRuleAdjuster struct {
	Minimum float64
}

var _ UpliftRuleAdjuster = (*MinimumUpliftRuleAdjuster)(nil)

func (m *MinimumUpliftRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumUpliftRuleAdjuster) Adjust(item *UpliftRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type UpliftRuleBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ UpliftRuleAdjuster = (*UpliftRuleBasketSizeOffsetAdjuster)(nil)

func (u *UpliftRuleBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", u.Weight)
}

func (u *UpliftRuleBasketSizeOffsetAdjuster) Adjust(item *UpliftRule, value float64) float64 {
	return value + float64(item.BasketSize)*u.Weight
}

type LabelUpliftRuleAdjuster struct {
	Factors map[string]float64
}

var _ UpliftRuleAdjuster = (*LabelUpliftRuleAdjuster)(nil)

func (l *LabelUpliftRuleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelUpliftRuleAdjuster) Adjust(item *UpliftRule, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapUpliftRuleAdjuster struct {
	Cap float64
}

var _ UpliftRuleAdjuster = (*CapUpliftRuleAdjuster)(nil)

func (c *CapUpliftRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapUpliftRuleAdjuster) Adjust(item *UpliftRule, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingUpliftRuleAdjuster struct {
	Step float64
}

var _ UpliftRuleAdjuster = (*RoundingUpliftRuleAdjuster)(nil)

func (r *RoundingUpliftRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingUpliftRuleAdjuster) Adjust(item *UpliftRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// UpliftRuleEngine runs the uplift rule steps in order and keeps a trace of each.
type UpliftRuleEngine struct {
	Steps   []UpliftRuleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftRuleEngine) Price(item *UpliftRule) float64 {
	current := item.AdjustedValue()
	u.Trace = []string{}
	for _, step := range u.Steps {
		next := step.Adjust(item, current)
		u.Trace = append(u.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, u.Floor, u.Ceiling)
}

func (u *UpliftRuleEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftRuleEngine) EvaluateAll(items []*UpliftRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Price(item)
	}
	return results
}

func DefaultUpliftRuleEngine() *UpliftRuleEngine {
	return &UpliftRuleEngine{
		Steps: []UpliftRuleAdjuster{
			&MinimumUpliftRuleAdjuster{Minimum: 22.1},
			&UpliftRuleBasketSizeOffsetAdjuster{Weight: 0.75},
			&LabelUpliftRuleAdjuster{Factors: map[string]float64{"north": 1.19, "online": 0.81, "south": 1.17}},
			&CapUpliftRuleAdjuster{Cap: 33461.0},
			&RoundingUpliftRuleAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 31843.7,
	}
}

// UpliftRuleView how screens and exports show a uplift rule.
type UpliftRuleView struct {
	CodeText       string
	Label          string
	Phone          string
	BasketSizeText string
	Currency       string
	Timezone       string
	Ratio          string
	WeightText     string
	OwnerID        string
	Capacity       string
	StatusLabel    string
}

func ToUpliftRuleView(item *UpliftRule) *UpliftRuleView {
	return &UpliftRuleView{
		CodeText:       text.Truncate(item.Code, 80),
		Label:          text.Truncate(item.Label, 120),
		Phone:          text.Truncate(item.Phone, 120),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		Currency:       item.Currency,
		Timezone:       item.Timezone,
		Ratio:          strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		WeightText:     strconv.FormatFloat(item.Weight, 'f', 2, 64),
		OwnerID:        item.OwnerID,
		Capacity:       strconv.Itoa(item.Capacity),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftRuleViews(items []*UpliftRule) []*UpliftRuleView {
	views := []*UpliftRuleView{}
	for _, item := range items {
		views = append(views, ToUpliftRuleView(item))
	}
	return views
}

func SumUpliftRuleView(view *UpliftRuleView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return float64(parsedBasketSize) + parsedRatio + parsedWeight, nil
}

// NormalizeUpliftRuleCode puts a uplift rule code in its canonical UR- form.
func NormalizeUpliftRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "UR-") {
		return clean
	}
	return fmt.Sprintf("UR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func UpliftRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.95
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func UpliftRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func UpliftRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
