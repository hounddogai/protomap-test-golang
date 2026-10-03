// Package plan holds the fee plan records of marketplace's fee work, and the rules, stores, and calculations
// around them.
package plan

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

// FeePlanStatus where a fee plan is in its life cycle.
type FeePlanStatus string

const (
	FeePlanStatusCreated   FeePlanStatus = "created"
	FeePlanStatusValidated FeePlanStatus = "validated"
	FeePlanStatusPublished FeePlanStatus = "published"
	FeePlanStatusRetired   FeePlanStatus = "retired"
)

// FeePlan is a fee plan as the fee team keeps it.
type FeePlan struct {
	Code            string
	Name            string
	DiscountRate    float64
	Checksum        string
	Description     string
	DurationMinutes int
	Status          FeePlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeePlan) IsTerminal() bool {
	switch f.Status {
	case FeePlanStatusRetired:
		return true
	}
	return false
}

func (f *FeePlan) CanMoveTo(next FeePlanStatus) bool {
	switch f.Status {
	case FeePlanStatusCreated:
		return next == FeePlanStatusValidated || next == FeePlanStatusPublished
	case FeePlanStatusValidated:
		switch next {
		case FeePlanStatusPublished:
			return true
		}
		return false
	case FeePlanStatusPublished:
		switch next {
		case FeePlanStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (f *FeePlan) MoveTo(next FeePlanStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee plan %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeePlan) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Name)
}

func (f *FeePlan) AdjustedLoad() float64 {
	return math.Round((float64(f.DurationMinutes)+f.DiscountRate)*100) / 100
}

func (f *FeePlan) Copy() *FeePlan {
	return &FeePlan{
		Code:            f.Code,
		Name:            f.Name,
		DiscountRate:    f.DiscountRate,
		Checksum:        f.Checksum,
		Description:     f.Description,
		DurationMinutes: f.DurationMinutes,
		Status:          f.Status,
	}
}

func (f *FeePlan) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFeePlan starts a fee plan in status created.
func NewFeePlan(code string, name string) *FeePlan {
	return &FeePlan{
		Code:            code,
		Name:            name,
		DiscountRate:    0.0,
		Checksum:        "",
		Description:     "",
		DurationMinutes: 0,
		Status:          FeePlanStatusCreated,
	}
}

// FeePlanRule is a rule a fee plan must pass. Check returns its problems, or none.
type FeePlanRule interface {
	Check(item *FeePlan) []string
}

type FeePlanDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ FeePlanRule = (*FeePlanDiscountRateRangeRule)(nil)

func (f *FeePlanDiscountRateRangeRule) Check(item *FeePlan) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, f.Max))
	}
	return problems
}

type FeePlanRequiredChecksumRule struct {
	Message string
}

var _ FeePlanRule = (*FeePlanRequiredChecksumRule)(nil)

func (f *FeePlanRequiredChecksumRule) Check(item *FeePlan) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeePlanAllowedNameRule struct {
	Allowed []string
}

var _ FeePlanRule = (*FeePlanAllowedNameRule)(nil)

func (f *FeePlanAllowedNameRule) Check(item *FeePlan) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is above maximum", item.Name)}
	}
	return []string{}
}

type FeePlanRequiredNameRule struct {
	Message string
}

var _ FeePlanRule = (*FeePlanRequiredNameRule)(nil)

func (f *FeePlanRequiredNameRule) Check(item *FeePlan) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeePlanChecksumLengthRule struct {
	MaxLength int
}

var _ FeePlanRule = (*FeePlanChecksumLengthRule)(nil)

