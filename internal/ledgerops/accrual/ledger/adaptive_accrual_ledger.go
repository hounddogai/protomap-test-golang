// Package ledger holds the adaptive accrual ledger records of ledgerops's accrual work, and the rules,
// stores, and calculations around them.
package ledger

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

// AdaptiveAccrualLedgerStatus where a adaptive accrual ledger is in its life cycle.
type AdaptiveAccrualLedgerStatus string

const (
	AdaptiveAccrualLedgerStatusDraft     AdaptiveAccrualLedgerStatus = "draft"
	AdaptiveAccrualLedgerStatusPending   AdaptiveAccrualLedgerStatus = "pending"
	AdaptiveAccrualLedgerStatusActive    AdaptiveAccrualLedgerStatus = "active"
	AdaptiveAccrualLedgerStatusSuspended AdaptiveAccrualLedgerStatus = "suspended"
	AdaptiveAccrualLedgerStatusClosed    AdaptiveAccrualLedgerStatus = "closed"
)

// AdaptiveAccrualLedger is the record of a adaptive accrual ledger and its current status.
type AdaptiveAccrualLedger struct {
	Code        string
	Label       string
	WindowDays  int
	Source      string
	Description string
	Sequence    int
	Visible     bool
	Priority    int
	Rate        float64
	Revision    int
	Status      AdaptiveAccrualLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveAccrualLedger) IsTerminal() bool {
	switch a.Status {
	case AdaptiveAccrualLedgerStatusClosed:
		return true
	}
	return false
}

func (a *AdaptiveAccrualLedger) CanMoveTo(next AdaptiveAccrualLedgerStatus) bool {
	switch a.Status {
	case AdaptiveAccrualLedgerStatusDraft:
		return next == AdaptiveAccrualLedgerStatusActive
	case AdaptiveAccrualLedgerStatusPending:
		switch next {
		case AdaptiveAccrualLedgerStatusSuspended:
			return true
		}
		return false
	case AdaptiveAccrualLedgerStatusActive:
		switch next {
		case AdaptiveAccrualLedgerStatusSuspended:
			return true
		}
		return false
	case AdaptiveAccrualLedgerStatusSuspended:
		return next == AdaptiveAccrualLedgerStatusClosed
	}
	return false
}

func (a *AdaptiveAccrualLedger) MoveTo(next AdaptiveAccrualLedgerStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive accrual ledger %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.Revision += 1
	return nil
}

func (a *AdaptiveAccrualLedger) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Label)
}

func (a *AdaptiveAccrualLedger) EffectiveLoad() float64 {
	return math.Round((float64(a.Sequence)+float64(a.Priority))*100) / 100
}

func (a *AdaptiveAccrualLedger) Copy() *AdaptiveAccrualLedger {
	return &AdaptiveAccrualLedger{
		Code:        a.Code,
		Label:       a.Label,
		WindowDays:  a.WindowDays,
		Source:      a.Source,
		Description: a.Description,
		Sequence:    a.Sequence,
		Visible:     a.Visible,
		Priority:    a.Priority,
		Rate:        a.Rate,
		Revision:    a.Revision,
		Status:      a.Status,
	}
}

func (a *AdaptiveAccrualLedger) GroupKey() string {
	return text.Normalize(a.Source)
}

// NewAdaptiveAccrualLedger starts a adaptive accrual ledger in status draft.
func NewAdaptiveAccrualLedger(code string, label string) *AdaptiveAccrualLedger {
	return &AdaptiveAccrualLedger{
		Code:        code,
		Label:       label,
		WindowDays:  0,
		Source:      "",
		Description: "",
		Sequence:    0,
		Visible:     false,
		Priority:    0,
		Rate:        0.0,
		Revision:    0,
		Status:      AdaptiveAccrualLedgerStatusDraft,
	}
}

// AdaptiveAccrualLedgerRule is a rule a adaptive accrual ledger must pass. Check returns its problems, or
// none.
type AdaptiveAccrualLedgerRule interface {
	Check(item *AdaptiveAccrualLedger) []string
}

type AdaptiveAccrualLedgerRateRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveAccrualLedgerRule = (*AdaptiveAccrualLedgerRateRangeRule)(nil)

func (a *AdaptiveAccrualLedgerRateRangeRule) Check(item *AdaptiveAccrualLedger) []string {
	value := item.Rate
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptiveAccrualLedgerPriorityRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveAccrualLedgerRule = (*AdaptiveAccrualLedgerPriorityRangeRule)(nil)

func (a *AdaptiveAccrualLedgerPriorityRangeRule) Check(item *AdaptiveAccrualLedger) []string {
	value := item.Priority
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptiveAccrualLedgerWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveAccrualLedgerRule = (*AdaptiveAccrualLedgerWindowDaysRangeRule)(nil)

func (a *AdaptiveAccrualLedgerWindowDaysRangeRule) Check(item *AdaptiveAccrualLedger) []string {
	value := item.WindowDays
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, a.Max))
	}
	return problems
}

