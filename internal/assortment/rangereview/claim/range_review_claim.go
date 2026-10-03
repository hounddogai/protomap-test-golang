// Package claim holds the range review claim records of assortment's range review work, and the rules,
// stores, and calculations around them.
package claim

import (
	"fmt"
	"maps"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewClaimStatus where a range review claim is in its life cycle.
type RangeReviewClaimStatus string

const (
	RangeReviewClaimStatusOpen     RangeReviewClaimStatus = "open"
	RangeReviewClaimStatusInReview RangeReviewClaimStatus = "in_review"
	RangeReviewClaimStatusResolved RangeReviewClaimStatus = "resolved"
	RangeReviewClaimStatusReopened RangeReviewClaimStatus = "reopened"
	RangeReviewClaimStatusArchived RangeReviewClaimStatus = "archived"
)

// RangeReviewClaim is a range review claim. Its code is unique within a tenant.
type RangeReviewClaim struct {
	Code       string
	Name       string
	TaxCode    string
	Limit      int
	Amount     float64
	BasketSize int
	UpdatedAt  int
	Sequence   int
	Region     string
	Status     RangeReviewClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewClaim) IsTerminal() bool {
	switch r.Status {
	case RangeReviewClaimStatusArchived:
		return true
	}
	return false
}

func (r *RangeReviewClaim) CanMoveTo(next RangeReviewClaimStatus) bool {
	switch r.Status {
	case RangeReviewClaimStatusOpen:
		return next == RangeReviewClaimStatusResolved || next == RangeReviewClaimStatusReopened
	case RangeReviewClaimStatusInReview:
		return next == RangeReviewClaimStatusResolved
	case RangeReviewClaimStatusResolved:
		return next == RangeReviewClaimStatusReopened || next == RangeReviewClaimStatusArchived
	case RangeReviewClaimStatusReopened:
		switch next {
		case RangeReviewClaimStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewClaim) MoveTo(next RangeReviewClaimStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review claim %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *RangeReviewClaim) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *RangeReviewClaim) NetExposure() float64 {
	return math.Round((float64(r.BasketSize)+float64(r.Sequence))*100) / 100
}

func (r *RangeReviewClaim) Copy() *RangeReviewClaim {
	return &RangeReviewClaim{
		Code:       r.Code,
		Name:       r.Name,
		TaxCode:    r.TaxCode,
		Limit:      r.Limit,
		Amount:     r.Amount,
		BasketSize: r.BasketSize,
		UpdatedAt:  r.UpdatedAt,
		Sequence:   r.Sequence,
		Region:     r.Region,
		Status:     r.Status,
	}
}

func (r *RangeReviewClaim) GroupKey() string {
	return text.Normalize(r.Region)
}

// NewRangeReviewClaim starts a range review claim in status open.
func NewRangeReviewClaim(code string, name string) *RangeReviewClaim {
	return &RangeReviewClaim{
		Code:       code,
		Name:       name,
		TaxCode:    "",
		Limit:      0,
		Amount:     0.0,
		BasketSize: 0,
		UpdatedAt:  0,
		Sequence:   0,
		Region:     "",
		Status:     RangeReviewClaimStatusOpen,
	}
}

// RangeReviewClaimRule is a rule a range review claim must pass. Check returns its problems, or none.
type RangeReviewClaimRule interface {
	Check(item *RangeReviewClaim) []string
}

type RangeReviewClaimNameLengthRule struct {
	MaxLength int
}

var _ RangeReviewClaimRule = (*RangeReviewClaimNameLengthRule)(nil)

func (r *RangeReviewClaimNameLengthRule) Check(item *RangeReviewClaim) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewClaimUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewClaimRule = (*RangeReviewClaimUpdatedAtRangeRule)(nil)

func (r *RangeReviewClaimUpdatedAtRangeRule) Check(item *RangeReviewClaim) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewClaimTaxCodeLengthRule struct {
	MaxLength int
}

var _ RangeReviewClaimRule = (*RangeReviewClaimTaxCodeLengthRule)(nil)

func (r *RangeReviewClaimTaxCodeLengthRule) Check(item *RangeReviewClaim) []string {
	size := len(item.TaxCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RangeReviewClaimValidator runs every rule of a range review claim.
type RangeReviewClaimValidator struct {
	Rules []RangeReviewClaimRule
}

func (r *RangeReviewClaimValidator) Validate(item *RangeReviewClaim) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewClaimValidator) RequireValid(item *RangeReviewClaim) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewClaimValidator) ValidateAll(items []*RangeReviewClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewClaimValidator() *RangeReviewClaimValidator {
	return &RangeReviewClaimValidator{
		Rules: []RangeReviewClaimRule{
			&RangeReviewClaimNameLengthRule{MaxLength: 86400},
			&RangeReviewClaimUpdatedAtRangeRule{Min: 3600, Max: 86400},
			&RangeReviewClaimTaxCodeLengthRule{MaxLength: 120},
		},
	}
}

// RangeReviewClaimStore keeps range review claims by code.
type RangeReviewClaimStore interface {
	Find(code string) (*RangeReviewClaim, bool)
	Save(item *RangeReviewClaim)
	Remove(code string) bool
	List() []*RangeReviewClaim
}

// MemoryRangeReviewClaimStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewClaimStore struct {
	Items map[string]*RangeReviewClaim
	Order []string
}

var _ RangeReviewClaimStore = (*MemoryRangeReviewClaimStore)(nil)

func (m *MemoryRangeReviewClaimStore) Find(code string) (*RangeReviewClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewClaimStore) Save(item *RangeReviewClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewClaimStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewClaimStore) List() []*RangeReviewClaim {
	out := []*RangeReviewClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewClaimStore() RangeReviewClaimStore {
	return &MemoryRangeReviewClaimStore{Items: map[string]*RangeReviewClaim{}, Order: []string{}}
}

// CachedRangeReviewClaimStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewClaimStore struct {
	Inner  RangeReviewClaimStore
	Cache  *cache.TTLCache[*RangeReviewClaim]
	Hits   int
	Misses int
}

var _ RangeReviewClaimStore = (*CachedRangeReviewClaimStore)(nil)

func (c *CachedRangeReviewClaimStore) Find(code string) (*RangeReviewClaim, bool) {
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

func (c *CachedRangeReviewClaimStore) Save(item *RangeReviewClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewClaimStore) List() []*RangeReviewClaim {
	return c.Inner.List()
}

func NewCachedRangeReviewClaimStore(inner RangeReviewClaimStore, ttl int, clockValue clock.Clock) RangeReviewClaimStore {
	return &CachedRangeReviewClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewClaim](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewClaimQuery selects range review claims. Empty fields match all.
type RangeReviewClaimQuery struct {
	Region        string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (r *RangeReviewClaimQuery) Matches(item *RangeReviewClaim) bool {
	if r.Region != "" && text.Normalize(item.Region) != text.Normalize(r.Region) {
		return false
	}
	if item.BasketSize < r.MinBasketSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewClaimQuery) Apply(items []*RangeReviewClaim) []*RangeReviewClaim {
	matched := collections.Filter(items, func(candidate *RangeReviewClaim) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewClaims(store RangeReviewClaimStore, query *RangeReviewClaimQuery) []*RangeReviewClaim {
	return query.Apply(store.List())
}

// RangeReviewClaimModifier is one step of the range review claim calculation.
type RangeReviewClaimModifier interface {
	Describe() string
	Adjust(item *RangeReviewClaim, value float64) float64
}

type MinimumRangeReviewClaimAdjuster struct {
	Minimum float64
}

var _ RangeReviewClaimModifier = (*MinimumRangeReviewClaimAdjuster)(nil)

func (m *MinimumRangeReviewClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRangeReviewClaimAdjuster) Adjust(item *RangeReviewClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RangeReviewClaimSequenceOffsetAdjuster struct {
	Weight float64
}

var _ RangeReviewClaimModifier = (*RangeReviewClaimSequenceOffsetAdjuster)(nil)

func (r *RangeReviewClaimSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", r.Weight)
}

func (r *RangeReviewClaimSequenceOffsetAdjuster) Adjust(item *RangeReviewClaim, value float64) float64 {
	return value + float64(item.Sequence)*r.Weight
}

type RoundingRangeReviewClaimAdjuster struct {
	Step float64
}

var _ RangeReviewClaimModifier = (*RoundingRangeReviewClaimAdjuster)(nil)

func (r *RoundingRangeReviewClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRangeReviewClaimAdjuster) Adjust(item *RangeReviewClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapRangeReviewClaimAdjuster struct {
	Cap float64
}

var _ RangeReviewClaimModifier = (*CapRangeReviewClaimAdjuster)(nil)

func (c *CapRangeReviewClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRangeReviewClaimAdjuster) Adjust(item *RangeReviewClaim, value float64) float64 {
	return min(value, c.Cap)
}

type PercentRangeReviewClaimAdjuster struct {
	Percent float64
}

var _ RangeReviewClaimModifier = (*PercentRangeReviewClaimAdjuster)(nil)

func (p *PercentRangeReviewClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRangeReviewClaimAdjuster) Adjust(item *RangeReviewClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedRangeReviewClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RangeReviewClaimModifier = (*FlaggedRangeReviewClaimAdjuster)(nil)

func (f *FlaggedRangeReviewClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRangeReviewClaimAdjuster) Adjust(item *RangeReviewClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RangeReviewClaimEngine runs the range review claim steps in order and keeps a trace of each.
type RangeReviewClaimEngine struct {
	Steps   []RangeReviewClaimModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewClaimEngine) Compute(item *RangeReviewClaim) float64 {
	current := item.NetExposure()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RangeReviewClaimEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewClaimEngine) EvaluateAll(items []*RangeReviewClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRangeReviewClaimEngine(flagsValue *flags.Registry) *RangeReviewClaimEngine {
	return &RangeReviewClaimEngine{
		Steps: []RangeReviewClaimModifier{
			&MinimumRangeReviewClaimAdjuster{Minimum: 50.0},
			&RangeReviewClaimSequenceOffsetAdjuster{Weight: 1.94},
			&RoundingRangeReviewClaimAdjuster{Step: 0.1},
			&CapRangeReviewClaimAdjuster{Cap: 13080.0},
			&PercentRangeReviewClaimAdjuster{Percent: 18.8},
			&FlaggedRangeReviewClaimAdjuster{
				Flags:   flagsValue,
				Flag:    "range-review-claim-regional",
				Percent: 1.3,
			},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 69893.8,
	}
}

// RangeReviewClaimView how screens and exports show a range review claim.
type RangeReviewClaimView struct {
	CodeText     string
	Name         string
	TaxCodeText  string
	LimitText    string
	Amount       string
	BasketSize   string
	UpdatedAt    string
	SequenceText string
	Region       string
	StatusLabel  string
}

func ToRangeReviewClaimView(item *RangeReviewClaim) *RangeReviewClaimView {
	return &RangeReviewClaimView{
		CodeText:     item.Code,
		Name:         item.Name,
		TaxCodeText:  text.Truncate(item.TaxCode, 80),
		LimitText:    strconv.Itoa(item.Limit),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		BasketSize:   strconv.Itoa(item.BasketSize),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		SequenceText: strconv.Itoa(item.Sequence),
		Region:       item.Region,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewClaimViews(items []*RangeReviewClaim) []*RangeReviewClaimView {
	views := []*RangeReviewClaimView{}
	for _, item := range items {
		views = append(views, ToRangeReviewClaimView(item))
	}
	return views
}

func SumRangeReviewClaimView(view *RangeReviewClaimView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedLimit) + parsedAmount + float64(parsedBasketSize), nil
}

// RangeReviewClaimReport totals of range review claims by region.
type RangeReviewClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RangeReviewClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RangeReviewClaimReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRangeReviewClaimReport(title string, items []*RangeReviewClaim, clockValue clock.Clock) *RangeReviewClaimReport {
	groups := collections.GroupBy(items, func(entry *RangeReviewClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RangeReviewClaim) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &RangeReviewClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RangeReviewClaimService moves range review claims through their life cycle and keeps a journal of what it
// did.
type RangeReviewClaimService struct {
	Store     RangeReviewClaimStore
	Validator *RangeReviewClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RangeReviewClaimEngine
}

func (r *RangeReviewClaimService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RangeReviewClaimService) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review claim %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RangeReviewClaimStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (r *RangeReviewClaimService) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review claim %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RangeReviewClaimStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (r *RangeReviewClaimService) Estimate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("range review claim %v not found", code)
	}
	result := r.Engine.Compute(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RangeReviewClaimService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewRangeReviewClaimService(store RangeReviewClaimStore, clockValue clock.Clock, flagsValue *flags.Registry) *RangeReviewClaimService {
	return &RangeReviewClaimService{
		Store:     store,
		Validator: DefaultRangeReviewClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRangeReviewClaimEngine(flagsValue),
	}
}

func RangeReviewClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyRangeReviewClaim names the band a range review claim score falls in.
func ClassifyRangeReviewClaim(score float64) string {
	if score < 36.1 {
		return "watch"
	}
	if score < 66.1 {
		return "elevated"
	}
	if score < 74.6 {
		return "minimal"
	}
	if score < 78.2 {
		return "critical"
	}
	return "low"
}