func (f *FeePlanChecksumLengthRule) Check(item *FeePlan) []string {
	size := len(item.Checksum)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FeePlanValidator runs every rule of a fee plan.
type FeePlanValidator struct {
	Rules []FeePlanRule
}

func (f *FeePlanValidator) Validate(item *FeePlan) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FeePlanValidator) RequireValid(item *FeePlan) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeePlanValidator) ValidateAll(items []*FeePlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeePlanValidator() *FeePlanValidator {
	return &FeePlanValidator{
		Rules: []FeePlanRule{
			&FeePlanDiscountRateRangeRule{Min: 7.5, Max: 4264.5},
			&FeePlanRequiredChecksumRule{Message: "fee plan needs an entry"},
			&FeePlanAllowedNameRule{Allowed: []string{"default", "capped", "manual"}},
			&FeePlanRequiredNameRule{Message: "fee plan needs an entry"},
			&FeePlanChecksumLengthRule{MaxLength: 1000},
		},
	}
}

// FeePlanStore keeps fee plans by code.
type FeePlanStore interface {
	Find(code string) (*FeePlan, bool)
	Save(item *FeePlan)
	Remove(code string) bool
	List() []*FeePlan
}

// MemoryFeePlanStore keeps records in memory, in the order they were first saved.
type MemoryFeePlanStore struct {
	Items map[string]*FeePlan
	Order []string
}

var _ FeePlanStore = (*MemoryFeePlanStore)(nil)

func (m *MemoryFeePlanStore) Find(code string) (*FeePlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeePlanStore) Save(item *FeePlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeePlanStore) Remove(code string) bool {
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

func (m *MemoryFeePlanStore) List() []*FeePlan {
	out := []*FeePlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeePlanStore() FeePlanStore {
	return &MemoryFeePlanStore{Items: map[string]*FeePlan{}, Order: []string{}}
}

// CachedFeePlanStore serves reads from a short-lived cache in front of another store.
type CachedFeePlanStore struct {
	Inner  FeePlanStore
	Cache  *cache.TTLCache[*FeePlan]
	Hits   int
	Misses int
}

var _ FeePlanStore = (*CachedFeePlanStore)(nil)

func (c *CachedFeePlanStore) Find(code string) (*FeePlan, bool) {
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

func (c *CachedFeePlanStore) Save(item *FeePlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeePlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeePlanStore) List() []*FeePlan {
	return c.Inner.List()
}

func NewCachedFeePlanStore(inner FeePlanStore, ttl int, clockValue clock.Clock) FeePlanStore {
	return &CachedFeePlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeePlan](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeePlanQuery selects fee plans. Empty fields match all.
type FeePlanQuery struct {
	Name            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (f *FeePlanQuery) Matches(item *FeePlan) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.DiscountRate < f.MinDiscountRate {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeePlanQuery) Apply(items []*FeePlan) []*FeePlan {
	matched := collections.Filter(items, func(candidate *FeePlan) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeePlans(store FeePlanStore, query *FeePlanQuery) []*FeePlan {
	return query.Apply(store.List())
}

// FeePlanView how screens and exports show a fee plan.
type FeePlanView struct {
	Code            string
	Name            string
	DiscountRate    string
	Checksum        string
	DescriptionText string
	DurationMinutes string
	StatusLabel     string
}

func ToFeePlanView(item *FeePlan) *FeePlanView {
	return &FeePlanView{
		Code:            item.Code,
		Name:            item.Name,
		DiscountRate:    strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Checksum:        item.Checksum,
		DescriptionText: item.Description,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToFeePlanViews(items []*FeePlan) []*FeePlanView {
	views := []*FeePlanView{}
	for _, item := range items {
		views = append(views, ToFeePlanView(item))
	}
	return views
}

func SumFeePlanView(view *FeePlanView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedDiscountRate + float64(parsedDurationMinutes), nil
}

// FeePlanWorkflow moves fee plans through their life cycle and keeps a journal of what it did.
type FeePlanWorkflow struct {
	Store     FeePlanStore
	Validator *FeePlanValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FeePlanWorkflow) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FeePlanWorkflow) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee plan %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FeePlanStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (f *FeePlanWorkflow) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee plan %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FeePlanStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (f *FeePlanWorkflow) Sweep(cutoff int) int {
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

func NewFeePlanWorkflow(store FeePlanStore, clockValue clock.Clock) *FeePlanWorkflow {
	return &FeePlanWorkflow{
		Store:     store,
		Validator: DefaultFeePlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func FeePlanBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// FeePlanBudgetFit counts how many amounts fit in a budget of 8648.0, in order.
func FeePlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 8648.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeFeePlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