// AdaptiveAccrualLedgerValidator runs every rule of a adaptive accrual ledger.
type AdaptiveAccrualLedgerValidator struct {
	Rules []AdaptiveAccrualLedgerRule
}

func (a *AdaptiveAccrualLedgerValidator) Validate(item *AdaptiveAccrualLedger) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AdaptiveAccrualLedgerValidator) RequireValid(item *AdaptiveAccrualLedger) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveAccrualLedgerValidator) ValidateAll(items []*AdaptiveAccrualLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveAccrualLedgerValidator() *AdaptiveAccrualLedgerValidator {
	return &AdaptiveAccrualLedgerValidator{
		Rules: []AdaptiveAccrualLedgerRule{
			&AdaptiveAccrualLedgerRateRangeRule{Min: 3.3, Max: 1466.1},
			&AdaptiveAccrualLedgerPriorityRangeRule{Min: 80, Max: 3600},
			&AdaptiveAccrualLedgerWindowDaysRangeRule{Min: 16, Max: 1000},
		},
	}
}

// AdaptiveAccrualLedgerStore keeps adaptive accrual ledgers by code.
type AdaptiveAccrualLedgerStore interface {
	Find(code string) (*AdaptiveAccrualLedger, bool)
	Save(item *AdaptiveAccrualLedger)
	Remove(code string) bool
	List() []*AdaptiveAccrualLedger
}

// MemoryAdaptiveAccrualLedgerStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveAccrualLedgerStore struct {
	Items map[string]*AdaptiveAccrualLedger
	Order []string
}

var _ AdaptiveAccrualLedgerStore = (*MemoryAdaptiveAccrualLedgerStore)(nil)

func (m *MemoryAdaptiveAccrualLedgerStore) Find(code string) (*AdaptiveAccrualLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveAccrualLedgerStore) Save(item *AdaptiveAccrualLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveAccrualLedgerStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveAccrualLedgerStore) List() []*AdaptiveAccrualLedger {
	out := []*AdaptiveAccrualLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveAccrualLedgerStore() AdaptiveAccrualLedgerStore {
	return &MemoryAdaptiveAccrualLedgerStore{Items: map[string]*AdaptiveAccrualLedger{}, Order: []string{}}
}

// CachedAdaptiveAccrualLedgerStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveAccrualLedgerStore struct {
	Inner  AdaptiveAccrualLedgerStore
	Cache  *cache.TTLCache[*AdaptiveAccrualLedger]
	Hits   int
	Misses int
}

var _ AdaptiveAccrualLedgerStore = (*CachedAdaptiveAccrualLedgerStore)(nil)

