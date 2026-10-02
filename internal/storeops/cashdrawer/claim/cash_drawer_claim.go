// Package claim holds the cash drawer claim records of storeops's cash drawer work, and the rules, stores,
// and calculations around them.
package claim

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CashDrawerClaimStatus where a cash drawer claim is in its life cycle.
type CashDrawerClaimStatus string

const (
	CashDrawerClaimStatusPlanned    CashDrawerClaimStatus = "planned"
	CashDrawerClaimStatusScheduled  CashDrawerClaimStatus = "scheduled"
	CashDrawerClaimStatusInProgress CashDrawerClaimStatus = "in_progress"
	CashDrawerClaimStatusCompleted  CashDrawerClaimStatus = "completed"
	CashDrawerClaimStatusCancelled  CashDrawerClaimStatus = "cancelled"
)

// CashDrawerClaim is the record of a cash drawer claim and its current status.
type CashDrawerClaim struct {
	Code         string
	Name         string
	Quantity     int
	Locale       string
	ContactEmail string
	ShelfCode    string
	Version      int
	Limit        int
	Timezone     string
	StoreID      string
	Discount     float64
	Status       CashDrawerClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerClaim) IsTerminal() bool {
	switch c.Status {
	case CashDrawerClaimStatusCancelled:
		return true
	}
	return false
}

func (c *CashDrawerClaim) CanMoveTo(next CashDrawerClaimStatus) bool {
	switch c.Status {
	case CashDrawerClaimStatusPlanned:
		return next == CashDrawerClaimStatusScheduled || next == CashDrawerClaimStatusCompleted
	case CashDrawerClaimStatusScheduled:
		return next == CashDrawerClaimStatusCompleted
	case CashDrawerClaimStatusInProgress:
		switch next {
		case CashDrawerClaimStatusCompleted, CashDrawerClaimStatusCancelled:
			return true
		}
		return false
	case CashDrawerClaimStatusCompleted:
		switch next {
		case CashDrawerClaimStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CashDrawerClaim) MoveTo(next CashDrawerClaimStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer claim %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Version += 1
	return nil
}

func (c *CashDrawerClaim) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *CashDrawerClaim) ProjectedTotal() float64 {
	return math.Round((c.Discount+float64(c.Limit))*100) / 100
}

func (c *CashDrawerClaim) Copy() *CashDrawerClaim {
	return &CashDrawerClaim{
		Code:         c.Code,
		Name:         c.Name,
		Quantity:     c.Quantity,
		Locale:       c.Locale,
		ContactEmail: c.ContactEmail,
		ShelfCode:    c.ShelfCode,
		Version:      c.Version,
		Limit:        c.Limit,
		Timezone:     c.Timezone,
		StoreID:      c.StoreID,
		Discount:     c.Discount,
		Status:       c.Status,
	}
}

func (c *CashDrawerClaim) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewCashDrawerClaim starts a cash drawer claim in status planned.
func NewCashDrawerClaim(code string, name string) *CashDrawerClaim {
	return &CashDrawerClaim{
		Code:         code,
		Name:         name,
		Quantity:     0,
		Locale:       "",
		ContactEmail: "",
		ShelfCode:    "",
		Version:      0,
		Limit:        0,
		Timezone:     "",
		StoreID:      "",
		Discount:     0.0,
		Status:       CashDrawerClaimStatusPlanned,
	}
}

// CashDrawerClaimRule is a rule a cash drawer claim must pass. Check returns its problems, or none.
type CashDrawerClaimRule interface {
	Check(item *CashDrawerClaim) []string
}

type CashDrawerClaimRequiredCodeRule struct {
	Message string
}

var _ CashDrawerClaimRule = (*CashDrawerClaimRequiredCodeRule)(nil)

func (c *CashDrawerClaimRequiredCodeRule) Check(item *CashDrawerClaim) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerClaimQuantityRangeRule struct {
	Min int
	Max int
}

var _ CashDrawerClaimRule = (*CashDrawerClaimQuantityRangeRule)(nil)

func (c *CashDrawerClaimQuantityRangeRule) Check(item *CashDrawerClaim) []string {
	value := item.Quantity
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CashDrawerClaimCodeLengthRule struct {
	MaxLength int
}

var _ CashDrawerClaimRule = (*CashDrawerClaimCodeLengthRule)(nil)

func (c *CashDrawerClaimCodeLengthRule) Check(item *CashDrawerClaim) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CashDrawerClaimValidator runs every rule of a cash drawer claim.
type CashDrawerClaimValidator struct {
	Rules []CashDrawerClaimRule
}

func (c *CashDrawerClaimValidator) Validate(item *CashDrawerClaim) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CashDrawerClaimValidator) RequireValid(item *CashDrawerClaim) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerClaimValidator) ValidateAll(items []*CashDrawerClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerClaimValidator() *CashDrawerClaimValidator {
	return &CashDrawerClaimValidator{
		Rules: []CashDrawerClaimRule{
			&CashDrawerClaimRequiredCodeRule{Message: "cash drawer claim needs a value"},
			&CashDrawerClaimQuantityRangeRule{Min: 80, Max: 86400},
			&CashDrawerClaimCodeLengthRule{MaxLength: 32},
		},
	}
}

// CashDrawerClaimStore keeps cash drawer claims by code.
type CashDrawerClaimStore interface {
	Find(code string) (*CashDrawerClaim, bool)
	Save(item *CashDrawerClaim)
	Remove(code string) bool
	List() []*CashDrawerClaim
}

// MemoryCashDrawerClaimStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerClaimStore struct {
	Items map[string]*CashDrawerClaim
	Order []string
}

