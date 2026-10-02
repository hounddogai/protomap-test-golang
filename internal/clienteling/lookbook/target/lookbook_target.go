// Package target holds the lookbook target records of clienteling's lookbook work, and the rules, stores, and
// calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookTargetStatus where a lookbook target is in its life cycle.
type LookbookTargetStatus string

const (
	LookbookTargetStatusDraft     LookbookTargetStatus = "draft"
	LookbookTargetStatusPending   LookbookTargetStatus = "pending"
	LookbookTargetStatusActive    LookbookTargetStatus = "active"
	LookbookTargetStatusSuspended LookbookTargetStatus = "suspended"
	LookbookTargetStatusClosed    LookbookTargetStatus = "closed"
)

// LookbookTarget is a lookbook target as the lookbook team keeps it.
type LookbookTarget struct {
	Code    string
	Title   string
	SKU     string
	Cost    float64
	OwnerID string
	Rate    float64
	Status  LookbookTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookTarget) IsTerminal() bool {
	switch l.Status {
	case LookbookTargetStatusClosed:
		return true
	}
	return false
}

func (l *LookbookTarget) CanMoveTo(next LookbookTargetStatus) bool {
	switch l.Status {
	case LookbookTargetStatusDraft:
		switch next {
		case LookbookTargetStatusSuspended:
			return true
		}
		return false
	case LookbookTargetStatusPending:
		switch next {
		case LookbookTargetStatusActive, LookbookTargetStatusSuspended:
			return true
		}
		return false
	case LookbookTargetStatusActive:
		return next == LookbookTargetStatusSuspended || next == LookbookTargetStatusClosed
	case LookbookTargetStatusSuspended:
		switch next {
		case LookbookTargetStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (l *LookbookTarget) MoveTo(next LookbookTargetStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook target %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LookbookTarget) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Title)
}

func (l *LookbookTarget) AdjustedVolume() float64 {
	return math.Round(l.Rate*l.Cost*100) / 100
}

func (l *LookbookTarget) Copy() *LookbookTarget {
	return &LookbookTarget{
		Code:    l.Code,
		Title:   l.Title,
		SKU:     l.SKU,
		Cost:    l.Cost,
		OwnerID: l.OwnerID,
		Rate:    l.Rate,
		Status:  l.Status,
	}
}

func (l *LookbookTarget) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLookbookTarget starts a lookbook target in status draft.
func NewLookbookTarget(code string, title string) *LookbookTarget {
	return &LookbookTarget{
		Code:    code,
		Title:   title,
		SKU:     "",
		Cost:    0.0,
		OwnerID: "",
		Rate:    0.0,
		Status:  LookbookTargetStatusDraft,
	}
}

// LookbookTargetRule is a rule a lookbook target must pass. Check returns its problems, or none.
type LookbookTargetRule interface {
	Check(item *LookbookTarget) []string
}

type LookbookTargetCodePrefixRule struct {
	Prefix string
}

var _ LookbookTargetRule = (*LookbookTargetCodePrefixRule)(nil)

func (l *LookbookTargetCodePrefixRule) Check(item *LookbookTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LookbookTargetSKULengthRule struct {
	MaxLength int
}

var _ LookbookTargetRule = (*LookbookTargetSKULengthRule)(nil)

func (l *LookbookTargetSKULengthRule) Check(item *LookbookTarget) []string {
	size := len(item.SKU)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookTargetRateRangeRule struct {
	Min float64
	Max float64
}

var _ LookbookTargetRule = (*LookbookTargetRateRangeRule)(nil)

func (l *LookbookTargetRateRangeRule) Check(item *LookbookTarget) []string {
	value := item.Rate
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, l.Max))
	}
	return problems
}

type LookbookTargetTitleLengthRule struct {
	MaxLength int
}

var _ LookbookTargetRule = (*LookbookTargetTitleLengthRule)(nil)

func (l *LookbookTargetTitleLengthRule) Check(item *LookbookTarget) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookTargetOwnerIDLengthRule struct {
	MaxLength int
}

var _ LookbookTargetRule = (*LookbookTargetOwnerIDLengthRule)(nil)

