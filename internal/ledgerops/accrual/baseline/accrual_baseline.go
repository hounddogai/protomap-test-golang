// Package baseline holds the accrual baseline records of ledgerops's accrual work, and the rules, stores, and
// calculations around them.
package baseline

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

// AccrualBaselineStatus where a accrual baseline is in its life cycle.
type AccrualBaselineStatus string

const (
	AccrualBaselineStatusPlanned    AccrualBaselineStatus = "planned"
	AccrualBaselineStatusScheduled  AccrualBaselineStatus = "scheduled"
	AccrualBaselineStatusInProgress AccrualBaselineStatus = "in_progress"
	AccrualBaselineStatusCompleted  AccrualBaselineStatus = "completed"
	AccrualBaselineStatusCancelled  AccrualBaselineStatus = "cancelled"
)

// AccrualBaseline is a accrual baseline as the accrual team keeps it.
type AccrualBaseline struct {
	Code       string
	Title      string
	Reviewer   string
	Amount     float64
	Ceiling    float64
	Sequence   int
	VendorID   string
	Attributes map[string]string
	Pinned     bool
	SKU        string
	Segment    string
	Status     AccrualBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualBaseline) IsTerminal() bool {
	switch a.Status {
	case AccrualBaselineStatusCancelled:
		return true
	}
	return false
}

func (a *AccrualBaseline) CanMoveTo(next AccrualBaselineStatus) bool {
	switch a.Status {
	case AccrualBaselineStatusPlanned:
		switch next {
		case AccrualBaselineStatusScheduled, AccrualBaselineStatusInProgress:
			return true
		}
		return false
	case AccrualBaselineStatusScheduled:
		switch next {
		case AccrualBaselineStatusCompleted, AccrualBaselineStatusCancelled:
			return true
		}
		return false
	case AccrualBaselineStatusInProgress:
		return next == AccrualBaselineStatusCancelled
	case AccrualBaselineStatusCompleted:
		return next == AccrualBaselineStatusCancelled
	}
	return false
}

func (a *AccrualBaseline) MoveTo(next AccrualBaselineStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual baseline %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualBaseline) Label() string {
	return fmt.Sprintf("%v %v", "accrual baseline", a.Code)
}

func (a *AccrualBaseline) Attribute(key string, fallback string) string {
	found, ok := a.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (a *AccrualBaseline) AdjustedLoad() float64 {
	return math.Round(a.Ceiling*a.Amount*100) / 100
}

func (a *AccrualBaseline) Copy() *AccrualBaseline {
	return &AccrualBaseline{
		Code:       a.Code,
		Title:      a.Title,
		Reviewer:   a.Reviewer,
		Amount:     a.Amount,
		Ceiling:    a.Ceiling,
		Sequence:   a.Sequence,
		VendorID:   a.VendorID,
		Attributes: a.Attributes,
		Pinned:     a.Pinned,
		SKU:        a.SKU,
		Segment:    a.Segment,
		Status:     a.Status,
	}
}

func (a *AccrualBaseline) GroupKey() string {
	return text.Normalize(a.Segment)
}

// NewAccrualBaseline starts a accrual baseline in status planned.
func NewAccrualBaseline(code string, title string) *AccrualBaseline {
	return &AccrualBaseline{
		Code:       code,
		Title:      title,
		Reviewer:   "",
		Amount:     0.0,
		Ceiling:    0.0,
		Sequence:   0,
		VendorID:   "",
		Attributes: map[string]string{},
		Pinned:     false,
		SKU:        "",
		Segment:    "",
		Status:     AccrualBaselineStatusPlanned,
	}
}

// AccrualBaselineRule is a rule a accrual baseline must pass. Check returns its problems, or none.
type AccrualBaselineRule interface {
	Check(item *AccrualBaseline) []string
}

type AccrualBaselineAllowedSegmentRule struct {
	Allowed []string
}

var _ AccrualBaselineRule = (*AccrualBaselineAllowedSegmentRule)(nil)

func (a *AccrualBaselineAllowedSegmentRule) Check(item *AccrualBaseline) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Segment)) {
		return []string{fmt.Sprintf("segment %v is expired", item.Segment)}
	}
	return []string{}
}

type AccrualBaselineRequiredReviewerRule struct {
	Message string
}

