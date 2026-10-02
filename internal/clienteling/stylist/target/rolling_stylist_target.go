// Package target holds the rolling stylist target records of clienteling's stylist work, and the rules,
// stores, and calculations around them.
package target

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

// RollingStylistTargetStatus where a rolling stylist target is in its life cycle.
type RollingStylistTargetStatus string

const (
	RollingStylistTargetStatusProposed  RollingStylistTargetStatus = "proposed"
	RollingStylistTargetStatusApproved  RollingStylistTargetStatus = "approved"
	RollingStylistTargetStatusRejected  RollingStylistTargetStatus = "rejected"
	RollingStylistTargetStatusWithdrawn RollingStylistTargetStatus = "withdrawn"
)

// RollingStylistTarget is a rolling stylist target. Its code is unique within a tenant.
type RollingStylistTarget struct {
	Code            string
	Name            string
	Tags            []string
	PromoCode       string
	DurationMinutes int
	Brand           string
	WindowDays      int
	UnitPrice       float64
	Phone           string
	Status          RollingStylistTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingStylistTarget) IsTerminal() bool {
	switch r.Status {
	case RollingStylistTargetStatusWithdrawn:
		return true
	}
	return false
}

func (r *RollingStylistTarget) CanMoveTo(next RollingStylistTargetStatus) bool {
	switch r.Status {
	case RollingStylistTargetStatusProposed:
		switch next {
		case RollingStylistTargetStatusRejected, RollingStylistTargetStatusWithdrawn:
			return true
		}
		return false
	case RollingStylistTargetStatusApproved:
		return next == RollingStylistTargetStatusRejected || next == RollingStylistTargetStatusWithdrawn
	case RollingStylistTargetStatusRejected:
		switch next {
		case RollingStylistTargetStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RollingStylistTarget) MoveTo(next RollingStylistTargetStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling stylist target %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingStylistTarget) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RollingStylistTarget) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RollingStylistTarget) AdjustedTotal() float64 {
	return math.Round((r.UnitPrice-float64(r.DurationMinutes))*100) / 100
}

func (r *RollingStylistTarget) Copy() *RollingStylistTarget {
	return &RollingStylistTarget{
		Code:            r.Code,
		Name:            r.Name,
		Tags:            r.Tags,
		PromoCode:       r.PromoCode,
		DurationMinutes: r.DurationMinutes,
		Brand:           r.Brand,
		WindowDays:      r.WindowDays,
		UnitPrice:       r.UnitPrice,
		Phone:           r.Phone,
		Status:          r.Status,
	}
}

func (r *RollingStylistTarget) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRollingStylistTarget starts a rolling stylist target in status proposed.
func NewRollingStylistTarget(code string, name string) *RollingStylistTarget {
	return &RollingStylistTarget{
		Code:            code,
		Name:            name,
		Tags:            []string{},
		PromoCode:       "",
		DurationMinutes: 0,
		Brand:           "",
		WindowDays:      0,
		UnitPrice:       0.0,
		Phone:           "",
		Status:          RollingStylistTargetStatusProposed,
	}
}

// RollingStylistTargetRule is a rule a rolling stylist target must pass. Check returns its problems, or none.
type RollingStylistTargetRule interface {
	Check(item *RollingStylistTarget) []string
}

type RollingStylistTargetRequiredCodeRule struct {
	Message string
}

var _ RollingStylistTargetRule = (*RollingStylistTargetRequiredCodeRule)(nil)

func (r *RollingStylistTargetRequiredCodeRule) Check(item *RollingStylistTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingStylistTargetDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ RollingStylistTargetRule = (*RollingStylistTargetDurationMinutesRangeRule)(nil)

func (r *RollingStylistTargetDurationMinutesRangeRule) Check(item *RollingStylistTarget) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, r.Max))
	}
	return problems
}

type RollingStylistTargetPromoCodeLengthRule struct {
	MaxLength int
}

var _ RollingStylistTargetRule = (*RollingStylistTargetPromoCodeLengthRule)(nil)

