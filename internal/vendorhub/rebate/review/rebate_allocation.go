package review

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RebateAllocationStatus where a rebate allocation is in its life cycle.
type RebateAllocationStatus string

const (
	RebateAllocationStatusProposed  RebateAllocationStatus = "proposed"
	RebateAllocationStatusApproved  RebateAllocationStatus = "approved"
	RebateAllocationStatusRejected  RebateAllocationStatus = "rejected"
	RebateAllocationStatusWithdrawn RebateAllocationStatus = "withdrawn"
)

// RebateAllocation is the record of a rebate allocation and its current status.
type RebateAllocation struct {
	Code         string
	Title        string
	LeadTimeDays int
	Channel      string
	TaxCode      string
	Margin       float64
	Attempts     int
	Discount     float64
	Approved     bool
	Weight       float64
	Status       RebateAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateAllocation) IsTerminal() bool {
	switch r.Status {
	case RebateAllocationStatusWithdrawn:
		return true
	}
	return false
}

func (r *RebateAllocation) CanMoveTo(next RebateAllocationStatus) bool {
	switch r.Status {
	case RebateAllocationStatusProposed:
		return next == RebateAllocationStatusRejected
	case RebateAllocationStatusApproved:
		return next == RebateAllocationStatusWithdrawn
	case RebateAllocationStatusRejected:
		return next == RebateAllocationStatusWithdrawn
	}
	return false
}

func (r *RebateAllocation) MoveTo(next RebateAllocationStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate allocation %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateAllocation) Label() string {
	return fmt.Sprintf("%v %v", "rebate allocation", r.Code)
}

func (r *RebateAllocation) ProjectedVolume() float64 {
	return math.Round((r.Discount+r.Weight)*100) / 100
}

func (r *RebateAllocation) Copy() *RebateAllocation {
	return &RebateAllocation{
		Code:         r.Code,
		Title:        r.Title,
		LeadTimeDays: r.LeadTimeDays,
		Channel:      r.Channel,
		TaxCode:      r.TaxCode,
		Margin:       r.Margin,
		Attempts:     r.Attempts,
		Discount:     r.Discount,
		Approved:     r.Approved,
		Weight:       r.Weight,
		Status:       r.Status,
	}
}

func (r *RebateAllocation) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewRebateAllocation starts a rebate allocation in status proposed.
func NewRebateAllocation(code string, title string) *RebateAllocation {
	return &RebateAllocation{
		Code:         code,
		Title:        title,
		LeadTimeDays: 0,
		Channel:      "",
		TaxCode:      "",
		Margin:       0.0,
		Attempts:     0,
		Discount:     0.0,
		Approved:     false,
		Weight:       0.0,
		Status:       RebateAllocationStatusProposed,
	}
}

// RebateAllocationRule is a rule a rebate allocation must pass. Check returns its problems, or none.
type RebateAllocationRule interface {
	Check(item *RebateAllocation) []string
}

type RebateAllocationMarginRangeRule struct {
	Min float64
	Max float64
}

var _ RebateAllocationRule = (*RebateAllocationMarginRangeRule)(nil)

func (r *RebateAllocationMarginRangeRule) Check(item *RebateAllocation) []string {
	value := item.Margin
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, r.Max))
	}
	return problems
}

type RebateAllocationRequiredChannelRule struct {
	Message string
}

var _ RebateAllocationRule = (*RebateAllocationRequiredChannelRule)(nil)

func (r *RebateAllocationRequiredChannelRule) Check(item *RebateAllocation) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateAllocationCodeLengthRule struct {
	MaxLength int
}

var _ RebateAllocationRule = (*RebateAllocationCodeLengthRule)(nil)

func (r *RebateAllocationCodeLengthRule) Check(item *RebateAllocation) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateAllocationDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ RebateAllocationRule = (*RebateAllocationDiscountRangeRule)(nil)

