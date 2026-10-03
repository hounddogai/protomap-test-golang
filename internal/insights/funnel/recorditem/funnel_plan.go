package recorditem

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

// FunnelPlanStatus where a funnel plan is in its life cycle.
type FunnelPlanStatus string

const (
	FunnelPlanStatusRequested FunnelPlanStatus = "requested"
	FunnelPlanStatusGranted   FunnelPlanStatus = "granted"
	FunnelPlanStatusRevoked   FunnelPlanStatus = "revoked"
	FunnelPlanStatusExpired   FunnelPlanStatus = "expired"
)

// FunnelPlan is the record of a funnel plan and its current status.
type FunnelPlan struct {
	Code       string
	Label      string
	MarginRate float64
	Active     bool
	Brand      string
	Sequence   int
	Timezone   string
	Status     FunnelPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelPlan) IsTerminal() bool {
	switch f.Status {
	case FunnelPlanStatusExpired:
		return true
	}
	return false
}

func (f *FunnelPlan) CanMoveTo(next FunnelPlanStatus) bool {
	switch f.Status {
	case FunnelPlanStatusRequested:
		switch next {
		case FunnelPlanStatusRevoked:
			return true
		}
		return false
	case FunnelPlanStatusGranted:
		return next == FunnelPlanStatusExpired
	case FunnelPlanStatusRevoked:
		return next == FunnelPlanStatusExpired
	}
	return false
}

func (f *FunnelPlan) MoveTo(next FunnelPlanStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel plan %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FunnelPlan) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Label)
}

func (f *FunnelPlan) NetExposure() float64 {
	return math.Round((f.MarginRate-float64(f.Sequence))*100) / 100
}

func (f *FunnelPlan) Copy() *FunnelPlan {
	return &FunnelPlan{
		Code:       f.Code,
		Label:      f.Label,
		MarginRate: f.MarginRate,
		Active:     f.Active,
		Brand:      f.Brand,
		Sequence:   f.Sequence,
		Timezone:   f.Timezone,
		Status:     f.Status,
	}
}

func (f *FunnelPlan) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFunnelPlan starts a funnel plan in status requested.
func NewFunnelPlan(code string, label string) *FunnelPlan {
	return &FunnelPlan{
		Code:       code,
		Label:      label,
		MarginRate: 0.0,
		Active:     false,
		Brand:      "",
		Sequence:   0,
		Timezone:   "",
		Status:     FunnelPlanStatusRequested,
	}
}

// FunnelPlanRule is a rule a funnel plan must pass. Check returns its problems, or none.
type FunnelPlanRule interface {
	Check(item *FunnelPlan) []string
}

type FunnelPlanRequiredTimezoneRule struct {
	Message string
}

var _ FunnelPlanRule = (*FunnelPlanRequiredTimezoneRule)(nil)

func (f *FunnelPlanRequiredTimezoneRule) Check(item *FunnelPlan) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelPlanAllowedBrandRule struct {
	Allowed []string
}

var _ FunnelPlanRule = (*FunnelPlanAllowedBrandRule)(nil)

func (f *FunnelPlanAllowedBrandRule) Check(item *FunnelPlan) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Brand)) {
		return []string{fmt.Sprintf("brand %v is too long", item.Brand)}
	}
	return []string{}
}

type FunnelPlanRequiredCodeRule struct {
	Message string
}

var _ FunnelPlanRule = (*FunnelPlanRequiredCodeRule)(nil)

