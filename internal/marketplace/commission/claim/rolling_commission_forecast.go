package claim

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingCommissionForecastStatus where a rolling commission forecast is in its life cycle.
type RollingCommissionForecastStatus string

const (
	RollingCommissionForecastStatusNew     RollingCommissionForecastStatus = "new"
	RollingCommissionForecastStatusQueued  RollingCommissionForecastStatus = "queued"
	RollingCommissionForecastStatusRunning RollingCommissionForecastStatus = "running"
	RollingCommissionForecastStatusDone    RollingCommissionForecastStatus = "done"
	RollingCommissionForecastStatusFailed  RollingCommissionForecastStatus = "failed"
)

// RollingCommissionForecast is a rolling commission forecast. Its code is unique within a tenant.
type RollingCommissionForecast struct {
	Code       string
	Name       string
	BasketSize int
	TaxCode    string
	ShelfCode  string
	MarginRate float64
	ExpiresAt  int
	Channel    string
	Revision   int
	Status     RollingCommissionForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingCommissionForecast) IsTerminal() bool {
	switch r.Status {
	case RollingCommissionForecastStatusFailed:
		return true
	}
	return false
}

func (r *RollingCommissionForecast) CanMoveTo(next RollingCommissionForecastStatus) bool {
	switch r.Status {
	case RollingCommissionForecastStatusNew:
		switch next {
		case RollingCommissionForecastStatusQueued, RollingCommissionForecastStatusFailed:
			return true
		}
		return false
	case RollingCommissionForecastStatusQueued:
		switch next {
		case RollingCommissionForecastStatusDone:
			return true
		}
		return false
	case RollingCommissionForecastStatusRunning:
		return next == RollingCommissionForecastStatusDone
	case RollingCommissionForecastStatusDone:
		switch next {
		case RollingCommissionForecastStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RollingCommissionForecast) MoveTo(next RollingCommissionForecastStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling commission forecast %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	r.Revision += 1
	return nil
}

func (r *RollingCommissionForecast) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RollingCommissionForecast) ProjectedLoad() float64 {
	return math.Round((float64(r.Revision)-float64(r.ExpiresAt))*100) / 100
}

func (r *RollingCommissionForecast) Copy() *RollingCommissionForecast {
	return &RollingCommissionForecast{
		Code:       r.Code,
		Name:       r.Name,
		BasketSize: r.BasketSize,
		TaxCode:    r.TaxCode,
		ShelfCode:  r.ShelfCode,
		MarginRate: r.MarginRate,
		ExpiresAt:  r.ExpiresAt,
		Channel:    r.Channel,
		Revision:   r.Revision,
		Status:     r.Status,
	}
}

func (r *RollingCommissionForecast) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewRollingCommissionForecast starts a rolling commission forecast in status new.
func NewRollingCommissionForecast(code string, name string) *RollingCommissionForecast {
	return &RollingCommissionForecast{
		Code:       code,
		Name:       name,
		BasketSize: 0,
		TaxCode:    "",
		ShelfCode:  "",
		MarginRate: 0.0,
		ExpiresAt:  0,
		Channel:    "",
		Revision:   0,
		Status:     RollingCommissionForecastStatusNew,
	}
}

// RollingCommissionForecastRule is a rule a rolling commission forecast must pass. Check returns its
// problems, or none.
type RollingCommissionForecastRule interface {
	Check(item *RollingCommissionForecast) []string
}

type RollingCommissionForecastRequiredCodeRule struct {
	Message string
}

var _ RollingCommissionForecastRule = (*RollingCommissionForecastRequiredCodeRule)(nil)

func (r *RollingCommissionForecastRequiredCodeRule) Check(item *RollingCommissionForecast) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingCommissionForecastAllowedChannelRule struct {
	Allowed []string
}

var _ RollingCommissionForecastRule = (*RollingCommissionForecastAllowedChannelRule)(nil)

func (r *RollingCommissionForecastAllowedChannelRule) Check(item *RollingCommissionForecast) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is below minimum", item.Channel)}
	}
	return []string{}
}

type RollingCommissionForecastBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ RollingCommissionForecastRule = (*RollingCommissionForecastBasketSizeRangeRule)(nil)

