// Package proposal holds the primary price ladder proposal records of pricingops's price ladder work, and the
// rules, stores, and calculations around them.
package proposal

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryPriceLadderProposalStatus where a primary price ladder proposal is in its life cycle.
type PrimaryPriceLadderProposalStatus string

const (
	PrimaryPriceLadderProposalStatusOpen     PrimaryPriceLadderProposalStatus = "open"
	PrimaryPriceLadderProposalStatusInReview PrimaryPriceLadderProposalStatus = "in_review"
	PrimaryPriceLadderProposalStatusResolved PrimaryPriceLadderProposalStatus = "resolved"
	PrimaryPriceLadderProposalStatusReopened PrimaryPriceLadderProposalStatus = "reopened"
	PrimaryPriceLadderProposalStatusArchived PrimaryPriceLadderProposalStatus = "archived"
)

// PrimaryPriceLadderProposal is a primary price ladder proposal. Its code is unique within a tenant.
type PrimaryPriceLadderProposal struct {
	Code       string
	Name       string
	ExpiresAt  int
	Country    string
	Attributes map[string]string
	Segment    string
	Brand      string
	Status     PrimaryPriceLadderProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryPriceLadderProposal) IsTerminal() bool {
	switch p.Status {
	case PrimaryPriceLadderProposalStatusArchived:
		return true
	}
	return false
}

func (p *PrimaryPriceLadderProposal) CanMoveTo(next PrimaryPriceLadderProposalStatus) bool {
	switch p.Status {
	case PrimaryPriceLadderProposalStatusOpen:
		switch next {
		case PrimaryPriceLadderProposalStatusInReview, PrimaryPriceLadderProposalStatusReopened:
			return true
		}
		return false
	case PrimaryPriceLadderProposalStatusInReview:
		switch next {
		case PrimaryPriceLadderProposalStatusResolved:
			return true
		}
		return false
	case PrimaryPriceLadderProposalStatusResolved:
		return next == PrimaryPriceLadderProposalStatusReopened || next == PrimaryPriceLadderProposalStatusArchived
	case PrimaryPriceLadderProposalStatusReopened:
		switch next {
		case PrimaryPriceLadderProposalStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryPriceLadderProposal) MoveTo(next PrimaryPriceLadderProposalStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary price ladder proposal %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryPriceLadderProposal) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PrimaryPriceLadderProposal) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PrimaryPriceLadderProposal) MeasuredValue() float64 {
	return float64(p.ExpiresAt)
}

func (p *PrimaryPriceLadderProposal) Copy() *PrimaryPriceLadderProposal {
	return &PrimaryPriceLadderProposal{
		Code:       p.Code,
		Name:       p.Name,
		ExpiresAt:  p.ExpiresAt,
		Country:    p.Country,
		Attributes: p.Attributes,
		Segment:    p.Segment,
		Brand:      p.Brand,
		Status:     p.Status,
	}
}

func (p *PrimaryPriceLadderProposal) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPrimaryPriceLadderProposal starts a primary price ladder proposal in status open.
func NewPrimaryPriceLadderProposal(code string, name string) *PrimaryPriceLadderProposal {
	return &PrimaryPriceLadderProposal{
		Code:       code,
		Name:       name,
		ExpiresAt:  0,
		Country:    "",
		Attributes: map[string]string{},
		Segment:    "",
		Brand:      "",
		Status:     PrimaryPriceLadderProposalStatusOpen,
	}
}

// PrimaryPriceLadderProposalRule is a rule a primary price ladder proposal must pass. Check returns its
// problems, or none.
type PrimaryPriceLadderProposalRule interface {
	Check(item *PrimaryPriceLadderProposal) []string
}

type PrimaryPriceLadderProposalRequiredNameRule struct {
	Message string
}

var _ PrimaryPriceLadderProposalRule = (*PrimaryPriceLadderProposalRequiredNameRule)(nil)

func (p *PrimaryPriceLadderProposalRequiredNameRule) Check(item *PrimaryPriceLadderProposal) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryPriceLadderProposalCodePrefixRule struct {
	Prefix string
}

var _ PrimaryPriceLadderProposalRule = (*PrimaryPriceLadderProposalCodePrefixRule)(nil)

