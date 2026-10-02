package rule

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

// AttributionThresholdStatus where a attribution threshold is in its life cycle.
type AttributionThresholdStatus string

const (
	AttributionThresholdStatusDraft     AttributionThresholdStatus = "draft"
	AttributionThresholdStatusPending   AttributionThresholdStatus = "pending"
	AttributionThresholdStatusActive    AttributionThresholdStatus = "active"
	AttributionThresholdStatusSuspended AttributionThresholdStatus = "suspended"
	AttributionThresholdStatusClosed    AttributionThresholdStatus = "closed"
)

// AttributionThreshold is a attribution threshold as the attribution team keeps it.
type AttributionThreshold struct {
	Code    string
	Title   string
	Visible bool
	EndsAt  int
	Minimum float64
	Status  AttributionThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionThreshold) IsTerminal() bool {
	switch a.Status {
	case AttributionThresholdStatusClosed:
		return true
	}
	return false
}

func (a *AttributionThreshold) CanMoveTo(next AttributionThresholdStatus) bool {
	switch a.Status {
	case AttributionThresholdStatusDraft:
		switch next {
		case AttributionThresholdStatusClosed:
			return true
		}
		return false
	case AttributionThresholdStatusPending:
		return next == AttributionThresholdStatusActive || next == AttributionThresholdStatusSuspended
	case AttributionThresholdStatusActive:
		switch next {
		case AttributionThresholdStatusSuspended, AttributionThresholdStatusClosed:
			return true
		}
		return false
	case AttributionThresholdStatusSuspended:
		return next == AttributionThresholdStatusClosed
	}
	return false
}

func (a *AttributionThreshold) MoveTo(next AttributionThresholdStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution threshold %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.EndsAt = int(time.Now().Unix())
	return nil
}

func (a *AttributionThreshold) Label() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Title)
}

func (a *AttributionThreshold) NetTotal() float64 {
	return math.Round((a.Minimum-float64(a.EndsAt))*100) / 100
}

func (a *AttributionThreshold) Copy() *AttributionThreshold {
	return &AttributionThreshold{
		Code:    a.Code,
		Title:   a.Title,
		Visible: a.Visible,
		EndsAt:  a.EndsAt,
		Minimum: a.Minimum,
		Status:  a.Status,
	}
}

func (a *AttributionThreshold) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAttributionThreshold starts a attribution threshold in status draft.
func NewAttributionThreshold(code string, title string) *AttributionThreshold {
	return &AttributionThreshold{
		Code:    code,
		Title:   title,
		Visible: false,
		EndsAt:  0,
		Minimum: 0.0,
		Status:  AttributionThresholdStatusDraft,
	}
}

// AttributionThresholdRule is a rule a attribution threshold must pass. Check returns its problems, or none.
type AttributionThresholdRule interface {
	Check(item *AttributionThreshold) []string
}

type AttributionThresholdRequiredCodeRule struct {
	Message string
}

var _ AttributionThresholdRule = (*AttributionThresholdRequiredCodeRule)(nil)

