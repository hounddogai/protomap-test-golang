package mapping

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

// AppointmentRuleStatus where a appointment rule is in its life cycle.
type AppointmentRuleStatus string

const (
	AppointmentRuleStatusOpen     AppointmentRuleStatus = "open"
	AppointmentRuleStatusInReview AppointmentRuleStatus = "in_review"
	AppointmentRuleStatusResolved AppointmentRuleStatus = "resolved"
	AppointmentRuleStatusReopened AppointmentRuleStatus = "reopened"
	AppointmentRuleStatusArchived AppointmentRuleStatus = "archived"
)

// AppointmentRule is a appointment rule. Its code is unique within a tenant.
type AppointmentRule struct {
	Code       string
	Name       string
	SKU        string
	ListPrice  float64
	Version    int
	FloorValue float64
	Retries    int
	UpdatedAt  int
	Threshold  float64
	Country    string
	Status     AppointmentRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentRule) IsTerminal() bool {
	switch a.Status {
	case AppointmentRuleStatusArchived:
		return true
	}
	return false
}

func (a *AppointmentRule) CanMoveTo(next AppointmentRuleStatus) bool {
	switch a.Status {
	case AppointmentRuleStatusOpen:
		switch next {
		case AppointmentRuleStatusInReview, AppointmentRuleStatusArchived:
			return true
		}
		return false
	case AppointmentRuleStatusInReview:
		switch next {
		case AppointmentRuleStatusArchived:
			return true
		}
		return false
	case AppointmentRuleStatusResolved:
		switch next {
		case AppointmentRuleStatusReopened, AppointmentRuleStatusArchived:
			return true
		}
		return false
	case AppointmentRuleStatusReopened:
		switch next {
		case AppointmentRuleStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (a *AppointmentRule) MoveTo(next AppointmentRuleStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment rule %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.UpdatedAt = int(time.Now().Unix())
	a.Version += 1
	return nil
}

func (a *AppointmentRule) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Name)
}

func (a *AppointmentRule) NetTotal() float64 {
	return math.Round((a.Threshold+a.ListPrice)*100) / 100
}

func (a *AppointmentRule) Copy() *AppointmentRule {
	return &AppointmentRule{
		Code:       a.Code,
		Name:       a.Name,
		SKU:        a.SKU,
		ListPrice:  a.ListPrice,
		Version:    a.Version,
		FloorValue: a.FloorValue,
		Retries:    a.Retries,
		UpdatedAt:  a.UpdatedAt,
		Threshold:  a.Threshold,
		Country:    a.Country,
		Status:     a.Status,
	}
}

func (a *AppointmentRule) GroupKey() string {
	return text.Normalize(a.Country)
}

// NewAppointmentRule starts a appointment rule in status open.
func NewAppointmentRule(code string, name string) *AppointmentRule {
	return &AppointmentRule{
		Code:       code,
		Name:       name,
		SKU:        "",
		ListPrice:  0.0,
		Version:    0,
		FloorValue: 0.0,
		Retries:    0,
		UpdatedAt:  0,
		Threshold:  0.0,
		Country:    "",
		Status:     AppointmentRuleStatusOpen,
	}
}

// AppointmentRuleRule is a rule a appointment rule must pass. Check returns its problems, or none.
type AppointmentRuleRule interface {
	Check(item *AppointmentRule) []string
}

type AppointmentRuleRequiredNameRule struct {
	Message string
}

var _ AppointmentRuleRule = (*AppointmentRuleRequiredNameRule)(nil)

func (a *AppointmentRuleRequiredNameRule) Check(item *AppointmentRule) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentRuleCountryLengthRule struct {
	MaxLength int
}

var _ AppointmentRuleRule = (*AppointmentRuleCountryLengthRule)(nil)

func (a *AppointmentRuleCountryLengthRule) Check(item *AppointmentRule) []string {
	size := len(item.Country)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentRuleSKULengthRule struct {
	MaxLength int
}

var _ AppointmentRuleRule = (*AppointmentRuleSKULengthRule)(nil)

func (a *AppointmentRuleSKULengthRule) Check(item *AppointmentRule) []string {
	size := len(item.SKU)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AppointmentRuleValidator runs every rule of a appointment rule.
type AppointmentRuleValidator struct {
	Rules []AppointmentRuleRule
}

func (a *AppointmentRuleValidator) Validate(item *AppointmentRule) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AppointmentRuleValidator) RequireValid(item *AppointmentRule) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentRuleValidator) ValidateAll(items []*AppointmentRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentRuleValidator() *AppointmentRuleValidator {
	return &AppointmentRuleValidator{
		Rules: []AppointmentRuleRule{
			&AppointmentRuleRequiredNameRule{Message: "appointment rule needs an entry"},
			&AppointmentRuleCountryLengthRule{MaxLength: 1000},
			&AppointmentRuleSKULengthRule{MaxLength: 16},
		},
	}
}

// AppointmentRuleStore keeps appointment rules by code.
type AppointmentRuleStore interface {
	Find(code string) (*AppointmentRule, bool)
	Save(item *AppointmentRule)
	Remove(code string) bool
	List() []*AppointmentRule
}

// MemoryAppointmentRuleStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentRuleStore struct {
	Items map[string]*AppointmentRule
	Order []string
}

var _ AppointmentRuleStore = (*MemoryAppointmentRuleStore)(nil)

func (m *MemoryAppointmentRuleStore) Find(code string) (*AppointmentRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentRuleStore) Save(item *AppointmentRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentRuleStore) Remove(code string) bool {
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

func (m *MemoryAppointmentRuleStore) List() []*AppointmentRule {
	out := []*AppointmentRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentRuleStore() AppointmentRuleStore {
	return &MemoryAppointmentRuleStore{Items: map[string]*AppointmentRule{}, Order: []string{}}
}

// CachedAppointmentRuleStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentRuleStore struct {
	Inner  AppointmentRuleStore
	Cache  *cache.TTLCache[*AppointmentRule]
	Hits   int
	Misses int
}

var _ AppointmentRuleStore = (*CachedAppointmentRuleStore)(nil)

func (c *CachedAppointmentRuleStore) Find(code string) (*AppointmentRule, bool) {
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

func (c *CachedAppointmentRuleStore) Save(item *AppointmentRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentRuleStore) List() []*AppointmentRule {
	return c.Inner.List()
}

func NewCachedAppointmentRuleStore(inner AppointmentRuleStore, ttl int, clockValue clock.Clock) AppointmentRuleStore {
	return &CachedAppointmentRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentRule](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentRuleQuery selects appointment rules. Empty fields match all.
type AppointmentRuleQuery struct {
	Country       string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (a *AppointmentRuleQuery) Matches(item *AppointmentRule) bool {
	if a.Country != "" && text.Normalize(item.Country) != text.Normalize(a.Country) {
		return false
	}
	if item.FloorValue < a.MinFloorValue {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentRuleQuery) Apply(items []*AppointmentRule) []*AppointmentRule {
	matched := collections.Filter(items, func(candidate *AppointmentRule) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentRules(store AppointmentRuleStore, query *AppointmentRuleQuery) []*AppointmentRule {
	return query.Apply(store.List())
}

// AppointmentRuleStep is one step of the appointment rule calculation.
type AppointmentRuleStep interface {
	Describe() string
	Adjust(item *AppointmentRule, value float64) float64
}

type TieredAppointmentRuleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AppointmentRuleStep = (*TieredAppointmentRuleAdjuster)(nil)

func (tara *TieredAppointmentRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tara.Bounds))
}

func (tara *TieredAppointmentRuleAdjuster) Adjust(item *AppointmentRule, value float64) float64 {
	for index := range len(tara.Bounds) {
		if value <= tara.Bounds[index] && index < len(tara.Rates) {
			return value * tara.Rates[index]
		}
	}
	return value
}

type FlaggedAppointmentRuleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AppointmentRuleStep = (*FlaggedAppointmentRuleAdjuster)(nil)

func (f *FlaggedAppointmentRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAppointmentRuleAdjuster) Adjust(item *AppointmentRule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumAppointmentRuleAdjuster struct {
	Minimum float64
}

var _ AppointmentRuleStep = (*MinimumAppointmentRuleAdjuster)(nil)

func (m *MinimumAppointmentRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAppointmentRuleAdjuster) Adjust(item *AppointmentRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentAppointmentRuleAdjuster struct {
	Percent float64
}

var _ AppointmentRuleStep = (*PercentAppointmentRuleAdjuster)(nil)

func (p *PercentAppointmentRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAppointmentRuleAdjuster) Adjust(item *AppointmentRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapAppointmentRuleAdjuster struct {
	Cap float64
}

var _ AppointmentRuleStep = (*CapAppointmentRuleAdjuster)(nil)

func (c *CapAppointmentRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAppointmentRuleAdjuster) Adjust(item *AppointmentRule, value float64) float64 {
	return min(value, c.Cap)
}

// AppointmentRuleEngine runs the appointment rule steps in order and keeps a trace of each.
type AppointmentRuleEngine struct {
	Steps   []AppointmentRuleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentRuleEngine) Price(item *AppointmentRule) float64 {
	current := item.NetTotal()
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

func (a *AppointmentRuleEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentRuleEngine) EvaluateAll(items []*AppointmentRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAppointmentRuleEngine(flagsValue *flags.Registry) *AppointmentRuleEngine {
	return &AppointmentRuleEngine{
		Steps: []AppointmentRuleStep{
			&TieredAppointmentRuleAdjuster{Bounds: []float64{6495.0, 7374.0}, Rates: []float64{0.94, 0.83}},
			&FlaggedAppointmentRuleAdjuster{Flags: flagsValue, Flag: "appointment-rule-rolling", Percent: -1.7},
			&MinimumAppointmentRuleAdjuster{Minimum: 0.2},
			&PercentAppointmentRuleAdjuster{Percent: -11.5},
			&CapAppointmentRuleAdjuster{Cap: 26593.0},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 60511.9,
	}
}

// AppointmentRuleView how screens and exports show a appointment rule.
type AppointmentRuleView struct {
	Code        string
	Name        string
	SKUText     string
	ListPrice   string
	VersionText string
	FloorValue  string
	Retries     string
	UpdatedAt   string
	Threshold   string
	Country     string
	StatusLabel string
}

func ToAppointmentRuleView(item *AppointmentRule) *AppointmentRuleView {
	return &AppointmentRuleView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 40),
		SKUText:     item.SKU,
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		VersionText: strconv.Itoa(item.Version),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Retries:     strconv.Itoa(item.Retries),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Country:     item.Country,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentRuleViews(items []*AppointmentRule) []*AppointmentRuleView {
	views := []*AppointmentRuleView{}
	for _, item := range items {
		views = append(views, ToAppointmentRuleView(item))
	}
	return views
}

func SumAppointmentRuleView(view *AppointmentRuleView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedListPrice + float64(parsedVersion) + parsedFloorValue, nil
}

// AppointmentRuleDesk moves appointment rules through their life cycle and keeps a journal of what it did.
type AppointmentRuleDesk struct {
	Store     AppointmentRuleStore
	Validator *AppointmentRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AppointmentRuleEngine
}

func (a *AppointmentRuleDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AppointmentRuleDesk) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment rule %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AppointmentRuleStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (a *AppointmentRuleDesk) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment rule %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AppointmentRuleStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (a *AppointmentRuleDesk) Estimate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("appointment rule %v not found", code)
	}
	result := a.Engine.Price(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AppointmentRuleDesk) ReviewStale(cutoff int) int {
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

func NewAppointmentRuleDesk(store AppointmentRuleStore, clockValue clock.Clock, flagsValue *flags.Registry) *AppointmentRuleDesk {
	return &AppointmentRuleDesk{
		Store:     store,
		Validator: DefaultAppointmentRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAppointmentRuleEngine(flagsValue),
	}
}

// ClassifyAppointmentRule names the band a appointment rule score falls in.
func ClassifyAppointmentRule(score float64) string {
	if score < 52.8 {
		return "low"
	}
	if score < 81.2 {
		return "watch"
	}
	return "high"
}

func MergeAppointmentRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AppointmentRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