func (r *RollingStylistTargetPromoCodeLengthRule) Check(item *RollingStylistTarget) []string {
	size := len(item.PromoCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingStylistTargetRequiredPromoCodeRule struct {
	Message string
}

var _ RollingStylistTargetRule = (*RollingStylistTargetRequiredPromoCodeRule)(nil)

func (r *RollingStylistTargetRequiredPromoCodeRule) Check(item *RollingStylistTarget) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingStylistTargetRequiredBrandRule struct {
	Message string
}

var _ RollingStylistTargetRule = (*RollingStylistTargetRequiredBrandRule)(nil)

func (r *RollingStylistTargetRequiredBrandRule) Check(item *RollingStylistTarget) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingStylistTargetCodePrefixRule struct {
	Prefix string
}

var _ RollingStylistTargetRule = (*RollingStylistTargetCodePrefixRule)(nil)

func (r *RollingStylistTargetCodePrefixRule) Check(item *RollingStylistTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RollingStylistTargetValidator runs every rule of a rolling stylist target.
type RollingStylistTargetValidator struct {
	Rules []RollingStylistTargetRule
}

func (r *RollingStylistTargetValidator) Validate(item *RollingStylistTarget) []string {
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

func (r *RollingStylistTargetValidator) RequireValid(item *RollingStylistTarget) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingStylistTargetValidator) ValidateAll(items []*RollingStylistTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingStylistTargetValidator() *RollingStylistTargetValidator {
	return &RollingStylistTargetValidator{
		Rules: []RollingStylistTargetRule{
			&RollingStylistTargetRequiredCodeRule{Message: "rolling stylist target needs an entry"},
			&RollingStylistTargetDurationMinutesRangeRule{Min: 120, Max: 255},
			&RollingStylistTargetPromoCodeLengthRule{MaxLength: 64},
			&RollingStylistTargetRequiredPromoCodeRule{Message: "rolling stylist target needs a value"},
			&RollingStylistTargetRequiredBrandRule{Message: "rolling stylist target needs this field"},
			&RollingStylistTargetCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// RollingStylistTargetStore keeps rolling stylist targets by code.
type RollingStylistTargetStore interface {
	Find(code string) (*RollingStylistTarget, bool)
	Save(item *RollingStylistTarget)
	Remove(code string) bool
	List() []*RollingStylistTarget
}

// MemoryRollingStylistTargetStore keeps records in memory, in the order they were first saved.
type MemoryRollingStylistTargetStore struct {
	Items map[string]*RollingStylistTarget
	Order []string
}

var _ RollingStylistTargetStore = (*MemoryRollingStylistTargetStore)(nil)

func (m *MemoryRollingStylistTargetStore) Find(code string) (*RollingStylistTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingStylistTargetStore) Save(item *RollingStylistTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingStylistTargetStore) Remove(code string) bool {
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

func (m *MemoryRollingStylistTargetStore) List() []*RollingStylistTarget {
	out := []*RollingStylistTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingStylistTargetStore() RollingStylistTargetStore {
	return &MemoryRollingStylistTargetStore{Items: map[string]*RollingStylistTarget{}, Order: []string{}}
}

// CachedRollingStylistTargetStore serves reads from a short-lived cache in front of another store.
type CachedRollingStylistTargetStore struct {
	Inner  RollingStylistTargetStore
	Cache  *cache.TTLCache[*RollingStylistTarget]
	Hits   int
	Misses int
}

var _ RollingStylistTargetStore = (*CachedRollingStylistTargetStore)(nil)

func (c *CachedRollingStylistTargetStore) Find(code string) (*RollingStylistTarget, bool) {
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

func (c *CachedRollingStylistTargetStore) Save(item *RollingStylistTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingStylistTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingStylistTargetStore) List() []*RollingStylistTarget {
	return c.Inner.List()
}

func NewCachedRollingStylistTargetStore(inner RollingStylistTargetStore, ttl int, clockValue clock.Clock) RollingStylistTargetStore {
	return &CachedRollingStylistTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingStylistTarget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingStylistTargetQuery selects rolling stylist targets. Empty fields match all.
type RollingStylistTargetQuery struct {
	Name               string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (r *RollingStylistTargetQuery) Matches(item *RollingStylistTarget) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.DurationMinutes < r.MinDurationMinutes {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingStylistTargetQuery) Apply(items []*RollingStylistTarget) []*RollingStylistTarget {
	matched := collections.Filter(items, func(candidate *RollingStylistTarget) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingStylistTargets(store RollingStylistTargetStore, query *RollingStylistTargetQuery) []*RollingStylistTarget {
	return query.Apply(store.List())
}

// RollingStylistTargetStep is one step of the rolling stylist target calculation.
type RollingStylistTargetStep interface {
	Describe() string
	Adjust(item *RollingStylistTarget, value float64) float64
}

type NameRollingStylistTargetAdjuster struct {
	Factors map[string]float64
}

var _ RollingStylistTargetStep = (*NameRollingStylistTargetAdjuster)(nil)

func (n *NameRollingStylistTargetAdjuster) Describe() string {
	return "by name"
}

func (n *NameRollingStylistTargetAdjuster) Adjust(item *RollingStylistTarget, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentRollingStylistTargetAdjuster struct {
	Percent float64
}

var _ RollingStylistTargetStep = (*PercentRollingStylistTargetAdjuster)(nil)

func (p *PercentRollingStylistTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingStylistTargetAdjuster) Adjust(item *RollingStylistTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RollingStylistTargetWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ RollingStylistTargetStep = (*RollingStylistTargetWindowDaysOffsetAdjuster)(nil)

func (r *RollingStylistTargetWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", r.Weight)
}

func (r *RollingStylistTargetWindowDaysOffsetAdjuster) Adjust(item *RollingStylistTarget, value float64) float64 {
	return value + float64(item.WindowDays)*r.Weight
}

type CapRollingStylistTargetAdjuster struct {
	Cap float64
}

var _ RollingStylistTargetStep = (*CapRollingStylistTargetAdjuster)(nil)

func (c *CapRollingStylistTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingStylistTargetAdjuster) Adjust(item *RollingStylistTarget, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumRollingStylistTargetAdjuster struct {
	Minimum float64
}

var _ RollingStylistTargetStep = (*MinimumRollingStylistTargetAdjuster)(nil)

func (m *MinimumRollingStylistTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRollingStylistTargetAdjuster) Adjust(item *RollingStylistTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// RollingStylistTargetEngine runs the rolling stylist target steps in order and keeps a trace of each.
type RollingStylistTargetEngine struct {
	Steps   []RollingStylistTargetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingStylistTargetEngine) Evaluate(item *RollingStylistTarget) float64 {
	current := item.AdjustedTotal()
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

func (r *RollingStylistTargetEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingStylistTargetEngine) EvaluateAll(items []*RollingStylistTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRollingStylistTargetEngine() *RollingStylistTargetEngine {
	return &RollingStylistTargetEngine{
		Steps: []RollingStylistTargetStep{
			&NameRollingStylistTargetAdjuster{Factors: map[string]float64{"west": 1.02, "north": 1.14}},
			&PercentRollingStylistTargetAdjuster{Percent: -14.1},
			&RollingStylistTargetWindowDaysOffsetAdjuster{Weight: 1.02},
			&CapRollingStylistTargetAdjuster{Cap: 23641.0},
			&MinimumRollingStylistTargetAdjuster{Minimum: 10.8},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 53373.3,
	}
}

// RollingStylistTargetView how screens and exports show a rolling stylist target.
type RollingStylistTargetView struct {
	Code                string
	Name                string
	PromoCodeText       string
	DurationMinutesText string
	BrandText           string
	WindowDays          string
	UnitPrice           string
	PhoneText           string
	StatusLabel         string
}

func ToRollingStylistTargetView(item *RollingStylistTarget) *RollingStylistTargetView {
	return &RollingStylistTargetView{
		Code:                item.Code,
		Name:                item.Name,
		PromoCodeText:       item.PromoCode,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		BrandText:           item.Brand,
		WindowDays:          strconv.Itoa(item.WindowDays),
		UnitPrice:           strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		PhoneText:           item.Phone,
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToRollingStylistTargetViews(items []*RollingStylistTarget) []*RollingStylistTargetView {
	views := []*RollingStylistTargetView{}
	for _, item := range items {
		views = append(views, ToRollingStylistTargetView(item))
	}
	return views
}

func SumRollingStylistTargetView(view *RollingStylistTargetView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedDurationMinutes) + float64(parsedWindowDays) + parsedUnitPrice, nil
}

// RollingStylistTargetCoordinator moves rolling stylist targets through their life cycle and keeps a journal
// of what it did.
type RollingStylistTargetCoordinator struct {
	Store     RollingStylistTargetStore
	Validator *RollingStylistTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RollingStylistTargetEngine
}

func (r *RollingStylistTargetCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingStylistTargetCoordinator) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling stylist target %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingStylistTargetStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *RollingStylistTargetCoordinator) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling stylist target %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingStylistTargetStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *RollingStylistTargetCoordinator) Quote(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rolling stylist target %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RollingStylistTargetCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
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

func NewRollingStylistTargetCoordinator(store RollingStylistTargetStore, clockValue clock.Clock) *RollingStylistTargetCoordinator {
	return &RollingStylistTargetCoordinator{
		Store:     store,
		Validator: DefaultRollingStylistTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRollingStylistTargetEngine(),
	}
}

func RollingStylistTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyRollingStylistTarget names the band a rolling stylist target score falls in.
func ClassifyRollingStylistTarget(score float64) string {
	if score < 17.3 {
		return "ok"
	}
	if score < 28.5 {
		return "medium"
	}
	if score < 72.2 {
		return "minimal"
	}
	if score < 95.4 {
		return "critical"
	}
	return "low"
}

func RollingStylistTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// NormalizeRollingStylistTargetCode puts a rolling stylist target code in its canonical RST- form.
func NormalizeRollingStylistTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RST-") {
		return clean
	}
	return fmt.Sprintf("RST-%v", strings.ReplaceAll(clean, " ", "-"))
}