func (r *RebateAllocationDiscountRangeRule) Check(item *RebateAllocation) []string {
	value := item.Discount
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RebateAllocationTaxCodeLengthRule struct {
	MaxLength int
}

var _ RebateAllocationRule = (*RebateAllocationTaxCodeLengthRule)(nil)

func (r *RebateAllocationTaxCodeLengthRule) Check(item *RebateAllocation) []string {
	size := len(item.TaxCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RebateAllocationValidator runs every rule of a rebate allocation.
type RebateAllocationValidator struct {
	Rules []RebateAllocationRule
}

func (r *RebateAllocationValidator) Validate(item *RebateAllocation) []string {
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

func (r *RebateAllocationValidator) RequireValid(item *RebateAllocation) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateAllocationValidator) ValidateAll(items []*RebateAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateAllocationValidator() *RebateAllocationValidator {
	return &RebateAllocationValidator{
		Rules: []RebateAllocationRule{
			&RebateAllocationMarginRangeRule{Min: 4.0, Max: 3146.5},
			&RebateAllocationRequiredChannelRule{Message: "rebate allocation needs a value"},
			&RebateAllocationCodeLengthRule{MaxLength: 80},
			&RebateAllocationDiscountRangeRule{Min: 1.8, Max: 1456.9},
			&RebateAllocationTaxCodeLengthRule{MaxLength: 255},
		},
	}
}

// RebateAllocationStore keeps rebate allocations by code.
type RebateAllocationStore interface {
	Find(code string) (*RebateAllocation, bool)
	Save(item *RebateAllocation)
	Remove(code string) bool
	List() []*RebateAllocation
}

// MemoryRebateAllocationStore keeps records in memory, in the order they were first saved.
type MemoryRebateAllocationStore struct {
	Items map[string]*RebateAllocation
	Order []string
}

var _ RebateAllocationStore = (*MemoryRebateAllocationStore)(nil)

func (m *MemoryRebateAllocationStore) Find(code string) (*RebateAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateAllocationStore) Save(item *RebateAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateAllocationStore) Remove(code string) bool {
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

func (m *MemoryRebateAllocationStore) List() []*RebateAllocation {
	out := []*RebateAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateAllocationStore() RebateAllocationStore {
	return &MemoryRebateAllocationStore{Items: map[string]*RebateAllocation{}, Order: []string{}}
}

// CachedRebateAllocationStore serves reads from a short-lived cache in front of another store.
type CachedRebateAllocationStore struct {
	Inner  RebateAllocationStore
	Cache  *cache.TTLCache[*RebateAllocation]
	Hits   int
	Misses int
}

var _ RebateAllocationStore = (*CachedRebateAllocationStore)(nil)

func (c *CachedRebateAllocationStore) Find(code string) (*RebateAllocation, bool) {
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

func (c *CachedRebateAllocationStore) Save(item *RebateAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateAllocationStore) List() []*RebateAllocation {
	return c.Inner.List()
}

func NewCachedRebateAllocationStore(inner RebateAllocationStore, ttl int, clockValue clock.Clock) RebateAllocationStore {
	return &CachedRebateAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateAllocation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateAllocationQuery selects rebate allocations. Empty fields match all.
type RebateAllocationQuery struct {
	Channel   string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (r *RebateAllocationQuery) Matches(item *RebateAllocation) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.Margin < r.MinMargin {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateAllocationQuery) Apply(items []*RebateAllocation) []*RebateAllocation {
	matched := collections.Filter(items, func(candidate *RebateAllocation) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateAllocations(store RebateAllocationStore, query *RebateAllocationQuery) []*RebateAllocation {
	return query.Apply(store.List())
}

// RebateAllocationModifier is one step of the rebate allocation calculation.
type RebateAllocationModifier interface {
	Describe() string
	Adjust(item *RebateAllocation, value float64) float64
}

type MinimumRebateAllocationAdjuster struct {
	Minimum float64
}

var _ RebateAllocationModifier = (*MinimumRebateAllocationAdjuster)(nil)

func (m *MinimumRebateAllocationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRebateAllocationAdjuster) Adjust(item *RebateAllocation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedRebateAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RebateAllocationModifier = (*FlaggedRebateAllocationAdjuster)(nil)

func (f *FlaggedRebateAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRebateAllocationAdjuster) Adjust(item *RebateAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapRebateAllocationAdjuster struct {
	Cap float64
}

var _ RebateAllocationModifier = (*CapRebateAllocationAdjuster)(nil)

func (c *CapRebateAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebateAllocationAdjuster) Adjust(item *RebateAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type ChannelRebateAllocationAdjuster struct {
	Factors map[string]float64
}

var _ RebateAllocationModifier = (*ChannelRebateAllocationAdjuster)(nil)

func (c *ChannelRebateAllocationAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelRebateAllocationAdjuster) Adjust(item *RebateAllocation, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// RebateAllocationEngine runs the rebate allocation steps in order and keeps a trace of each.
type RebateAllocationEngine struct {
	Steps   []RebateAllocationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateAllocationEngine) Run(item *RebateAllocation) float64 {
	current := item.ProjectedVolume()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RebateAllocationEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateAllocationEngine) EvaluateAll(items []*RebateAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRebateAllocationEngine(flagsValue *flags.Registry) *RebateAllocationEngine {
	return &RebateAllocationEngine{
		Steps: []RebateAllocationModifier{
			&MinimumRebateAllocationAdjuster{Minimum: 4.7},
			&FlaggedRebateAllocationAdjuster{Flags: flagsValue, Flag: "rebate-allocation-batched", Percent: 2.7},
			&CapRebateAllocationAdjuster{Cap: 2366.0},
			&ChannelRebateAllocationAdjuster{
				Factors: map[string]float64{"retail": 1.19, "central": 1.16, "south": 1.06},
			},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 67794.9,
	}
}

// RebateAllocationView how screens and exports show a rebate allocation.
type RebateAllocationView struct {
	Code             string
	Title            string
	LeadTimeDaysText string
	Channel          string
	TaxCodeText      string
	MarginText       string
	Attempts         string
	Discount         string
	Approved         string
	WeightText       string
	StatusLabel      string
}

func ToRebateAllocationView(item *RebateAllocation) *RebateAllocationView {
	return &RebateAllocationView{
		Code:             item.Code,
		Title:            item.Title,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Channel:          item.Channel,
		TaxCodeText:      text.Truncate(item.TaxCode, 80),
		MarginText:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Attempts:         strconv.Itoa(item.Attempts),
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Approved:         fmt.Sprintf("%v", item.Approved),
		WeightText:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToRebateAllocationViews(items []*RebateAllocation) []*RebateAllocationView {
	views := []*RebateAllocationView{}
	for _, item := range items {
		views = append(views, ToRebateAllocationView(item))
	}
	return views
}

func SumRebateAllocationView(view *RebateAllocationView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedLeadTimeDays) + parsedMargin + float64(parsedAttempts), nil
}

// RebateAllocationWorkflow moves rebate allocations through their life cycle and keeps a journal of what it
// did.
type RebateAllocationWorkflow struct {
	Store     RebateAllocationStore
	Validator *RebateAllocationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RebateAllocationEngine
}

func (r *RebateAllocationWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateAllocationWorkflow) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate allocation %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateAllocationStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *RebateAllocationWorkflow) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate allocation %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateAllocationStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *RebateAllocationWorkflow) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rebate allocation %v not found", code)
	}
	result := r.Engine.Run(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RebateAllocationWorkflow) Sweep(cutoff int) int {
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

func NewRebateAllocationWorkflow(store RebateAllocationStore, clockValue clock.Clock, flagsValue *flags.Registry) *RebateAllocationWorkflow {
	return &RebateAllocationWorkflow{
		Store:     store,
		Validator: DefaultRebateAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRebateAllocationEngine(flagsValue),
	}
}

func RebateAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.99
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyRebateAllocation names the band a rebate allocation score falls in.
func ClassifyRebateAllocation(score float64) string {
	if score < 20.2 {
		return "low"
	}
	if score < 28.3 {
		return "watch"
	}
	if score < 75.1 {
		return "minimal"
	}
	if score < 81.6 {
		return "ok"
	}
	return "elevated"
}

// ProbeRebateAllocation runs the default retry policy against a probe that succeeds late.
func ProbeRebateAllocation() int {
	policy := retry.DefaultPolicy("rebate-allocation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