func (p *PrimaryPriceLadderProposalCodePrefixRule) Check(item *PrimaryPriceLadderProposal) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PrimaryPriceLadderProposalRequiredCountryRule struct {
	Message string
}

var _ PrimaryPriceLadderProposalRule = (*PrimaryPriceLadderProposalRequiredCountryRule)(nil)

func (p *PrimaryPriceLadderProposalRequiredCountryRule) Check(item *PrimaryPriceLadderProposal) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryPriceLadderProposalRequiredSegmentRule struct {
	Message string
}

var _ PrimaryPriceLadderProposalRule = (*PrimaryPriceLadderProposalRequiredSegmentRule)(nil)

func (p *PrimaryPriceLadderProposalRequiredSegmentRule) Check(item *PrimaryPriceLadderProposal) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryPriceLadderProposalNameLengthRule struct {
	MaxLength int
}

var _ PrimaryPriceLadderProposalRule = (*PrimaryPriceLadderProposalNameLengthRule)(nil)

func (p *PrimaryPriceLadderProposalNameLengthRule) Check(item *PrimaryPriceLadderProposal) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryPriceLadderProposalExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ PrimaryPriceLadderProposalRule = (*PrimaryPriceLadderProposalExpiresAtRangeRule)(nil)

func (p *PrimaryPriceLadderProposalExpiresAtRangeRule) Check(item *PrimaryPriceLadderProposal) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, p.Max))
	}
	return problems
}

// PrimaryPriceLadderProposalValidator runs every rule of a primary price ladder proposal.
type PrimaryPriceLadderProposalValidator struct {
	Rules []PrimaryPriceLadderProposalRule
}

func (p *PrimaryPriceLadderProposalValidator) Validate(item *PrimaryPriceLadderProposal) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryPriceLadderProposalValidator) RequireValid(item *PrimaryPriceLadderProposal) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryPriceLadderProposalValidator) ValidateAll(items []*PrimaryPriceLadderProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryPriceLadderProposalValidator() *PrimaryPriceLadderProposalValidator {
	return &PrimaryPriceLadderProposalValidator{
		Rules: []PrimaryPriceLadderProposalRule{
			&PrimaryPriceLadderProposalRequiredNameRule{Message: "primary price ladder proposal needs an entry"},
			&PrimaryPriceLadderProposalCodePrefixRule{Prefix: "X"},
			&PrimaryPriceLadderProposalRequiredCountryRule{
				Message: "primary price ladder proposal needs an entry",
			},
			&PrimaryPriceLadderProposalRequiredSegmentRule{
				Message: "primary price ladder proposal needs an entry",
			},
			&PrimaryPriceLadderProposalNameLengthRule{MaxLength: 86400},
			&PrimaryPriceLadderProposalExpiresAtRangeRule{Min: 1000, Max: 86400},
		},
	}
}

// PrimaryPriceLadderProposalStore keeps primary price ladder proposals by code.
type PrimaryPriceLadderProposalStore interface {
	Find(code string) (*PrimaryPriceLadderProposal, bool)
	Save(item *PrimaryPriceLadderProposal)
	Remove(code string) bool
	List() []*PrimaryPriceLadderProposal
}

// MemoryPrimaryPriceLadderProposalStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryPriceLadderProposalStore struct {
	Items map[string]*PrimaryPriceLadderProposal
	Order []string
}

var _ PrimaryPriceLadderProposalStore = (*MemoryPrimaryPriceLadderProposalStore)(nil)