var _ AccrualBaselineRule = (*AccrualBaselineRequiredReviewerRule)(nil)

func (a *AccrualBaselineRequiredReviewerRule) Check(item *AccrualBaseline) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualBaselineCodeLengthRule struct {
	MaxLength int
}

var _ AccrualBaselineRule = (*AccrualBaselineCodeLengthRule)(nil)

func (a *AccrualBaselineCodeLengthRule) Check(item *AccrualBaseline) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AccrualBaselineValidator runs every rule of a accrual baseline.
type AccrualBaselineValidator struct {
	Rules []AccrualBaselineRule
}

func (a *AccrualBaselineValidator) Validate(item *AccrualBaseline) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualBaselineValidator) RequireValid(item *AccrualBaseline) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualBaselineValidator) ValidateAll(items []*AccrualBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualBaselineValidator() *AccrualBaselineValidator {
	return &AccrualBaselineValidator{
		Rules: []AccrualBaselineRule{
			&AccrualBaselineAllowedSegmentRule{Allowed: []string{"scheduled", "capped"}},
			&AccrualBaselineRequiredReviewerRule{Message: "accrual baseline needs this field"},
			&AccrualBaselineCodeLengthRule{MaxLength: 255},
		},
	}
}

// AccrualBaselineStore keeps accrual baselines by code.
type AccrualBaselineStore interface {
	Find(code string) (*AccrualBaseline, bool)
	Save(item *AccrualBaseline)
	Remove(code string) bool
	List() []*AccrualBaseline
}

// MemoryAccrualBaselineStore keeps records in memory, in the order they were first saved.
type MemoryAccrualBaselineStore struct {
	Items map[string]*AccrualBaseline
	Order []string
}

var _ AccrualBaselineStore = (*MemoryAccrualBaselineStore)(nil)

func (m *MemoryAccrualBaselineStore) Find(code string) (*AccrualBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualBaselineStore) Save(item *AccrualBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualBaselineStore) Remove(code string) bool {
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

func (m *MemoryAccrualBaselineStore) List() []*AccrualBaseline {
	out := []*AccrualBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualBaselineStore() AccrualBaselineStore {
	return &MemoryAccrualBaselineStore{Items: map[string]*AccrualBaseline{}, Order: []string{}}
}

// CachedAccrualBaselineStore serves reads from a short-lived cache in front of another store.
type CachedAccrualBaselineStore struct {
	Inner  AccrualBaselineStore
	Cache  *cache.TTLCache[*AccrualBaseline]
	Hits   int
	Misses int
}

var _ AccrualBaselineStore = (*CachedAccrualBaselineStore)(nil)

func (c *CachedAccrualBaselineStore) Find(code string) (*AccrualBaseline, bool) {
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

func (c *CachedAccrualBaselineStore) Save(item *AccrualBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualBaselineStore) List() []*AccrualBaseline {
	return c.Inner.List()
}

func NewCachedAccrualBaselineStore(inner AccrualBaselineStore, ttl int, clockValue clock.Clock) AccrualBaselineStore {
	return &CachedAccrualBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualBaseline](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualBaselineQuery selects accrual baselines. Empty fields match all.
type AccrualBaselineQuery struct {
	Segment   string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (a *AccrualBaselineQuery) Matches(item *AccrualBaseline) bool {
	if a.Segment != "" && text.Normalize(item.Segment) != text.Normalize(a.Segment) {
		return false
	}
	if item.Amount < a.MinAmount {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualBaselineQuery) Apply(items []*AccrualBaseline) []*AccrualBaseline {
	matched := collections.Filter(items, func(candidate *AccrualBaseline) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualBaselines(store AccrualBaselineStore, query *AccrualBaselineQuery) []*AccrualBaseline {
	return query.Apply(store.List())
}

// AccrualBaselineAdjuster is one step of the accrual baseline calculation.
type AccrualBaselineAdjuster interface {
	Describe() string
	Adjust(item *AccrualBaseline, value float64) float64
}

type PercentAccrualBaselineAdjuster struct {
	Percent float64
}

var _ AccrualBaselineAdjuster = (*PercentAccrualBaselineAdjuster)(nil)

func (p *PercentAccrualBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAccrualBaselineAdjuster) Adjust(item *AccrualBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SegmentAccrualBaselineAdjuster struct {
	Factors map[string]float64
}

var _ AccrualBaselineAdjuster = (*SegmentAccrualBaselineAdjuster)(nil)

func (s *SegmentAccrualBaselineAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentAccrualBaselineAdjuster) Adjust(item *AccrualBaseline, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapAccrualBaselineAdjuster struct {
	Cap float64
}

var _ AccrualBaselineAdjuster = (*CapAccrualBaselineAdjuster)(nil)

func (c *CapAccrualBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAccrualBaselineAdjuster) Adjust(item *AccrualBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingAccrualBaselineAdjuster struct {
	Step float64
}

var _ AccrualBaselineAdjuster = (*RoundingAccrualBaselineAdjuster)(nil)

func (r *RoundingAccrualBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAccrualBaselineAdjuster) Adjust(item *AccrualBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// AccrualBaselineEngine runs the accrual baseline steps in order and keeps a trace of each.
type AccrualBaselineEngine struct {
	Steps   []AccrualBaselineAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualBaselineEngine) Compute(item *AccrualBaseline) float64 {
	current := item.AdjustedLoad()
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

func (a *AccrualBaselineEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualBaselineEngine) EvaluateAll(items []*AccrualBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAccrualBaselineEngine() *AccrualBaselineEngine {
	return &AccrualBaselineEngine{
		Steps: []AccrualBaselineAdjuster{
			&PercentAccrualBaselineAdjuster{Percent: -13.1},
			&SegmentAccrualBaselineAdjuster{Factors: map[string]float64{"north": 0.82, "south": 1.14}},
			&CapAccrualBaselineAdjuster{Cap: 47595.0},
			&RoundingAccrualBaselineAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 17421.2,
	}
}

// AccrualBaselineView how screens and exports show a accrual baseline.
type AccrualBaselineView struct {
	Code         string
	TitleText    string
	Reviewer     string
	Amount       string
	CeilingText  string
	SequenceText string
	VendorID     string
	PinnedText   string
	SKUText      string
	SegmentText  string
	StatusLabel  string
}

func ToAccrualBaselineView(item *AccrualBaseline) *AccrualBaselineView {
	return &AccrualBaselineView{
		Code:         item.Code,
		TitleText:    item.Title,
		Reviewer:     item.Reviewer,
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		CeilingText:  strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		SequenceText: strconv.Itoa(item.Sequence),
		VendorID:     text.Truncate(item.VendorID, 120),
		PinnedText:   fmt.Sprintf("%v", item.Pinned),
		SKUText:      item.SKU,
		SegmentText:  item.Segment,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualBaselineViews(items []*AccrualBaseline) []*AccrualBaselineView {
	views := []*AccrualBaselineView{}
	for _, item := range items {
		views = append(views, ToAccrualBaselineView(item))
	}
	return views
}

func SumAccrualBaselineView(view *AccrualBaselineView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return parsedAmount + parsedCeiling + float64(parsedSequence), nil
}

// AccrualBaselineManager moves accrual baselines through their life cycle and keeps a journal of what it did.
type AccrualBaselineManager struct {
	Store     AccrualBaselineStore
	Validator *AccrualBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AccrualBaselineEngine
}

func (a *AccrualBaselineManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AccrualBaselineManager) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual baseline %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AccrualBaselineStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (a *AccrualBaselineManager) Close(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual baseline %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AccrualBaselineStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (a *AccrualBaselineManager) Score(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("accrual baseline %v not found", code)
	}
	result := a.Engine.Compute(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AccrualBaselineManager) ReviewStale(cutoff int) int {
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

func NewAccrualBaselineManager(store AccrualBaselineStore, clockValue clock.Clock) *AccrualBaselineManager {
	return &AccrualBaselineManager{
		Store:     store,
		Validator: DefaultAccrualBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAccrualBaselineEngine(),
	}
}

// AccrualBaselineBudgetFit counts how many amounts fit in a budget of 32329.0, in order.
func AccrualBaselineBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 32329.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AccrualBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.65
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeAccrualBaselineCode puts a accrual baseline code in its canonical AB- form.
func NormalizeAccrualBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AB-") {
		return clean
	}
	return fmt.Sprintf("AB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeAccrualBaseline runs the default retry policy against a probe that succeeds late.
func ProbeAccrualBaseline() int {
	policy := retry.DefaultPolicy("accrual-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