func (c *CachedAdaptiveAccrualLedgerStore) Find(code string) (*AdaptiveAccrualLedger, bool) {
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

func (c *CachedAdaptiveAccrualLedgerStore) Save(item *AdaptiveAccrualLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveAccrualLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveAccrualLedgerStore) List() []*AdaptiveAccrualLedger {
	return c.Inner.List()
}

func NewCachedAdaptiveAccrualLedgerStore(inner AdaptiveAccrualLedgerStore, ttl int, clockValue clock.Clock) AdaptiveAccrualLedgerStore {
	return &CachedAdaptiveAccrualLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveAccrualLedger](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveAccrualLedgerQuery selects adaptive accrual ledgers. Empty fields match all.
type AdaptiveAccrualLedgerQuery struct {
	Source        string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (a *AdaptiveAccrualLedgerQuery) Matches(item *AdaptiveAccrualLedger) bool {
	if a.Source != "" && text.Normalize(item.Source) != text.Normalize(a.Source) {
		return false
	}
	if item.WindowDays < a.MinWindowDays {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveAccrualLedgerQuery) Apply(items []*AdaptiveAccrualLedger) []*AdaptiveAccrualLedger {
	matched := collections.Filter(items, func(candidate *AdaptiveAccrualLedger) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveAccrualLedgers(store AdaptiveAccrualLedgerStore, query *AdaptiveAccrualLedgerQuery) []*AdaptiveAccrualLedger {
	return query.Apply(store.List())
}

// AdaptiveAccrualLedgerStep is one step of the adaptive accrual ledger calculation.
type AdaptiveAccrualLedgerStep interface {
	Describe() string
	Adjust(item *AdaptiveAccrualLedger, value float64) float64
}

type RoundingAdaptiveAccrualLedgerAdjuster struct {
	Step float64
}

var _ AdaptiveAccrualLedgerStep = (*RoundingAdaptiveAccrualLedgerAdjuster)(nil)

func (r *RoundingAdaptiveAccrualLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveAccrualLedgerAdjuster) Adjust(item *AdaptiveAccrualLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type AdaptiveAccrualLedgerSequenceOffsetAdjuster struct {
	Weight float64
}

var _ AdaptiveAccrualLedgerStep = (*AdaptiveAccrualLedgerSequenceOffsetAdjuster)(nil)

func (a *AdaptiveAccrualLedgerSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", a.Weight)
}

func (a *AdaptiveAccrualLedgerSequenceOffsetAdjuster) Adjust(item *AdaptiveAccrualLedger, value float64) float64 {
	return value + float64(item.Sequence)*a.Weight
}

type MinimumAdaptiveAccrualLedgerAdjuster struct {
	Minimum float64
}

var _ AdaptiveAccrualLedgerStep = (*MinimumAdaptiveAccrualLedgerAdjuster)(nil)

func (m *MinimumAdaptiveAccrualLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptiveAccrualLedgerAdjuster) Adjust(item *AdaptiveAccrualLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// AdaptiveAccrualLedgerEngine runs the adaptive accrual ledger steps in order and keeps a trace of each.
type AdaptiveAccrualLedgerEngine struct {
	Steps   []AdaptiveAccrualLedgerStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveAccrualLedgerEngine) Run(item *AdaptiveAccrualLedger) float64 {
	current := item.EffectiveLoad()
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

func (a *AdaptiveAccrualLedgerEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveAccrualLedgerEngine) EvaluateAll(items []*AdaptiveAccrualLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAdaptiveAccrualLedgerEngine() *AdaptiveAccrualLedgerEngine {
	return &AdaptiveAccrualLedgerEngine{
		Steps: []AdaptiveAccrualLedgerStep{
			&RoundingAdaptiveAccrualLedgerAdjuster{Step: 1.0},
			&AdaptiveAccrualLedgerSequenceOffsetAdjuster{Weight: 0.26},
			&MinimumAdaptiveAccrualLedgerAdjuster{Minimum: 38.0},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 43985.7,
	}
}

// AdaptiveAccrualLedgerView how screens and exports show a adaptive accrual ledger.
type AdaptiveAccrualLedgerView struct {
	Code            string
	Label           string
	WindowDays      string
	Source          string
	DescriptionText string
	Sequence        string
	Visible         string
	PriorityText    string
	Rate            string
	RevisionText    string
	StatusLabel     string
}

func ToAdaptiveAccrualLedgerView(item *AdaptiveAccrualLedger) *AdaptiveAccrualLedgerView {
	return &AdaptiveAccrualLedgerView{
		Code:            item.Code,
		Label:           text.Truncate(item.Label, 64),
		WindowDays:      strconv.Itoa(item.WindowDays),
		Source:          text.Truncate(item.Source, 80),
		DescriptionText: item.Description,
		Sequence:        strconv.Itoa(item.Sequence),
		Visible:         fmt.Sprintf("%v", item.Visible),
		PriorityText:    strconv.Itoa(item.Priority),
		Rate:            strconv.FormatFloat(item.Rate, 'f', 2, 64),
		RevisionText:    strconv.Itoa(item.Revision),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveAccrualLedgerViews(items []*AdaptiveAccrualLedger) []*AdaptiveAccrualLedgerView {
	views := []*AdaptiveAccrualLedgerView{}
	for _, item := range items {
		views = append(views, ToAdaptiveAccrualLedgerView(item))
	}
	return views
}

func SumAdaptiveAccrualLedgerView(view *AdaptiveAccrualLedgerView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedSequence) + float64(parsedPriority), nil
}

// AdaptiveAccrualLedgerManager moves adaptive accrual ledgers through their life cycle and keeps a journal of
// what it did.
type AdaptiveAccrualLedgerManager struct {
	Store     AdaptiveAccrualLedgerStore
	Validator *AdaptiveAccrualLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AdaptiveAccrualLedgerEngine
}

func (a *AdaptiveAccrualLedgerManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveAccrualLedgerManager) Advance(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive accrual ledger %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveAccrualLedgerStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (a *AdaptiveAccrualLedgerManager) Settle(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive accrual ledger %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveAccrualLedgerStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (a *AdaptiveAccrualLedgerManager) Quote(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("adaptive accrual ledger %v not found", code)
	}
	result := a.Engine.Run(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AdaptiveAccrualLedgerManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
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

func NewAdaptiveAccrualLedgerManager(store AdaptiveAccrualLedgerStore, clockValue clock.Clock) *AdaptiveAccrualLedgerManager {
	return &AdaptiveAccrualLedgerManager{
		Store:     store,
		Validator: DefaultAdaptiveAccrualLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAdaptiveAccrualLedgerEngine(),
	}
}

// NormalizeAdaptiveAccrualLedgerCode puts a adaptive accrual ledger code in its canonical AAL- form.
func NormalizeAdaptiveAccrualLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AAL-") {
		return clean
	}
	return fmt.Sprintf("AAL-%v", strings.ReplaceAll(clean, " ", "-"))
}

func AdaptiveAccrualLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func AdaptiveAccrualLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func MergeAdaptiveAccrualLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