func (m *MemoryPrimaryPriceLadderProposalStore) Find(code string) (*PrimaryPriceLadderProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryPriceLadderProposalStore) Save(item *PrimaryPriceLadderProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryPriceLadderProposalStore) Remove(code string) bool {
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

func (m *MemoryPrimaryPriceLadderProposalStore) List() []*PrimaryPriceLadderProposal {
	out := []*PrimaryPriceLadderProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryPriceLadderProposalStore() PrimaryPriceLadderProposalStore {
	return &MemoryPrimaryPriceLadderProposalStore{
		Items: map[string]*PrimaryPriceLadderProposal{},
		Order: []string{},
	}
}

// CachedPrimaryPriceLadderProposalStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryPriceLadderProposalStore struct {
	Inner  PrimaryPriceLadderProposalStore
	Cache  *cache.TTLCache[*PrimaryPriceLadderProposal]
	Hits   int
	Misses int
}

var _ PrimaryPriceLadderProposalStore = (*CachedPrimaryPriceLadderProposalStore)(nil)

func (c *CachedPrimaryPriceLadderProposalStore) Find(code string) (*PrimaryPriceLadderProposal, bool) {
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

func (c *CachedPrimaryPriceLadderProposalStore) Save(item *PrimaryPriceLadderProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryPriceLadderProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryPriceLadderProposalStore) List() []*PrimaryPriceLadderProposal {
	return c.Inner.List()
}

func NewCachedPrimaryPriceLadderProposalStore(inner PrimaryPriceLadderProposalStore, ttl int, clockValue clock.Clock) PrimaryPriceLadderProposalStore {
	return &CachedPrimaryPriceLadderProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryPriceLadderProposal](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryPriceLadderProposalQuery selects primary price ladder proposals. Empty fields match all.
type PrimaryPriceLadderProposalQuery struct {
	Country      string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (p *PrimaryPriceLadderProposalQuery) Matches(item *PrimaryPriceLadderProposal) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.ExpiresAt < p.MinExpiresAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryPriceLadderProposalQuery) Apply(items []*PrimaryPriceLadderProposal) []*PrimaryPriceLadderProposal {
	matched := collections.Filter(items, func(candidate *PrimaryPriceLadderProposal) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryPriceLadderProposals(store PrimaryPriceLadderProposalStore, query *PrimaryPriceLadderProposalQuery) []*PrimaryPriceLadderProposal {
	return query.Apply(store.List())
}

// PrimaryPriceLadderProposalStep is one step of the primary price ladder proposal calculation.
type PrimaryPriceLadderProposalStep interface {
	Describe() string
	Adjust(item *PrimaryPriceLadderProposal, value float64) float64
}

type TieredPrimaryPriceLadderProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryPriceLadderProposalStep = (*TieredPrimaryPriceLadderProposalAdjuster)(nil)

func (tpplpa *TieredPrimaryPriceLadderProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpplpa.Bounds))
}

func (tpplpa *TieredPrimaryPriceLadderProposalAdjuster) Adjust(item *PrimaryPriceLadderProposal, value float64) float64 {
	for index := range len(tpplpa.Bounds) {
		if value <= tpplpa.Bounds[index] && index < len(tpplpa.Rates) {
			return value * tpplpa.Rates[index]
		}
	}
	return value
}

type CapPrimaryPriceLadderProposalAdjuster struct {
	Cap float64
}

var _ PrimaryPriceLadderProposalStep = (*CapPrimaryPriceLadderProposalAdjuster)(nil)

func (c *CapPrimaryPriceLadderProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryPriceLadderProposalAdjuster) Adjust(item *PrimaryPriceLadderProposal, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumPrimaryPriceLadderProposalAdjuster struct {
	Minimum float64
}

var _ PrimaryPriceLadderProposalStep = (*MinimumPrimaryPriceLadderProposalAdjuster)(nil)

func (m *MinimumPrimaryPriceLadderProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPrimaryPriceLadderProposalAdjuster) Adjust(item *PrimaryPriceLadderProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentPrimaryPriceLadderProposalAdjuster struct {
	Percent float64
}

var _ PrimaryPriceLadderProposalStep = (*PercentPrimaryPriceLadderProposalAdjuster)(nil)

func (p *PercentPrimaryPriceLadderProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryPriceLadderProposalAdjuster) Adjust(item *PrimaryPriceLadderProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CountryPrimaryPriceLadderProposalAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryPriceLadderProposalStep = (*CountryPrimaryPriceLadderProposalAdjuster)(nil)

func (c *CountryPrimaryPriceLadderProposalAdjuster) Describe() string {
	return "by country"
}

func (c *CountryPrimaryPriceLadderProposalAdjuster) Adjust(item *PrimaryPriceLadderProposal, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PrimaryPriceLadderProposalExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryPriceLadderProposalStep = (*PrimaryPriceLadderProposalExpiresAtOffsetAdjuster)(nil)

func (p *PrimaryPriceLadderProposalExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", p.Weight)
}

func (p *PrimaryPriceLadderProposalExpiresAtOffsetAdjuster) Adjust(item *PrimaryPriceLadderProposal, value float64) float64 {
	return value + float64(item.ExpiresAt)*p.Weight
}

// PrimaryPriceLadderProposalEngine runs the primary price ladder proposal steps in order and keeps a trace of
// each.
type PrimaryPriceLadderProposalEngine struct {
	Steps   []PrimaryPriceLadderProposalStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryPriceLadderProposalEngine) Evaluate(item *PrimaryPriceLadderProposal) float64 {
	current := item.MeasuredValue()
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

func (p *PrimaryPriceLadderProposalEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryPriceLadderProposalEngine) EvaluateAll(items []*PrimaryPriceLadderProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPrimaryPriceLadderProposalEngine() *PrimaryPriceLadderProposalEngine {
	return &PrimaryPriceLadderProposalEngine{
		Steps: []PrimaryPriceLadderProposalStep{
			&TieredPrimaryPriceLadderProposalAdjuster{
				Bounds: []float64{867.0, 4468.0, 9942.0},
				Rates:  []float64{1.06, 0.92, 1.1},
			},
			&CapPrimaryPriceLadderProposalAdjuster{Cap: 17544.0},
			&MinimumPrimaryPriceLadderProposalAdjuster{Minimum: 25.3},
			&PercentPrimaryPriceLadderProposalAdjuster{Percent: 19.1},
			&CountryPrimaryPriceLadderProposalAdjuster{
				Factors: map[string]float64{"online": 0.89, "east": 1.37, "retail": 0.81},
			},
			&PrimaryPriceLadderProposalExpiresAtOffsetAdjuster{Weight: 1.59},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 32005.9,
	}
}

// PrimaryPriceLadderProposalView how screens and exports show a primary price ladder proposal.
type PrimaryPriceLadderProposalView struct {
	CodeText      string
	NameText      string
	ExpiresAtText string
	Country       string
	Segment       string
	Brand         string
	StatusLabel   string
}

func ToPrimaryPriceLadderProposalView(item *PrimaryPriceLadderProposal) *PrimaryPriceLadderProposalView {
	return &PrimaryPriceLadderProposalView{
		CodeText:      text.Truncate(item.Code, 80),
		NameText:      item.Name,
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		Country:       item.Country,
		Segment:       item.Segment,
		Brand:         item.Brand,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryPriceLadderProposalViews(items []*PrimaryPriceLadderProposal) []*PrimaryPriceLadderProposalView {
	views := []*PrimaryPriceLadderProposalView{}
	for _, item := range items {
		views = append(views, ToPrimaryPriceLadderProposalView(item))
	}
	return views
}

func SumPrimaryPriceLadderProposalView(view *PrimaryPriceLadderProposalView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedExpiresAt), nil
}

// PrimaryPriceLadderProposalWorkflow moves primary price ladder proposals through their life cycle and keeps
// a journal of what it did.
type PrimaryPriceLadderProposalWorkflow struct {
	Store     PrimaryPriceLadderProposalStore
	Validator *PrimaryPriceLadderProposalValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PrimaryPriceLadderProposalEngine
}

func (p *PrimaryPriceLadderProposalWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryPriceLadderProposalWorkflow) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary price ladder proposal %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryPriceLadderProposalStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (p *PrimaryPriceLadderProposalWorkflow) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary price ladder proposal %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryPriceLadderProposalStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (p *PrimaryPriceLadderProposalWorkflow) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("primary price ladder proposal %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PrimaryPriceLadderProposalWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewPrimaryPriceLadderProposalWorkflow(store PrimaryPriceLadderProposalStore, clockValue clock.Clock) *PrimaryPriceLadderProposalWorkflow {
	return &PrimaryPriceLadderProposalWorkflow{
		Store:     store,
		Validator: DefaultPrimaryPriceLadderProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPrimaryPriceLadderProposalEngine(),
	}
}

func PrimaryPriceLadderProposalBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// PrimaryPriceLadderProposalBudgetFit counts how many amounts fit in a budget of 58067.0, in order.
func PrimaryPriceLadderProposalBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 58067.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PrimaryPriceLadderProposalWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.53
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
