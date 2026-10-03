package bundle

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryPayoutHoldAgreementStatus where a primary payout hold agreement is in its life cycle.
type PrimaryPayoutHoldAgreementStatus string

const (
	PrimaryPayoutHoldAgreementStatusDraft     PrimaryPayoutHoldAgreementStatus = "draft"
	PrimaryPayoutHoldAgreementStatusPending   PrimaryPayoutHoldAgreementStatus = "pending"
	PrimaryPayoutHoldAgreementStatusActive    PrimaryPayoutHoldAgreementStatus = "active"
	PrimaryPayoutHoldAgreementStatusSuspended PrimaryPayoutHoldAgreementStatus = "suspended"
	PrimaryPayoutHoldAgreementStatusClosed    PrimaryPayoutHoldAgreementStatus = "closed"
)

// PrimaryPayoutHoldAgreement is the record of a primary payout hold agreement and its current status.
type PrimaryPayoutHoldAgreement struct {
	Code       string
	Title      string
	Retries    int
	VendorID   string
	BatchSize  int
	Threshold  float64
	Approved   bool
	Pinned     bool
	MarginRate float64
	Cost       float64
	Name       string
	Status     PrimaryPayoutHoldAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryPayoutHoldAgreement) IsTerminal() bool {
	switch p.Status {
	case PrimaryPayoutHoldAgreementStatusClosed:
		return true
	}
	return false
}

func (p *PrimaryPayoutHoldAgreement) CanMoveTo(next PrimaryPayoutHoldAgreementStatus) bool {
	switch p.Status {
	case PrimaryPayoutHoldAgreementStatusDraft:
		return next == PrimaryPayoutHoldAgreementStatusActive || next == PrimaryPayoutHoldAgreementStatusSuspended
	case PrimaryPayoutHoldAgreementStatusPending:
		switch next {
		case PrimaryPayoutHoldAgreementStatusSuspended:
			return true
		}
		return false
	case PrimaryPayoutHoldAgreementStatusActive:
		return next == PrimaryPayoutHoldAgreementStatusSuspended || next == PrimaryPayoutHoldAgreementStatusClosed
	case PrimaryPayoutHoldAgreementStatusSuspended:
		switch next {
		case PrimaryPayoutHoldAgreementStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryPayoutHoldAgreement) MoveTo(next PrimaryPayoutHoldAgreementStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary payout hold agreement %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryPayoutHoldAgreement) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Title)
}

func (p *PrimaryPayoutHoldAgreement) EffectiveVolume() float64 {
	return math.Round((p.MarginRate-p.Threshold)*100) / 100
}

func (p *PrimaryPayoutHoldAgreement) Copy() *PrimaryPayoutHoldAgreement {
	return &PrimaryPayoutHoldAgreement{
		Code:       p.Code,
		Title:      p.Title,
		Retries:    p.Retries,
		VendorID:   p.VendorID,
		BatchSize:  p.BatchSize,
		Threshold:  p.Threshold,
		Approved:   p.Approved,
		Pinned:     p.Pinned,
		MarginRate: p.MarginRate,
		Cost:       p.Cost,
		Name:       p.Name,
		Status:     p.Status,
	}
}

func (p *PrimaryPayoutHoldAgreement) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPrimaryPayoutHoldAgreement starts a primary payout hold agreement in status draft.
func NewPrimaryPayoutHoldAgreement(code string, title string) *PrimaryPayoutHoldAgreement {
	return &PrimaryPayoutHoldAgreement{
		Code:       code,
		Title:      title,
		Retries:    0,
		VendorID:   "",
		BatchSize:  0,
		Threshold:  0.0,
		Approved:   false,
		Pinned:     false,
		MarginRate: 0.0,
		Cost:       0.0,
		Name:       "",
		Status:     PrimaryPayoutHoldAgreementStatusDraft,
	}
}

// PrimaryPayoutHoldAgreementRule is a rule a primary payout hold agreement must pass. Check returns its
// problems, or none.
type PrimaryPayoutHoldAgreementRule interface {
	Check(item *PrimaryPayoutHoldAgreement) []string
}

type PrimaryPayoutHoldAgreementAllowedTitleRule struct {
	Allowed []string
}