var _ CashDrawerClaimStore = (*MemoryCashDrawerClaimStore)(nil)

func (m *MemoryCashDrawerClaimStore) Find(code string) (*CashDrawerClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerClaimStore) Save(item *CashDrawerClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerClaimStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerClaimStore) List() []*CashDrawerClaim {
	out := []*CashDrawerClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerClaimStore() CashDrawerClaimStore {
	return &MemoryCashDrawerClaimStore{Items: map[string]*CashDrawerClaim{}, Order: []string{}}
}

// CachedCashDrawerClaimStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerClaimStore struct {
	Inner  CashDrawerClaimStore
	Cache  *cache.TTLCache[*CashDrawerClaim]
	Hits   int
	Misses int
}

var _ CashDrawerClaimStore = (*CachedCashDrawerClaimStore)(nil)

func (c *CachedCashDrawerClaimStore) Find(code string) (*CashDrawerClaim, bool) {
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

func (c *CachedCashDrawerClaimStore) Save(item *CashDrawerClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerClaimStore) List() []*CashDrawerClaim {
	return c.Inner.List()
}

func NewCachedCashDrawerClaimStore(inner CashDrawerClaimStore, ttl int, clockValue clock.Clock) CashDrawerClaimStore {
	return &CachedCashDrawerClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerClaim](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerClaimQuery selects cash drawer claims. Empty fields match all.
type CashDrawerClaimQuery struct {
	Locale      string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (c *CashDrawerClaimQuery) Matches(item *CashDrawerClaim) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.Quantity < c.MinQuantity {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerClaimQuery) Apply(items []*CashDrawerClaim) []*CashDrawerClaim {
	matched := collections.Filter(items, func(candidate *CashDrawerClaim) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerClaims(store CashDrawerClaimStore, query *CashDrawerClaimQuery) []*CashDrawerClaim {
	return query.Apply(store.List())
}

// CashDrawerClaimStep is one step of the cash drawer claim calculation.
type CashDrawerClaimStep interface {
	Describe() string
	Adjust(item *CashDrawerClaim, value float64) float64
}

type RoundingCashDrawerClaimAdjuster struct {
	Step float64
}

var _ CashDrawerClaimStep = (*RoundingCashDrawerClaimAdjuster)(nil)

func (r *RoundingCashDrawerClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCashDrawerClaimAdjuster) Adjust(item *CashDrawerClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CashDrawerClaimQuantityOffsetAdjuster struct {
	Weight float64
}

var _ CashDrawerClaimStep = (*CashDrawerClaimQuantityOffsetAdjuster)(nil)

func (c *CashDrawerClaimQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", c.Weight)
}

func (c *CashDrawerClaimQuantityOffsetAdjuster) Adjust(item *CashDrawerClaim, value float64) float64 {
	return value + float64(item.Quantity)*c.Weight
}

type TieredCashDrawerClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CashDrawerClaimStep = (*TieredCashDrawerClaimAdjuster)(nil)

func (tcdca *TieredCashDrawerClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcdca.Bounds))
}

func (tcdca *TieredCashDrawerClaimAdjuster) Adjust(item *CashDrawerClaim, value float64) float64 {
	for index := range len(tcdca.Bounds) {
		if value <= tcdca.Bounds[index] && index < len(tcdca.Rates) {
			return value * tcdca.Rates[index]
		}
	}
	return value
}

type FlaggedCashDrawerClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CashDrawerClaimStep = (*FlaggedCashDrawerClaimAdjuster)(nil)

func (f *FlaggedCashDrawerClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCashDrawerClaimAdjuster) Adjust(item *CashDrawerClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapCashDrawerClaimAdjuster struct {
	Cap float64
}

var _ CashDrawerClaimStep = (*CapCashDrawerClaimAdjuster)(nil)

func (c *CapCashDrawerClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCashDrawerClaimAdjuster) Adjust(item *CashDrawerClaim, value float64) float64 {
	return min(value, c.Cap)
}

// CashDrawerClaimEngine runs the cash drawer claim steps in order and keeps a trace of each.
type CashDrawerClaimEngine struct {
	Steps   []CashDrawerClaimStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerClaimEngine) Price(item *CashDrawerClaim) float64 {
	current := item.ProjectedTotal()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CashDrawerClaimEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerClaimEngine) EvaluateAll(items []*CashDrawerClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCashDrawerClaimEngine(flagsValue *flags.Registry) *CashDrawerClaimEngine {
	return &CashDrawerClaimEngine{
		Steps: []CashDrawerClaimStep{
			&RoundingCashDrawerClaimAdjuster{Step: 1.0},
			&CashDrawerClaimQuantityOffsetAdjuster{Weight: 1.58},
			&TieredCashDrawerClaimAdjuster{
				Bounds: []float64{2285.0, 4185.0, 5588.0, 8407.0},
				Rates:  []float64{0.98, 0.96, 0.91, 0.84},
			},
			&FlaggedCashDrawerClaimAdjuster{Flags: flagsValue, Flag: "cash-drawer-claim-tiered", Percent: -7.3},
			&CapCashDrawerClaimAdjuster{Cap: 26744.0},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 97484.4,
	}
}

// CashDrawerClaimView how screens and exports show a cash drawer claim.
type CashDrawerClaimView struct {
	CodeText         string
	Name             string
	QuantityText     string
	Locale           string
	ContactEmailText string
	ShelfCode        string
	Version          string
	Limit            string
	Timezone         string
	StoreIDText      string
	Discount         string
	StatusLabel      string
}

func ToCashDrawerClaimView(item *CashDrawerClaim) *CashDrawerClaimView {
	return &CashDrawerClaimView{
		CodeText:         item.Code,
		Name:             item.Name,
		QuantityText:     strconv.Itoa(item.Quantity),
		Locale:           text.Truncate(item.Locale, 120),
		ContactEmailText: text.Truncate(item.ContactEmail, 64),
		ShelfCode:        item.ShelfCode,
		Version:          strconv.Itoa(item.Version),
		Limit:            strconv.Itoa(item.Limit),
		Timezone:         item.Timezone,
		StoreIDText:      item.StoreID,
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerClaimViews(items []*CashDrawerClaim) []*CashDrawerClaimView {
	views := []*CashDrawerClaimView{}
	for _, item := range items {
		views = append(views, ToCashDrawerClaimView(item))
	}
	return views
}

func SumCashDrawerClaimView(view *CashDrawerClaimView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedQuantity) + float64(parsedVersion) + float64(parsedLimit), nil
}

// CashDrawerClaimWorkflow moves cash drawer claims through their life cycle and keeps a journal of what it
// did.
type CashDrawerClaimWorkflow struct {
	Store     CashDrawerClaimStore
	Validator *CashDrawerClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CashDrawerClaimEngine
}

func (c *CashDrawerClaimWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CashDrawerClaimWorkflow) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer claim %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CashDrawerClaimStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *CashDrawerClaimWorkflow) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer claim %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CashDrawerClaimStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *CashDrawerClaimWorkflow) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cash drawer claim %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CashDrawerClaimWorkflow) ReviewStale(cutoff int) int {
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

func NewCashDrawerClaimWorkflow(store CashDrawerClaimStore, clockValue clock.Clock, flagsValue *flags.Registry) *CashDrawerClaimWorkflow {
	return &CashDrawerClaimWorkflow{
		Store:     store,
		Validator: DefaultCashDrawerClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCashDrawerClaimEngine(flagsValue),
	}
}

func CashDrawerClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.66
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeCashDrawerClaimLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