func (r *RollingCommissionForecastBasketSizeRangeRule) Check(item *RollingCommissionForecast) []string {
	value := item.BasketSize
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RollingCommissionForecastValidator runs every rule of a rolling commission forecast.
type RollingCommissionForecastValidator struct {
	Rules []RollingCommissionForecastRule
}

func (r *RollingCommissionForecastValidator) Validate(item *RollingCommissionForecast) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RollingCommissionForecastValidator) RequireValid(item *RollingCommissionForecast) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingCommissionForecastValidator) ValidateAll(items []*RollingCommissionForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingCommissionForecastValidator() *RollingCommissionForecastValidator {
	return &RollingCommissionForecastValidator{
		Rules: []RollingCommissionForecastRule{
			&RollingCommissionForecastRequiredCodeRule{Message: "rolling commission forecast needs a value"},
			&RollingCommissionForecastAllowedChannelRule{Allowed: []string{"fallback", "scheduled", "lenient"}},
			&RollingCommissionForecastBasketSizeRangeRule{Min: 32, Max: 3600},
		},
	}
}

// RollingCommissionForecastStore keeps rolling commission forecasts by code.
type RollingCommissionForecastStore interface {
	Find(code string) (*RollingCommissionForecast, bool)
	Save(item *RollingCommissionForecast)
	Remove(code string) bool
	List() []*RollingCommissionForecast
}

// MemoryRollingCommissionForecastStore keeps records in memory, in the order they were first saved.
type MemoryRollingCommissionForecastStore struct {
	Items map[string]*RollingCommissionForecast
	Order []string
}

var _ RollingCommissionForecastStore = (*MemoryRollingCommissionForecastStore)(nil)

func (m *MemoryRollingCommissionForecastStore) Find(code string) (*RollingCommissionForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingCommissionForecastStore) Save(item *RollingCommissionForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingCommissionForecastStore) Remove(code string) bool {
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

func (m *MemoryRollingCommissionForecastStore) List() []*RollingCommissionForecast {
	out := []*RollingCommissionForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingCommissionForecastStore() RollingCommissionForecastStore {
	return &MemoryRollingCommissionForecastStore{
		Items: map[string]*RollingCommissionForecast{},
		Order: []string{},
	}
}

// CachedRollingCommissionForecastStore serves reads from a short-lived cache in front of another store.
type CachedRollingCommissionForecastStore struct {
	Inner  RollingCommissionForecastStore
	Cache  *cache.TTLCache[*RollingCommissionForecast]
	Hits   int
	Misses int
}

var _ RollingCommissionForecastStore = (*CachedRollingCommissionForecastStore)(nil)

func (c *CachedRollingCommissionForecastStore) Find(code string) (*RollingCommissionForecast, bool) {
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

func (c *CachedRollingCommissionForecastStore) Save(item *RollingCommissionForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingCommissionForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingCommissionForecastStore) List() []*RollingCommissionForecast {
	return c.Inner.List()
}

func NewCachedRollingCommissionForecastStore(inner RollingCommissionForecastStore, ttl int, clockValue clock.Clock) RollingCommissionForecastStore {
	return &CachedRollingCommissionForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingCommissionForecast](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingCommissionForecastQuery selects rolling commission forecasts. Empty fields match all.
type RollingCommissionForecastQuery struct {
	Channel       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (r *RollingCommissionForecastQuery) Matches(item *RollingCommissionForecast) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.MarginRate < r.MinMarginRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingCommissionForecastQuery) Apply(items []*RollingCommissionForecast) []*RollingCommissionForecast {
	matched := collections.Filter(items, func(candidate *RollingCommissionForecast) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingCommissionForecasts(store RollingCommissionForecastStore, query *RollingCommissionForecastQuery) []*RollingCommissionForecast {
	return query.Apply(store.List())
}

// RollingCommissionForecastFactor is one step of the rolling commission forecast calculation.
type RollingCommissionForecastFactor interface {
	Describe() string
	Adjust(item *RollingCommissionForecast, value float64) float64
}

type PercentRollingCommissionForecastAdjuster struct {
	Percent float64
}

var _ RollingCommissionForecastFactor = (*PercentRollingCommissionForecastAdjuster)(nil)

func (p *PercentRollingCommissionForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingCommissionForecastAdjuster) Adjust(item *RollingCommissionForecast, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RollingCommissionForecastBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ RollingCommissionForecastFactor = (*RollingCommissionForecastBasketSizeOffsetAdjuster)(nil)

func (r *RollingCommissionForecastBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", r.Weight)
}

func (r *RollingCommissionForecastBasketSizeOffsetAdjuster) Adjust(item *RollingCommissionForecast, value float64) float64 {
	return value + float64(item.BasketSize)*r.Weight
}

type RoundingRollingCommissionForecastAdjuster struct {
	Step float64
}

var _ RollingCommissionForecastFactor = (*RoundingRollingCommissionForecastAdjuster)(nil)

func (r *RoundingRollingCommissionForecastAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRollingCommissionForecastAdjuster) Adjust(item *RollingCommissionForecast, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredRollingCommissionForecastAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingCommissionForecastFactor = (*TieredRollingCommissionForecastAdjuster)(nil)

func (trcfa *TieredRollingCommissionForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trcfa.Bounds))
}

func (trcfa *TieredRollingCommissionForecastAdjuster) Adjust(item *RollingCommissionForecast, value float64) float64 {
	for index := range len(trcfa.Bounds) {
		if value <= trcfa.Bounds[index] && index < len(trcfa.Rates) {
			return value * trcfa.Rates[index]
		}
	}
	return value
}

// RollingCommissionForecastEngine runs the rolling commission forecast steps in order and keeps a trace of
// each.
type RollingCommissionForecastEngine struct {
	Steps   []RollingCommissionForecastFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingCommissionForecastEngine) Price(item *RollingCommissionForecast) float64 {
	current := item.ProjectedLoad()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RollingCommissionForecastEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingCommissionForecastEngine) EvaluateAll(items []*RollingCommissionForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRollingCommissionForecastEngine() *RollingCommissionForecastEngine {
	return &RollingCommissionForecastEngine{
		Steps: []RollingCommissionForecastFactor{
			&PercentRollingCommissionForecastAdjuster{Percent: -22.9},
			&RollingCommissionForecastBasketSizeOffsetAdjuster{Weight: 0.95},
			&RoundingRollingCommissionForecastAdjuster{Step: 0.05},
			&TieredRollingCommissionForecastAdjuster{
				Bounds: []float64{716.0, 4393.0, 5303.0, 7190.0},
				Rates:  []float64{1.1, 1.12, 1.08, 1.13},
			},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 23675.5,
	}
}

// RollingCommissionForecastView how screens and exports show a rolling commission forecast.
type RollingCommissionForecastView struct {
	CodeText    string
	Name        string
	BasketSize  string
	TaxCode     string
	ShelfCode   string
	MarginRate  string
	ExpiresAt   string
	ChannelText string
	Revision    string
	StatusLabel string
}

func ToRollingCommissionForecastView(item *RollingCommissionForecast) *RollingCommissionForecastView {
	return &RollingCommissionForecastView{
		CodeText:    text.Truncate(item.Code, 40),
		Name:        item.Name,
		BasketSize:  strconv.Itoa(item.BasketSize),
		TaxCode:     text.Truncate(item.TaxCode, 40),
		ShelfCode:   item.ShelfCode,
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		ChannelText: item.Channel,
		Revision:    strconv.Itoa(item.Revision),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRollingCommissionForecastViews(items []*RollingCommissionForecast) []*RollingCommissionForecastView {
	views := []*RollingCommissionForecastView{}
	for _, item := range items {
		views = append(views, ToRollingCommissionForecastView(item))
	}
	return views
}

func SumRollingCommissionForecastView(view *RollingCommissionForecastView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedBasketSize) + parsedMarginRate + float64(parsedExpiresAt), nil
}

// RollingCommissionForecastService moves rolling commission forecasts through their life cycle and keeps a
// journal of what it did.
type RollingCommissionForecastService struct {
	Store     RollingCommissionForecastStore
	Validator *RollingCommissionForecastValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RollingCommissionForecastEngine
}

func (r *RollingCommissionForecastService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingCommissionForecastService) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling commission forecast %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingCommissionForecastStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (r *RollingCommissionForecastService) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling commission forecast %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingCommissionForecastStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (r *RollingCommissionForecastService) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rolling commission forecast %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RollingCommissionForecastService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRollingCommissionForecastService(store RollingCommissionForecastStore, clockValue clock.Clock) *RollingCommissionForecastService {
	return &RollingCommissionForecastService{
		Store:     store,
		Validator: DefaultRollingCommissionForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRollingCommissionForecastEngine(),
	}
}

// NormalizeRollingCommissionForecastCode puts a rolling commission forecast code in its canonical RCF- form.
func NormalizeRollingCommissionForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RCF-") {
		return clean
	}
	return fmt.Sprintf("RCF-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyRollingCommissionForecast names the band a rolling commission forecast score falls in.
func ClassifyRollingCommissionForecast(score float64) string {
	if score < 14.8 {
		return "critical"
	}
	if score < 92.5 {
		return "watch"
	}
	return "minimal"
}

// RollingCommissionForecastBudgetFit counts how many amounts fit in a budget of 83174.0, in order.
func RollingCommissionForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 83174.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeRollingCommissionForecast runs the default retry policy against a probe that succeeds late.
func ProbeRollingCommissionForecast() int {
	policy := retry.DefaultPolicy("rolling-commission-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