var _ PrimaryPayoutHoldAgreementRule = (*PrimaryPayoutHoldAgreementAllowedTitleRule)(nil)

func (p *PrimaryPayoutHoldAgreementAllowedTitleRule) Check(item *PrimaryPayoutHoldAgreement) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is expired", item.Title)}
	}
	return []string{}
}

type PrimaryPayoutHoldAgreementRequiredNameRule struct {
	Message string
}

var _ PrimaryPayoutHoldAgreementRule = (*PrimaryPayoutHoldAgreementRequiredNameRule)(nil)

func (p *PrimaryPayoutHoldAgreementRequiredNameRule) Check(item *PrimaryPayoutHoldAgreement) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryPayoutHoldAgreementCodePrefixRule struct {
	Prefix string
}

var _ PrimaryPayoutHoldAgreementRule = (*PrimaryPayoutHoldAgreementCodePrefixRule)(nil)

func (p *PrimaryPayoutHoldAgreementCodePrefixRule) Check(item *PrimaryPayoutHoldAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PrimaryPayoutHoldAgreementApprovedGuardRule struct {
	Limit int
}

var _ PrimaryPayoutHoldAgreementRule = (*PrimaryPayoutHoldAgreementApprovedGuardRule)(nil)

func (p *PrimaryPayoutHoldAgreementApprovedGuardRule) Check(item *PrimaryPayoutHoldAgreement) []string {
	if item.Approved && item.Retries > p.Limit {
		return []string{fmt.Sprintf("retries %v exceeds %v while approved", item.Retries, p.Limit)}
	}
	return []string{}
}

type PrimaryPayoutHoldAgreementRetriesRangeRule struct {
	Min int
	Max int
}

var _ PrimaryPayoutHoldAgreementRule = (*PrimaryPayoutHoldAgreementRetriesRangeRule)(nil)

func (p *PrimaryPayoutHoldAgreementRetriesRangeRule) Check(item *PrimaryPayoutHoldAgreement) []string {
	value := item.Retries
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryPayoutHoldAgreementRequiredCodeRule struct {
	Message string
}

var _ PrimaryPayoutHoldAgreementRule = (*PrimaryPayoutHoldAgreementRequiredCodeRule)(nil)

func (p *PrimaryPayoutHoldAgreementRequiredCodeRule) Check(item *PrimaryPayoutHoldAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PrimaryPayoutHoldAgreementValidator runs every rule of a primary payout hold agreement.
type PrimaryPayoutHoldAgreementValidator struct {
	Rules []PrimaryPayoutHoldAgreementRule
}

func (p *PrimaryPayoutHoldAgreementValidator) Validate(item *PrimaryPayoutHoldAgreement) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PrimaryPayoutHoldAgreementValidator) RequireValid(item *PrimaryPayoutHoldAgreement) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryPayoutHoldAgreementValidator) ValidateAll(items []*PrimaryPayoutHoldAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryPayoutHoldAgreementValidator() *PrimaryPayoutHoldAgreementValidator {
	return &PrimaryPayoutHoldAgreementValidator{
		Rules: []PrimaryPayoutHoldAgreementRule{
			&PrimaryPayoutHoldAgreementAllowedTitleRule{Allowed: []string{}},
			&PrimaryPayoutHoldAgreementRequiredNameRule{Message: "primary payout hold agreement needs a value"},
			&PrimaryPayoutHoldAgreementCodePrefixRule{Prefix: "REF"},
			&PrimaryPayoutHoldAgreementApprovedGuardRule{Limit: 80},
			&PrimaryPayoutHoldAgreementRetriesRangeRule{Min: 255, Max: 255},
			&PrimaryPayoutHoldAgreementRequiredCodeRule{Message: "primary payout hold agreement needs a value"},
		},
	}
}

// PrimaryPayoutHoldAgreementStore keeps primary payout hold agreements by code.
type PrimaryPayoutHoldAgreementStore interface {
	Find(code string) (*PrimaryPayoutHoldAgreement, bool)
	Save(item *PrimaryPayoutHoldAgreement)
	Remove(code string) bool
	List() []*PrimaryPayoutHoldAgreement
}

// MemoryPrimaryPayoutHoldAgreementStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryPayoutHoldAgreementStore struct {
	Items map[string]*PrimaryPayoutHoldAgreement
	Order []string
}

var _ PrimaryPayoutHoldAgreementStore = (*MemoryPrimaryPayoutHoldAgreementStore)(nil)

func (m *MemoryPrimaryPayoutHoldAgreementStore) Find(code string) (*PrimaryPayoutHoldAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryPayoutHoldAgreementStore) Save(item *PrimaryPayoutHoldAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryPayoutHoldAgreementStore) Remove(code string) bool {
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

func (m *MemoryPrimaryPayoutHoldAgreementStore) List() []*PrimaryPayoutHoldAgreement {
	out := []*PrimaryPayoutHoldAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryPayoutHoldAgreementStore() PrimaryPayoutHoldAgreementStore {
	return &MemoryPrimaryPayoutHoldAgreementStore{
		Items: map[string]*PrimaryPayoutHoldAgreement{},
		Order: []string{},
	}
}

// CachedPrimaryPayoutHoldAgreementStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryPayoutHoldAgreementStore struct {
	Inner  PrimaryPayoutHoldAgreementStore
	Cache  *cache.TTLCache[*PrimaryPayoutHoldAgreement]
	Hits   int
	Misses int
}

var _ PrimaryPayoutHoldAgreementStore = (*CachedPrimaryPayoutHoldAgreementStore)(nil)

func (c *CachedPrimaryPayoutHoldAgreementStore) Find(code string) (*PrimaryPayoutHoldAgreement, bool) {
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

func (c *CachedPrimaryPayoutHoldAgreementStore) Save(item *PrimaryPayoutHoldAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryPayoutHoldAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryPayoutHoldAgreementStore) List() []*PrimaryPayoutHoldAgreement {
	return c.Inner.List()
}

func NewCachedPrimaryPayoutHoldAgreementStore(inner PrimaryPayoutHoldAgreementStore, ttl int, clockValue clock.Clock) PrimaryPayoutHoldAgreementStore {
	return &CachedPrimaryPayoutHoldAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryPayoutHoldAgreement](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryPayoutHoldAgreementQuery selects primary payout hold agreements. Empty fields match all.
type PrimaryPayoutHoldAgreementQuery struct {
	Title        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (p *PrimaryPayoutHoldAgreementQuery) Matches(item *PrimaryPayoutHoldAgreement) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.BatchSize < p.MinBatchSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryPayoutHoldAgreementQuery) Apply(items []*PrimaryPayoutHoldAgreement) []*PrimaryPayoutHoldAgreement {
	matched := collections.Filter(items, func(candidate *PrimaryPayoutHoldAgreement) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryPayoutHoldAgreements(store PrimaryPayoutHoldAgreementStore, query *PrimaryPayoutHoldAgreementQuery) []*PrimaryPayoutHoldAgreement {
	return query.Apply(store.List())
}

// PrimaryPayoutHoldAgreementAdjuster is one step of the primary payout hold agreement calculation.
type PrimaryPayoutHoldAgreementAdjuster interface {
	Describe() string
	Adjust(item *PrimaryPayoutHoldAgreement, value float64) float64
}

type TitlePrimaryPayoutHoldAgreementAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryPayoutHoldAgreementAdjuster = (*TitlePrimaryPayoutHoldAgreementAdjuster)(nil)

func (tpphaa *TitlePrimaryPayoutHoldAgreementAdjuster) Describe() string {
	return "by title"
}

func (tpphaa *TitlePrimaryPayoutHoldAgreementAdjuster) Adjust(item *PrimaryPayoutHoldAgreement, value float64) float64 {
	factor, ok := tpphaa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingPrimaryPayoutHoldAgreementAdjuster struct {
	Step float64
}

var _ PrimaryPayoutHoldAgreementAdjuster = (*RoundingPrimaryPayoutHoldAgreementAdjuster)(nil)

func (r *RoundingPrimaryPayoutHoldAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryPayoutHoldAgreementAdjuster) Adjust(item *PrimaryPayoutHoldAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPrimaryPayoutHoldAgreementAdjuster struct {
	Cap float64
}

var _ PrimaryPayoutHoldAgreementAdjuster = (*CapPrimaryPayoutHoldAgreementAdjuster)(nil)

func (c *CapPrimaryPayoutHoldAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryPayoutHoldAgreementAdjuster) Adjust(item *PrimaryPayoutHoldAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type PrimaryPayoutHoldAgreementBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryPayoutHoldAgreementAdjuster = (*PrimaryPayoutHoldAgreementBatchSizeOffsetAdjuster)(nil)

func (p *PrimaryPayoutHoldAgreementBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", p.Weight)
}

func (p *PrimaryPayoutHoldAgreementBatchSizeOffsetAdjuster) Adjust(item *PrimaryPayoutHoldAgreement, value float64) float64 {
	return value + float64(item.BatchSize)*p.Weight
}

type TieredPrimaryPayoutHoldAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryPayoutHoldAgreementAdjuster = (*TieredPrimaryPayoutHoldAgreementAdjuster)(nil)

func (tpphaa *TieredPrimaryPayoutHoldAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpphaa.Bounds))
}

func (tpphaa *TieredPrimaryPayoutHoldAgreementAdjuster) Adjust(item *PrimaryPayoutHoldAgreement, value float64) float64 {
	for index := range len(tpphaa.Bounds) {
		if value <= tpphaa.Bounds[index] && index < len(tpphaa.Rates) {
			return value * tpphaa.Rates[index]
		}
	}
	return value
}

// PrimaryPayoutHoldAgreementEngine runs the primary payout hold agreement steps in order and keeps a trace of
// each.
type PrimaryPayoutHoldAgreementEngine struct {
	Steps   []PrimaryPayoutHoldAgreementAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryPayoutHoldAgreementEngine) Evaluate(item *PrimaryPayoutHoldAgreement) float64 {
	current := item.EffectiveVolume()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PrimaryPayoutHoldAgreementEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryPayoutHoldAgreementEngine) EvaluateAll(items []*PrimaryPayoutHoldAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPrimaryPayoutHoldAgreementEngine() *PrimaryPayoutHoldAgreementEngine {
	return &PrimaryPayoutHoldAgreementEngine{
		Steps: []PrimaryPayoutHoldAgreementAdjuster{
			&TitlePrimaryPayoutHoldAgreementAdjuster{Factors: map[string]float64{"central": 1.23}},
			&RoundingPrimaryPayoutHoldAgreementAdjuster{Step: 0.1},
			&CapPrimaryPayoutHoldAgreementAdjuster{Cap: 565.0},
			&PrimaryPayoutHoldAgreementBatchSizeOffsetAdjuster{Weight: 1.38},
			&TieredPrimaryPayoutHoldAgreementAdjuster{
				Bounds: []float64{800.0, 2456.0, 7610.0, 9586.0},
				Rates:  []float64{0.83, 1.06, 1.05, 1.09},
			},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 19963.6,
	}
}

// PrimaryPayoutHoldAgreementWorkflow moves primary payout hold agreements through their life cycle and keeps
// a journal of what it did.
type PrimaryPayoutHoldAgreementWorkflow struct {
	Store     PrimaryPayoutHoldAgreementStore
	Validator *PrimaryPayoutHoldAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PrimaryPayoutHoldAgreementEngine
}

func (p *PrimaryPayoutHoldAgreementWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryPayoutHoldAgreementWorkflow) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary payout hold agreement %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryPayoutHoldAgreementStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (p *PrimaryPayoutHoldAgreementWorkflow) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary payout hold agreement %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryPayoutHoldAgreementStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (p *PrimaryPayoutHoldAgreementWorkflow) Quote(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("primary payout hold agreement %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PrimaryPayoutHoldAgreementWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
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

func NewPrimaryPayoutHoldAgreementWorkflow(store PrimaryPayoutHoldAgreementStore, clockValue clock.Clock) *PrimaryPayoutHoldAgreementWorkflow {
	return &PrimaryPayoutHoldAgreementWorkflow{
		Store:     store,
		Validator: DefaultPrimaryPayoutHoldAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPrimaryPayoutHoldAgreementEngine(),
	}
}

func PrimaryPayoutHoldAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.01
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// PrimaryPayoutHoldAgreementBudgetFit counts how many amounts fit in a budget of 8783.0, in order.
func PrimaryPayoutHoldAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 8783.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