func (a *AttributionThresholdRequiredCodeRule) Check(item *AttributionThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionThresholdCodeLengthRule struct {
	MaxLength int
}

var _ AttributionThresholdRule = (*AttributionThresholdCodeLengthRule)(nil)

func (a *AttributionThresholdCodeLengthRule) Check(item *AttributionThreshold) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionThresholdRequiredTitleRule struct {
	Message string
}

var _ AttributionThresholdRule = (*AttributionThresholdRequiredTitleRule)(nil)

func (a *AttributionThresholdRequiredTitleRule) Check(item *AttributionThreshold) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionThresholdAllowedCodeRule struct {
	Allowed []string
}

var _ AttributionThresholdRule = (*AttributionThresholdAllowedCodeRule)(nil)

func (a *AttributionThresholdAllowedCodeRule) Check(item *AttributionThreshold) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

type AttributionThresholdCodePrefixRule struct {
	Prefix string
}

var _ AttributionThresholdRule = (*AttributionThresholdCodePrefixRule)(nil)

func (a *AttributionThresholdCodePrefixRule) Check(item *AttributionThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

// AttributionThresholdValidator runs every rule of a attribution threshold.
type AttributionThresholdValidator struct {
	Rules []AttributionThresholdRule
}

func (a *AttributionThresholdValidator) Validate(item *AttributionThreshold) []string {
	problems := []string{}
	for _, ruleValue := range a.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AttributionThresholdValidator) RequireValid(item *AttributionThreshold) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionThresholdValidator) ValidateAll(items []*AttributionThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionThresholdValidator() *AttributionThresholdValidator {
	return &AttributionThresholdValidator{
		Rules: []AttributionThresholdRule{
			&AttributionThresholdRequiredCodeRule{Message: "attribution threshold needs a value"},
			&AttributionThresholdCodeLengthRule{MaxLength: 32},
			&AttributionThresholdRequiredTitleRule{Message: "attribution threshold needs an entry"},
			&AttributionThresholdAllowedCodeRule{Allowed: []string{"pending"}},
			&AttributionThresholdCodePrefixRule{Prefix: "REF"},
		},
	}
}

// AttributionThresholdStore keeps attribution thresholds by code.
type AttributionThresholdStore interface {
	Find(code string) (*AttributionThreshold, bool)
	Save(item *AttributionThreshold)
	Remove(code string) bool
	List() []*AttributionThreshold
}

// MemoryAttributionThresholdStore keeps records in memory, in the order they were first saved.
type MemoryAttributionThresholdStore struct {
	Items map[string]*AttributionThreshold
	Order []string
}

var _ AttributionThresholdStore = (*MemoryAttributionThresholdStore)(nil)

func (m *MemoryAttributionThresholdStore) Find(code string) (*AttributionThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionThresholdStore) Save(item *AttributionThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionThresholdStore) Remove(code string) bool {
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

func (m *MemoryAttributionThresholdStore) List() []*AttributionThreshold {
	out := []*AttributionThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionThresholdStore() AttributionThresholdStore {
	return &MemoryAttributionThresholdStore{Items: map[string]*AttributionThreshold{}, Order: []string{}}
}

// CachedAttributionThresholdStore serves reads from a short-lived cache in front of another store.
type CachedAttributionThresholdStore struct {
	Inner  AttributionThresholdStore
	Cache  *cache.TTLCache[*AttributionThreshold]
	Hits   int
	Misses int
}

var _ AttributionThresholdStore = (*CachedAttributionThresholdStore)(nil)

func (c *CachedAttributionThresholdStore) Find(code string) (*AttributionThreshold, bool) {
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

func (c *CachedAttributionThresholdStore) Save(item *AttributionThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionThresholdStore) List() []*AttributionThreshold {
	return c.Inner.List()
}

func NewCachedAttributionThresholdStore(inner AttributionThresholdStore, ttl int, clockValue clock.Clock) AttributionThresholdStore {
	return &CachedAttributionThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionThreshold](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionThresholdQuery selects attribution thresholds. Empty fields match all.
type AttributionThresholdQuery struct {
	Title      string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (a *AttributionThresholdQuery) Matches(item *AttributionThreshold) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.Minimum < a.MinMinimum {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionThresholdQuery) Apply(items []*AttributionThreshold) []*AttributionThreshold {
	matched := collections.Filter(items, func(candidate *AttributionThreshold) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionThresholds(store AttributionThresholdStore, query *AttributionThresholdQuery) []*AttributionThreshold {
	return query.Apply(store.List())
}

// AttributionThresholdFactor is one step of the attribution threshold calculation.
type AttributionThresholdFactor interface {
	Describe() string
	Adjust(item *AttributionThreshold, value float64) float64
}

type CapAttributionThresholdAdjuster struct {
	Cap float64
}

var _ AttributionThresholdFactor = (*CapAttributionThresholdAdjuster)(nil)

func (c *CapAttributionThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAttributionThresholdAdjuster) Adjust(item *AttributionThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type AttributionThresholdMinimumOffsetAdjuster struct {
	Weight float64
}

var _ AttributionThresholdFactor = (*AttributionThresholdMinimumOffsetAdjuster)(nil)

func (a *AttributionThresholdMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", a.Weight)
}

func (a *AttributionThresholdMinimumOffsetAdjuster) Adjust(item *AttributionThreshold, value float64) float64 {
	return value + item.Minimum*a.Weight
}

type MinimumAttributionThresholdAdjuster struct {
	Minimum float64
}

var _ AttributionThresholdFactor = (*MinimumAttributionThresholdAdjuster)(nil)

func (m *MinimumAttributionThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAttributionThresholdAdjuster) Adjust(item *AttributionThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedAttributionThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AttributionThresholdFactor = (*FlaggedAttributionThresholdAdjuster)(nil)

func (f *FlaggedAttributionThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAttributionThresholdAdjuster) Adjust(item *AttributionThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TitleAttributionThresholdAdjuster struct {
	Factors map[string]float64
}

var _ AttributionThresholdFactor = (*TitleAttributionThresholdAdjuster)(nil)

func (tata *TitleAttributionThresholdAdjuster) Describe() string {
	return "by title"
}

func (tata *TitleAttributionThresholdAdjuster) Adjust(item *AttributionThreshold, value float64) float64 {
	factor, ok := tata.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AttributionThresholdEngine runs the attribution threshold steps in order and keeps a trace of each.
type AttributionThresholdEngine struct {
	Steps   []AttributionThresholdFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionThresholdEngine) Price(item *AttributionThreshold) float64 {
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

func (a *AttributionThresholdEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionThresholdEngine) EvaluateAll(items []*AttributionThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAttributionThresholdEngine(flagsValue *flags.Registry) *AttributionThresholdEngine {
	return &AttributionThresholdEngine{
		Steps: []AttributionThresholdFactor{
			&CapAttributionThresholdAdjuster{Cap: 3259.0},
			&AttributionThresholdMinimumOffsetAdjuster{Weight: 0.36},
			&MinimumAttributionThresholdAdjuster{Minimum: 9.1},
			&FlaggedAttributionThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "attribution-threshold-legacy",
				Percent: -6.3,
			},
			&TitleAttributionThresholdAdjuster{Factors: map[string]float64{"online": 0.93, "south": 1.18}},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 6858.9,
	}
}

// AttributionThresholdView how screens and exports show a attribution threshold.
type AttributionThresholdView struct {
	CodeText    string
	TitleText   string
	Visible     string
	EndsAt      string
	Minimum     string
	StatusLabel string
}

func ToAttributionThresholdView(item *AttributionThreshold) *AttributionThresholdView {
	return &AttributionThresholdView{
		CodeText:    text.Truncate(item.Code, 40),
		TitleText:   item.Title,
		Visible:     fmt.Sprintf("%v", item.Visible),
		EndsAt:      strconv.Itoa(item.EndsAt),
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAttributionThresholdViews(items []*AttributionThreshold) []*AttributionThresholdView {
	views := []*AttributionThresholdView{}
	for _, item := range items {
		views = append(views, ToAttributionThresholdView(item))
	}
	return views
}

func SumAttributionThresholdView(view *AttributionThresholdView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedEndsAt) + parsedMinimum, nil
}

// AttributionThresholdManager moves attribution thresholds through their life cycle and keeps a journal of
// what it did.
type AttributionThresholdManager struct {
	Store     AttributionThresholdStore
	Validator *AttributionThresholdValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AttributionThresholdEngine
}

func (a *AttributionThresholdManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AttributionThresholdManager) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution threshold %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AttributionThresholdStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (a *AttributionThresholdManager) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution threshold %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AttributionThresholdStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (a *AttributionThresholdManager) Estimate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("attribution threshold %v not found", code)
	}
	result := a.Engine.Price(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AttributionThresholdManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewAttributionThresholdManager(store AttributionThresholdStore, clockValue clock.Clock, flagsValue *flags.Registry) *AttributionThresholdManager {
	return &AttributionThresholdManager{
		Store:     store,
		Validator: DefaultAttributionThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAttributionThresholdEngine(flagsValue),
	}
}

// AttributionThresholdBudgetFit counts how many amounts fit in a budget of 82657.0, in order.
func AttributionThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 82657.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AttributionThresholdSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func AttributionThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.92
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