func (l *LookbookTargetOwnerIDLengthRule) Check(item *LookbookTarget) []string {
	size := len(item.OwnerID)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookTargetRequiredSKURule struct {
	Message string
}

var _ LookbookTargetRule = (*LookbookTargetRequiredSKURule)(nil)

func (l *LookbookTargetRequiredSKURule) Check(item *LookbookTarget) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LookbookTargetValidator runs every rule of a lookbook target.
type LookbookTargetValidator struct {
	Rules []LookbookTargetRule
}

func (l *LookbookTargetValidator) Validate(item *LookbookTarget) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LookbookTargetValidator) RequireValid(item *LookbookTarget) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookTargetValidator) ValidateAll(items []*LookbookTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookTargetValidator() *LookbookTargetValidator {
	return &LookbookTargetValidator{
		Rules: []LookbookTargetRule{
			&LookbookTargetCodePrefixRule{Prefix: "OPS"},
			&LookbookTargetSKULengthRule{MaxLength: 120},
			&LookbookTargetRateRangeRule{Min: 1.9, Max: 3324.1},
			&LookbookTargetTitleLengthRule{MaxLength: 86400},
			&LookbookTargetOwnerIDLengthRule{MaxLength: 64},
			&LookbookTargetRequiredSKURule{Message: "lookbook target needs an entry"},
		},
	}
}

// LookbookTargetStore keeps lookbook targets by code.
type LookbookTargetStore interface {
	Find(code string) (*LookbookTarget, bool)
	Save(item *LookbookTarget)
	Remove(code string) bool
	List() []*LookbookTarget
}

// MemoryLookbookTargetStore keeps records in memory, in the order they were first saved.
type MemoryLookbookTargetStore struct {
	Items map[string]*LookbookTarget
	Order []string
}

var _ LookbookTargetStore = (*MemoryLookbookTargetStore)(nil)

func (m *MemoryLookbookTargetStore) Find(code string) (*LookbookTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookTargetStore) Save(item *LookbookTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookTargetStore) Remove(code string) bool {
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

func (m *MemoryLookbookTargetStore) List() []*LookbookTarget {
	out := []*LookbookTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookTargetStore() LookbookTargetStore {
	return &MemoryLookbookTargetStore{Items: map[string]*LookbookTarget{}, Order: []string{}}
}

// CachedLookbookTargetStore serves reads from a short-lived cache in front of another store.
type CachedLookbookTargetStore struct {
	Inner  LookbookTargetStore
	Cache  *cache.TTLCache[*LookbookTarget]
	Hits   int
	Misses int
}

var _ LookbookTargetStore = (*CachedLookbookTargetStore)(nil)

func (c *CachedLookbookTargetStore) Find(code string) (*LookbookTarget, bool) {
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

func (c *CachedLookbookTargetStore) Save(item *LookbookTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookTargetStore) List() []*LookbookTarget {
	return c.Inner.List()
}

func NewCachedLookbookTargetStore(inner LookbookTargetStore, ttl int, clockValue clock.Clock) LookbookTargetStore {
	return &CachedLookbookTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookTarget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookTargetQuery selects lookbook targets. Empty fields match all.
type LookbookTargetQuery struct {
	Title    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (l *LookbookTargetQuery) Matches(item *LookbookTarget) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.Rate < l.MinRate {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookTargetQuery) Apply(items []*LookbookTarget) []*LookbookTarget {
	matched := collections.Filter(items, func(candidate *LookbookTarget) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookTargets(store LookbookTargetStore, query *LookbookTargetQuery) []*LookbookTarget {
	return query.Apply(store.List())
}

// LookbookTargetAdjuster is one step of the lookbook target calculation.
type LookbookTargetAdjuster interface {
	Describe() string
	Adjust(item *LookbookTarget, value float64) float64
}

type PercentLookbookTargetAdjuster struct {
	Percent float64
}

var _ LookbookTargetAdjuster = (*PercentLookbookTargetAdjuster)(nil)

func (p *PercentLookbookTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLookbookTargetAdjuster) Adjust(item *LookbookTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumLookbookTargetAdjuster struct {
	Minimum float64
}

var _ LookbookTargetAdjuster = (*MinimumLookbookTargetAdjuster)(nil)

func (m *MinimumLookbookTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLookbookTargetAdjuster) Adjust(item *LookbookTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingLookbookTargetAdjuster struct {
	Step float64
}

var _ LookbookTargetAdjuster = (*RoundingLookbookTargetAdjuster)(nil)

func (r *RoundingLookbookTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLookbookTargetAdjuster) Adjust(item *LookbookTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// LookbookTargetEngine runs the lookbook target steps in order and keeps a trace of each.
type LookbookTargetEngine struct {
	Steps   []LookbookTargetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookTargetEngine) Compute(item *LookbookTarget) float64 {
	current := item.AdjustedVolume()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LookbookTargetEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookTargetEngine) EvaluateAll(items []*LookbookTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLookbookTargetEngine() *LookbookTargetEngine {
	return &LookbookTargetEngine{
		Steps: []LookbookTargetAdjuster{
			&PercentLookbookTargetAdjuster{Percent: -23.9},
			&MinimumLookbookTargetAdjuster{Minimum: 42.1},
			&RoundingLookbookTargetAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 70450.7,
	}
}

// LookbookTargetView how screens and exports show a lookbook target.
type LookbookTargetView struct {
	Code        string
	Title       string
	SKU         string
	CostText    string
	OwnerIDText string
	Rate        string
	StatusLabel string
}

func ToLookbookTargetView(item *LookbookTarget) *LookbookTargetView {
	return &LookbookTargetView{
		Code:        item.Code,
		Title:       item.Title,
		SKU:         item.SKU,
		CostText:    strconv.FormatFloat(item.Cost, 'f', 2, 64),
		OwnerIDText: item.OwnerID,
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLookbookTargetViews(items []*LookbookTarget) []*LookbookTargetView {
	views := []*LookbookTargetView{}
	for _, item := range items {
		views = append(views, ToLookbookTargetView(item))
	}
	return views
}

func SumLookbookTargetView(view *LookbookTargetView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedCost + parsedRate, nil
}

// LookbookTargetService moves lookbook targets through their life cycle and keeps a journal of what it did.
type LookbookTargetService struct {
	Store     LookbookTargetStore
	Validator *LookbookTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LookbookTargetEngine
}

func (l *LookbookTargetService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LookbookTargetService) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook target %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LookbookTargetStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (l *LookbookTargetService) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook target %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LookbookTargetStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (l *LookbookTargetService) Estimate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lookbook target %v not found", code)
	}
	result := l.Engine.Compute(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LookbookTargetService) Audit(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLookbookTargetService(store LookbookTargetStore, clockValue clock.Clock) *LookbookTargetService {
	return &LookbookTargetService{
		Store:     store,
		Validator: DefaultLookbookTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLookbookTargetEngine(),
	}
}

func MergeLookbookTargetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LookbookTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.59
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func LookbookTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ProbeLookbookTarget runs the default retry policy against a probe that succeeds late.
func ProbeLookbookTarget() int {
	policy := retry.DefaultPolicy("lookbook-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
