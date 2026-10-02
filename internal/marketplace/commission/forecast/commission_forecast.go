// Package forecast holds the commission forecast records of marketplace's commission work, and the rules,
// stores, and calculations around them.
package forecast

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

// CommissionForecastStatus where a commission forecast is in its life cycle.
type CommissionForecastStatus string

const (
	CommissionForecastStatusNew     CommissionForecastStatus = "new"
	CommissionForecastStatusQueued  CommissionForecastStatus = "queued"
	CommissionForecastStatusRunning CommissionForecastStatus = "running"
	CommissionForecastStatusDone    CommissionForecastStatus = "done"
	CommissionForecastStatusFailed  CommissionForecastStatus = "failed"
)

// CommissionForecast is one commission forecast, with what the planners need to act on it.
type CommissionForecast struct {
	Code         string
	Title        string
	Maximum      float64
	ContactEmail string
	Cost         float64
	Region       string
	DiscountRate float64
	Status       CommissionForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionForecast) IsTerminal() bool {
	switch c.Status {
	case CommissionForecastStatusFailed:
		return true
	}
	return false
}

func (c *CommissionForecast) CanMoveTo(next CommissionForecastStatus) bool {
	switch c.Status {
	case CommissionForecastStatusNew:
		switch next {
		case CommissionForecastStatusRunning, CommissionForecastStatusFailed:
			return true
		}
		return false
	case CommissionForecastStatusQueued:
		switch next {
		case CommissionForecastStatusDone:
			return true
		}
		return false
	case CommissionForecastStatusRunning:
		return next == CommissionForecastStatusFailed
	case CommissionForecastStatusDone:
		return next == CommissionForecastStatusFailed
	}
	return false
}

func (c *CommissionForecast) MoveTo(next CommissionForecastStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission forecast %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionForecast) Label() string {
	return fmt.Sprintf("%v %v", "commission forecast", c.Code)
}

func (c *CommissionForecast) AdjustedExposure() float64 {
	return math.Round((c.Maximum+c.Cost)*100) / 100
}

func (c *CommissionForecast) Copy() *CommissionForecast {
	return &CommissionForecast{
		Code:         c.Code,
		Title:        c.Title,
		Maximum:      c.Maximum,
		ContactEmail: c.ContactEmail,
		Cost:         c.Cost,
		Region:       c.Region,
		DiscountRate: c.DiscountRate,
		Status:       c.Status,
	}
}

func (c *CommissionForecast) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewCommissionForecast starts a commission forecast in status new.
func NewCommissionForecast(code string, title string) *CommissionForecast {
	return &CommissionForecast{
		Code:         code,
		Title:        title,
		Maximum:      0.0,
		ContactEmail: "",
		Cost:         0.0,
		Region:       "",
		DiscountRate: 0.0,
		Status:       CommissionForecastStatusNew,
	}
}

// CommissionForecastRule is a rule a commission forecast must pass. Check returns its problems, or none.
type CommissionForecastRule interface {
	Check(item *CommissionForecast) []string
}

type CommissionForecastCostRangeRule struct {
	Min float64
	Max float64
}

var _ CommissionForecastRule = (*CommissionForecastCostRangeRule)(nil)

