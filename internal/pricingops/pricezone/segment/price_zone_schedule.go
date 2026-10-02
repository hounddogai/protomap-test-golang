package segment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceZoneScheduleStatus where a price zone schedule is in its life cycle.
type PriceZoneScheduleStatus string

const (
	PriceZoneScheduleStatusProposed  PriceZoneScheduleStatus = "proposed"
	PriceZoneScheduleStatusApproved  PriceZoneScheduleStatus = "approved"
	PriceZoneScheduleStatusRejected  PriceZoneScheduleStatus = "rejected"
	PriceZoneScheduleStatusWithdrawn PriceZoneScheduleStatus = "withdrawn"
)

// PriceZoneSchedule is a price zone schedule as the price zone team keeps it.
type PriceZoneSchedule struct {
	Code      string
	Label     string
	UpdatedAt int
	Amount    float64
	Minimum   float64
	Revision  int
	Status    PriceZoneScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneSchedule) IsTerminal() bool {
	switch p.Status {
	case PriceZoneScheduleStatusWithdrawn:
		return true
	}
	return false
}

func (p *PriceZoneSchedule) CanMoveTo(next PriceZoneScheduleStatus) bool {
	switch p.Status {
	case PriceZoneScheduleStatusProposed:
		return next == PriceZoneScheduleStatusApproved
	case PriceZoneScheduleStatusApproved:
		return next == PriceZoneScheduleStatusRejected
	case PriceZoneScheduleStatusRejected:
		switch next {
		case PriceZoneScheduleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (p *PriceZoneSchedule) MoveTo(next PriceZoneScheduleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone schedule %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	p.Revision += 1
	return nil
}

func (p *PriceZoneSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PriceZoneSchedule) WeightedExposure() float64 {
	return math.Round(p.Minimum*p.Amount*100) / 100
}

func (p *PriceZoneSchedule) Copy() *PriceZoneSchedule {
	return &PriceZoneSchedule{
		Code:      p.Code,
		Label:     p.Label,
		UpdatedAt: p.UpdatedAt,
		Amount:    p.Amount,
		Minimum:   p.Minimum,
		Revision:  p.Revision,
		Status:    p.Status,
	}
}

func (p *PriceZoneSchedule) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPriceZoneSchedule starts a price zone schedule in status proposed.
func NewPriceZoneSchedule(code string, label string) *PriceZoneSchedule {
	return &PriceZoneSchedule{
		Code:      code,
		Label:     label,
		UpdatedAt: 0,
		Amount:    0.0,
		Minimum:   0.0,
		Revision:  0,
		Status:    PriceZoneScheduleStatusProposed,
	}
}

// PriceZoneScheduleRule is a rule a price zone schedule must pass. Check returns its problems, or none.
type PriceZoneScheduleRule interface {
	Check(item *PriceZoneSchedule) []string
}

type PriceZoneScheduleAllowedCodeRule struct {
	Allowed []string
}

var _ PriceZoneScheduleRule = (*PriceZoneScheduleAllowedCodeRule)(nil)

func (p *PriceZoneScheduleAllowedCodeRule) Check(item *PriceZoneSchedule) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

type PriceZoneScheduleLabelLengthRule struct {
	MaxLength int
}

var _ PriceZoneScheduleRule = (*PriceZoneScheduleLabelLengthRule)(nil)

func (p *PriceZoneScheduleLabelLengthRule) Check(item *PriceZoneSchedule) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneScheduleMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ PriceZoneScheduleRule = (*PriceZoneScheduleMinimumRangeRule)(nil)

func (p *PriceZoneScheduleMinimumRangeRule) Check(item *PriceZoneSchedule) []string {
	value := item.Minimum
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, p.Max))
	}
	return problems
}

type PriceZoneScheduleCodePrefixRule struct {
	Prefix string
}

var _ PriceZoneScheduleRule = (*PriceZoneScheduleCodePrefixRule)(nil)

func (p *PriceZoneScheduleCodePrefixRule) Check(item *PriceZoneSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PriceZoneScheduleAmountRangeRule struct {
	Min float64
	Max float64
}

var _ PriceZoneScheduleRule = (*PriceZoneScheduleAmountRangeRule)(nil)

func (p *PriceZoneScheduleAmountRangeRule) Check(item *PriceZoneSchedule) []string {
	value := item.Amount
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, p.Max))
	}
	return problems
}

// PriceZoneScheduleValidator runs every rule of a price zone schedule.
type PriceZoneScheduleValidator struct {
	Rules []PriceZoneScheduleRule
}