func (f *FunnelPlanRequiredCodeRule) Check(item *FunnelPlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FunnelPlanValidator runs every rule of a funnel plan.
type FunnelPlanValidator struct {
	Rules []FunnelPlanRule
}

func (f *FunnelPlanValidator) Validate(item *FunnelPlan) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FunnelPlanValidator) RequireValid(item *FunnelPlan) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelPlanValidator) ValidateAll(items []*FunnelPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelPlanValidator() *FunnelPlanValidator {
	return &FunnelPlanValidator{
		Rules: []FunnelPlanRule{
			&FunnelPlanRequiredTimezoneRule{Message: "funnel plan needs this field"},
			&FunnelPlanAllowedBrandRule{Allowed: []string{"fallback"}},
			&FunnelPlanRequiredCodeRule{Message: "funnel plan needs a value"},
		},
	}
}

// FunnelPlanStore keeps funnel plans by code.
type FunnelPlanStore interface {
	Find(code string) (*FunnelPlan, bool)
	Save(item *FunnelPlan)
	Remove(code string) bool
	List() []*FunnelPlan
}

// MemoryFunnelPlanStore keeps records in memory, in the order they were first saved.
type MemoryFunnelPlanStore struct {
	Items map[string]*FunnelPlan
	Order []string
}

var _ FunnelPlanStore = (*MemoryFunnelPlanStore)(nil)

func (m *MemoryFunnelPlanStore) Find(code string) (*FunnelPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelPlanStore) Save(item *FunnelPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelPlanStore) Remove(code string) bool {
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

func (m *MemoryFunnelPlanStore) List() []*FunnelPlan {
	out := []*FunnelPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelPlanStore() FunnelPlanStore {
	return &MemoryFunnelPlanStore{Items: map[string]*FunnelPlan{}, Order: []string{}}
}

// CachedFunnelPlanStore serves reads from a short-lived cache in front of another store.
type CachedFunnelPlanStore struct {
	Inner  FunnelPlanStore
	Cache  *cache.TTLCache[*FunnelPlan]
	Hits   int
	Misses int
}

var _ FunnelPlanStore = (*CachedFunnelPlanStore)(nil)

func (c *CachedFunnelPlanStore) Find(code string) (*FunnelPlan, bool) {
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

func (c *CachedFunnelPlanStore) Save(item *FunnelPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelPlanStore) List() []*FunnelPlan {
	return c.Inner.List()
}

func NewCachedFunnelPlanStore(inner FunnelPlanStore, ttl int, clockValue clock.Clock) FunnelPlanStore {
	return &CachedFunnelPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelPlan](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelPlanQuery selects funnel plans. Empty fields match all.
type FunnelPlanQuery struct {
	Label         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (f *FunnelPlanQuery) Matches(item *FunnelPlan) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.MarginRate < f.MinMarginRate {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelPlanQuery) Apply(items []*FunnelPlan) []*FunnelPlan {
	matched := collections.Filter(items, func(candidate *FunnelPlan) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelPlans(store FunnelPlanStore, query *FunnelPlanQuery) []*FunnelPlan {
	return query.Apply(store.List())
}

// FunnelPlanView how screens and exports show a funnel plan.
type FunnelPlanView struct {
	CodeText     string
	LabelText    string
	MarginRate   string
	ActiveText   string
	BrandText    string
	SequenceText string
	TimezoneText string
	StatusLabel  string
}

func ToFunnelPlanView(item *FunnelPlan) *FunnelPlanView {
	return &FunnelPlanView{
		CodeText:     item.Code,
		LabelText:    text.Truncate(item.Label, 64),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		ActiveText:   fmt.Sprintf("%v", item.Active),
		BrandText:    item.Brand,
		SequenceText: strconv.Itoa(item.Sequence),
		TimezoneText: text.Truncate(item.Timezone, 40),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelPlanViews(items []*FunnelPlan) []*FunnelPlanView {
	views := []*FunnelPlanView{}
	for _, item := range items {
		views = append(views, ToFunnelPlanView(item))
	}
	return views
}

func SumFunnelPlanView(view *FunnelPlanView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return parsedMarginRate + float64(parsedSequence), nil
}

// FunnelPlanCoordinator moves funnel plans through their life cycle and keeps a journal of what it did.
type FunnelPlanCoordinator struct {
	Store     FunnelPlanStore
	Validator *FunnelPlanValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FunnelPlanCoordinator) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FunnelPlanCoordinator) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel plan %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FunnelPlanStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (f *FunnelPlanCoordinator) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel plan %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FunnelPlanStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (f *FunnelPlanCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFunnelPlanCoordinator(store FunnelPlanStore, clockValue clock.Clock) *FunnelPlanCoordinator {
	return &FunnelPlanCoordinator{
		Store:     store,
		Validator: DefaultFunnelPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeFunnelPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FunnelPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.27
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