func (c *CommissionForecastCostRangeRule) Check(item *CommissionForecast) []string {
	value := item.Cost
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CommissionForecastTitleLengthRule struct {
	MaxLength int
}

var _ CommissionForecastRule = (*CommissionForecastTitleLengthRule)(nil)

func (c *CommissionForecastTitleLengthRule) Check(item *CommissionForecast) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionForecastCodeLengthRule struct {
	MaxLength int
}

var _ CommissionForecastRule = (*CommissionForecastCodeLengthRule)(nil)

func (c *CommissionForecastCodeLengthRule) Check(item *CommissionForecast) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionForecastRequiredTitleRule struct {
	Message string
}

var _ CommissionForecastRule = (*CommissionForecastRequiredTitleRule)(nil)

func (c *CommissionForecastRequiredTitleRule) Check(item *CommissionForecast) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CommissionForecastValidator runs every rule of a commission forecast.
type CommissionForecastValidator struct {
	Rules []CommissionForecastRule
}

func (c *CommissionForecastValidator) Validate(item *CommissionForecast) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CommissionForecastValidator) RequireValid(item *CommissionForecast) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionForecastValidator) ValidateAll(items []*CommissionForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionForecastValidator() *CommissionForecastValidator {
	return &CommissionForecastValidator{
		Rules: []CommissionForecastRule{
			&CommissionForecastCostRangeRule{Min: 0.9, Max: 4824.8},
			&CommissionForecastTitleLengthRule{MaxLength: 80},
			&CommissionForecastCodeLengthRule{MaxLength: 255},
			&CommissionForecastRequiredTitleRule{Message: "commission forecast needs this field"},
		},
	}
}

// CommissionForecastStore keeps commission forecasts by code.
type CommissionForecastStore interface {
	Find(code string) (*CommissionForecast, bool)
	Save(item *CommissionForecast)
	Remove(code string) bool
	List() []*CommissionForecast
}

// MemoryCommissionForecastStore keeps records in memory, in the order they were first saved.
type MemoryCommissionForecastStore struct {
	Items map[string]*CommissionForecast
	Order []string
}

var _ CommissionForecastStore = (*MemoryCommissionForecastStore)(nil)

func (m *MemoryCommissionForecastStore) Find(code string) (*CommissionForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionForecastStore) Save(item *CommissionForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionForecastStore) Remove(code string) bool {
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

func (m *MemoryCommissionForecastStore) List() []*CommissionForecast {
	out := []*CommissionForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionForecastStore() CommissionForecastStore {
	return &MemoryCommissionForecastStore{Items: map[string]*CommissionForecast{}, Order: []string{}}
}

// CachedCommissionForecastStore serves reads from a short-lived cache in front of another store.
type CachedCommissionForecastStore struct {
	Inner  CommissionForecastStore
	Cache  *cache.TTLCache[*CommissionForecast]
	Hits   int
	Misses int
}

var _ CommissionForecastStore = (*CachedCommissionForecastStore)(nil)

func (c *CachedCommissionForecastStore) Find(code string) (*CommissionForecast, bool) {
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

func (c *CachedCommissionForecastStore) Save(item *CommissionForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionForecastStore) List() []*CommissionForecast {
	return c.Inner.List()
}

func NewCachedCommissionForecastStore(inner CommissionForecastStore, ttl int, clockValue clock.Clock) CommissionForecastStore {
	return &CachedCommissionForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionForecast](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionForecastQuery selects commission forecasts. Empty fields match all.
type CommissionForecastQuery struct {
	Region   string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (c *CommissionForecastQuery) Matches(item *CommissionForecast) bool {
	if c.Region != "" && text.Normalize(item.Region) != text.Normalize(c.Region) {
		return false
	}
	if item.Cost < c.MinCost {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionForecastQuery) Apply(items []*CommissionForecast) []*CommissionForecast {
	matched := collections.Filter(items, func(candidate *CommissionForecast) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionForecasts(store CommissionForecastStore, query *CommissionForecastQuery) []*CommissionForecast {
	return query.Apply(store.List())
}

// CommissionForecastView how screens and exports show a commission forecast.
type CommissionForecastView struct {
	CodeText     string
	Title        string
	MaximumText  string
	ContactEmail string
	Cost         string
	Region       string
	DiscountRate string
	StatusLabel  string
}

func ToCommissionForecastView(item *CommissionForecast) *CommissionForecastView {
	return &CommissionForecastView{
		CodeText:     item.Code,
		Title:        text.Truncate(item.Title, 80),
		MaximumText:  strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		ContactEmail: item.ContactEmail,
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Region:       text.Truncate(item.Region, 120),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionForecastViews(items []*CommissionForecast) []*CommissionForecastView {
	views := []*CommissionForecastView{}
	for _, item := range items {
		views = append(views, ToCommissionForecastView(item))
	}
	return views
}

func SumCommissionForecastView(view *CommissionForecastView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedMaximum + parsedCost + parsedDiscountRate, nil
}

// CommissionForecastService moves commission forecasts through their life cycle and keeps a journal of what
// it did.
type CommissionForecastService struct {
	Store     CommissionForecastStore
	Validator *CommissionForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CommissionForecastService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CommissionForecastService) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission forecast %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CommissionForecastStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CommissionForecastService) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission forecast %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CommissionForecastStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CommissionForecastService) ReviewStale(cutoff int) int {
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

func NewCommissionForecastService(store CommissionForecastStore, clockValue clock.Clock) *CommissionForecastService {
	return &CommissionForecastService{
		Store:     store,
		Validator: DefaultCommissionForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CommissionForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func CommissionForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.65
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CommissionForecastBudgetFit counts how many amounts fit in a budget of 41818.0, in order.
func CommissionForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 41818.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