func (p *PriceZoneScheduleValidator) Validate(item *PriceZoneSchedule) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceZoneScheduleValidator) RequireValid(item *PriceZoneSchedule) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneScheduleValidator) ValidateAll(items []*PriceZoneSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneScheduleValidator() *PriceZoneScheduleValidator {
	return &PriceZoneScheduleValidator{
		Rules: []PriceZoneScheduleRule{
			&PriceZoneScheduleAllowedCodeRule{Allowed: []string{"strict", "capped", "fallback"}},
			&PriceZoneScheduleLabelLengthRule{MaxLength: 3600},
			&PriceZoneScheduleMinimumRangeRule{Min: 5.4, Max: 73.7},
			&PriceZoneScheduleCodePrefixRule{Prefix: "REF"},
			&PriceZoneScheduleAmountRangeRule{Min: 4.4, Max: 4746.7},
		},
	}
}

// PriceZoneScheduleStore keeps price zone schedules by code.
type PriceZoneScheduleStore interface {
	Find(code string) (*PriceZoneSchedule, bool)
	Save(item *PriceZoneSchedule)
	Remove(code string) bool
	List() []*PriceZoneSchedule
}

// MemoryPriceZoneScheduleStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneScheduleStore struct {
	Items map[string]*PriceZoneSchedule
	Order []string
}

var _ PriceZoneScheduleStore = (*MemoryPriceZoneScheduleStore)(nil)

func (m *MemoryPriceZoneScheduleStore) Find(code string) (*PriceZoneSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneScheduleStore) Save(item *PriceZoneSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneScheduleStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneScheduleStore) List() []*PriceZoneSchedule {
	out := []*PriceZoneSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneScheduleStore() PriceZoneScheduleStore {
	return &MemoryPriceZoneScheduleStore{Items: map[string]*PriceZoneSchedule{}, Order: []string{}}
}

// CachedPriceZoneScheduleStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneScheduleStore struct {
	Inner  PriceZoneScheduleStore
	Cache  *cache.TTLCache[*PriceZoneSchedule]
	Hits   int
	Misses int
}

var _ PriceZoneScheduleStore = (*CachedPriceZoneScheduleStore)(nil)

func (c *CachedPriceZoneScheduleStore) Find(code string) (*PriceZoneSchedule, bool) {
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

func (c *CachedPriceZoneScheduleStore) Save(item *PriceZoneSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneScheduleStore) List() []*PriceZoneSchedule {
	return c.Inner.List()
}

func NewCachedPriceZoneScheduleStore(inner PriceZoneScheduleStore, ttl int, clockValue clock.Clock) PriceZoneScheduleStore {
	return &CachedPriceZoneScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneSchedule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneScheduleQuery selects price zone schedules. Empty fields match all.
type PriceZoneScheduleQuery struct {
	Label        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (p *PriceZoneScheduleQuery) Matches(item *PriceZoneSchedule) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.UpdatedAt < p.MinUpdatedAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneScheduleQuery) Apply(items []*PriceZoneSchedule) []*PriceZoneSchedule {
	matched := collections.Filter(items, func(candidate *PriceZoneSchedule) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneSchedules(store PriceZoneScheduleStore, query *PriceZoneScheduleQuery) []*PriceZoneSchedule {
	return query.Apply(store.List())
}

// PriceZoneScheduleView how screens and exports show a price zone schedule.
type PriceZoneScheduleView struct {
	Code        string
	Label       string
	UpdatedAt   string
	Amount      string
	MinimumText string
	Revision    string
	StatusLabel string
}

func ToPriceZoneScheduleView(item *PriceZoneSchedule) *PriceZoneScheduleView {
	return &PriceZoneScheduleView{
		Code:        item.Code,
		Label:       item.Label,
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Revision:    strconv.Itoa(item.Revision),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneScheduleViews(items []*PriceZoneSchedule) []*PriceZoneScheduleView {
	views := []*PriceZoneScheduleView{}
	for _, item := range items {
		views = append(views, ToPriceZoneScheduleView(item))
	}
	return views
}

func SumPriceZoneScheduleView(view *PriceZoneScheduleView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedAmount + parsedMinimum, nil
}

// PriceZoneScheduleWorkflow moves price zone schedules through their life cycle and keeps a journal of what
// it did.
type PriceZoneScheduleWorkflow struct {
	Store     PriceZoneScheduleStore
	Validator *PriceZoneScheduleValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PriceZoneScheduleWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceZoneScheduleWorkflow) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone schedule %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceZoneScheduleStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (p *PriceZoneScheduleWorkflow) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone schedule %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceZoneScheduleStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (p *PriceZoneScheduleWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPriceZoneScheduleWorkflow(store PriceZoneScheduleStore, clockValue clock.Clock) *PriceZoneScheduleWorkflow {
	return &PriceZoneScheduleWorkflow{
		Store:     store,
		Validator: DefaultPriceZoneScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func PriceZoneScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.17
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbePriceZoneSchedule runs the default retry policy against a probe that succeeds late.
func ProbePriceZoneSchedule() int {
	policy := retry.DefaultPolicy("price-zone-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
