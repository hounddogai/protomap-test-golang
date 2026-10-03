package rule

import (
	"fmt"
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

// PromoPlanReservationStatus where a promo plan reservation is in its life cycle.
type PromoPlanReservationStatus string

const (
	PromoPlanReservationStatusCreated   PromoPlanReservationStatus = "created"
	PromoPlanReservationStatusValidated PromoPlanReservationStatus = "validated"
	PromoPlanReservationStatusPublished PromoPlanReservationStatus = "published"
	PromoPlanReservationStatusRetired   PromoPlanReservationStatus = "retired"
)

// PromoPlanReservation is the record of a promo plan reservation and its current status.
type PromoPlanReservation struct {
	Code     string
	Name     string
	Quantity int
	Brand    string
	Archived bool
	Status   PromoPlanReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanReservation) IsTerminal() bool {
	switch p.Status {
	case PromoPlanReservationStatusRetired:
		return true
	}
	return false
}

func (p *PromoPlanReservation) CanMoveTo(next PromoPlanReservationStatus) bool {
	switch p.Status {
	case PromoPlanReservationStatusCreated:
		return next == PromoPlanReservationStatusPublished || next == PromoPlanReservationStatusRetired
	case PromoPlanReservationStatusValidated:
		return next == PromoPlanReservationStatusPublished
	case PromoPlanReservationStatusPublished:
		return next == PromoPlanReservationStatusRetired
	}
	return false
}

func (p *PromoPlanReservation) MoveTo(next PromoPlanReservationStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan reservation %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PromoPlanReservation) Label() string {
	return fmt.Sprintf("%v %v", "promo plan reservation", p.Code)
}

func (p *PromoPlanReservation) MeasuredValue() float64 {
	return float64(p.Quantity)
}

func (p *PromoPlanReservation) Copy() *PromoPlanReservation {
	return &PromoPlanReservation{
		Code:     p.Code,
		Name:     p.Name,
		Quantity: p.Quantity,
		Brand:    p.Brand,
		Archived: p.Archived,
		Status:   p.Status,
	}
}

func (p *PromoPlanReservation) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPromoPlanReservation starts a promo plan reservation in status created.
func NewPromoPlanReservation(code string, name string) *PromoPlanReservation {
	return &PromoPlanReservation{
		Code:     code,
		Name:     name,
		Quantity: 0,
		Brand:    "",
		Archived: false,
		Status:   PromoPlanReservationStatusCreated,
	}
}

// PromoPlanReservationRule is a rule a promo plan reservation must pass. Check returns its problems, or none.
type PromoPlanReservationRule interface {
	Check(item *PromoPlanReservation) []string
}

type PromoPlanReservationAllowedCodeRule struct {
	Allowed []string
}

var _ PromoPlanReservationRule = (*PromoPlanReservationAllowedCodeRule)(nil)

func (p *PromoPlanReservationAllowedCodeRule) Check(item *PromoPlanReservation) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

type PromoPlanReservationCodePrefixRule struct {
	Prefix string
}

var _ PromoPlanReservationRule = (*PromoPlanReservationCodePrefixRule)(nil)

func (p *PromoPlanReservationCodePrefixRule) Check(item *PromoPlanReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PromoPlanReservationCodeLengthRule struct {
	MaxLength int
}

var _ PromoPlanReservationRule = (*PromoPlanReservationCodeLengthRule)(nil)

func (p *PromoPlanReservationCodeLengthRule) Check(item *PromoPlanReservation) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PromoPlanReservationValidator runs every rule of a promo plan reservation.
type PromoPlanReservationValidator struct {
	Rules []PromoPlanReservationRule
}

func (p *PromoPlanReservationValidator) Validate(item *PromoPlanReservation) []string {
	problems := []string{}
	for _, ruleValue := range p.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PromoPlanReservationValidator) RequireValid(item *PromoPlanReservation) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanReservationValidator) ValidateAll(items []*PromoPlanReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanReservationValidator() *PromoPlanReservationValidator {
	return &PromoPlanReservationValidator{
		Rules: []PromoPlanReservationRule{
			&PromoPlanReservationAllowedCodeRule{Allowed: []string{}},
			&PromoPlanReservationCodePrefixRule{Prefix: "X"},
			&PromoPlanReservationCodeLengthRule{MaxLength: 3600},
		},
	}
}

// PromoPlanReservationStore keeps promo plan reservations by code.
type PromoPlanReservationStore interface {
	Find(code string) (*PromoPlanReservation, bool)
	Save(item *PromoPlanReservation)
	Remove(code string) bool
	List() []*PromoPlanReservation
}

// MemoryPromoPlanReservationStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanReservationStore struct {
	Items map[string]*PromoPlanReservation
	Order []string
}

var _ PromoPlanReservationStore = (*MemoryPromoPlanReservationStore)(nil)

func (m *MemoryPromoPlanReservationStore) Find(code string) (*PromoPlanReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanReservationStore) Save(item *PromoPlanReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanReservationStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanReservationStore) List() []*PromoPlanReservation {
	out := []*PromoPlanReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanReservationStore() PromoPlanReservationStore {
	return &MemoryPromoPlanReservationStore{Items: map[string]*PromoPlanReservation{}, Order: []string{}}
}

// CachedPromoPlanReservationStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanReservationStore struct {
	Inner  PromoPlanReservationStore
	Cache  *cache.TTLCache[*PromoPlanReservation]
	Hits   int
	Misses int
}

var _ PromoPlanReservationStore = (*CachedPromoPlanReservationStore)(nil)

func (c *CachedPromoPlanReservationStore) Find(code string) (*PromoPlanReservation, bool) {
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

func (c *CachedPromoPlanReservationStore) Save(item *PromoPlanReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanReservationStore) List() []*PromoPlanReservation {
	return c.Inner.List()
}

func NewCachedPromoPlanReservationStore(inner PromoPlanReservationStore, ttl int, clockValue clock.Clock) PromoPlanReservationStore {
	return &CachedPromoPlanReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanReservation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanReservationQuery selects promo plan reservations. Empty fields match all.
type PromoPlanReservationQuery struct {
	Name        string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (p *PromoPlanReservationQuery) Matches(item *PromoPlanReservation) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Quantity < p.MinQuantity {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanReservationQuery) Apply(items []*PromoPlanReservation) []*PromoPlanReservation {
	matched := collections.Filter(items, func(candidate *PromoPlanReservation) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanReservations(store PromoPlanReservationStore, query *PromoPlanReservationQuery) []*PromoPlanReservation {
	return query.Apply(store.List())
}

// PromoPlanReservationModifier is one step of the promo plan reservation calculation.
type PromoPlanReservationModifier interface {
	Describe() string
	Adjust(item *PromoPlanReservation, value float64) float64
}

type PercentPromoPlanReservationAdjuster struct {
	Percent float64
}

var _ PromoPlanReservationModifier = (*PercentPromoPlanReservationAdjuster)(nil)

func (p *PercentPromoPlanReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPromoPlanReservationAdjuster) Adjust(item *PromoPlanReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NamePromoPlanReservationAdjuster struct {
	Factors map[string]float64
}

var _ PromoPlanReservationModifier = (*NamePromoPlanReservationAdjuster)(nil)

func (n *NamePromoPlanReservationAdjuster) Describe() string {
	return "by name"
}

func (n *NamePromoPlanReservationAdjuster) Adjust(item *PromoPlanReservation, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PromoPlanReservationQuantityOffsetAdjuster struct {
	Weight float64
}

var _ PromoPlanReservationModifier = (*PromoPlanReservationQuantityOffsetAdjuster)(nil)

func (p *PromoPlanReservationQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", p.Weight)
}

func (p *PromoPlanReservationQuantityOffsetAdjuster) Adjust(item *PromoPlanReservation, value float64) float64 {
	return value + float64(item.Quantity)*p.Weight
}

type TieredPromoPlanReservationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PromoPlanReservationModifier = (*TieredPromoPlanReservationAdjuster)(nil)

func (tppra *TieredPromoPlanReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tppra.Bounds))
}

func (tppra *TieredPromoPlanReservationAdjuster) Adjust(item *PromoPlanReservation, value float64) float64 {
	for index := range len(tppra.Bounds) {
		if value <= tppra.Bounds[index] && index < len(tppra.Rates) {
			return value * tppra.Rates[index]
		}
	}
	return value
}

type FlaggedPromoPlanReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PromoPlanReservationModifier = (*FlaggedPromoPlanReservationAdjuster)(nil)

func (f *FlaggedPromoPlanReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPromoPlanReservationAdjuster) Adjust(item *PromoPlanReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PromoPlanReservationEngine runs the promo plan reservation steps in order and keeps a trace of each.
type PromoPlanReservationEngine struct {
	Steps   []PromoPlanReservationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanReservationEngine) Run(item *PromoPlanReservation) float64 {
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

func (p *PromoPlanReservationEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanReservationEngine) EvaluateAll(items []*PromoPlanReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPromoPlanReservationEngine(flagsValue *flags.Registry) *PromoPlanReservationEngine {
	return &PromoPlanReservationEngine{
		Steps: []PromoPlanReservationModifier{
			&PercentPromoPlanReservationAdjuster{Percent: -19.1},
			&NamePromoPlanReservationAdjuster{Factors: map[string]float64{"south": 1.06}},
			&PromoPlanReservationQuantityOffsetAdjuster{Weight: 1.1},
			&TieredPromoPlanReservationAdjuster{Bounds: []float64{3743.0, 6206.0}, Rates: []float64{1.02, 0.96}},
			&FlaggedPromoPlanReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "promo-plan-reservation-fallback",
				Percent: -6.6,
			},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 36043.5,
	}
}

// PromoPlanReservationView how screens and exports show a promo plan reservation.
type PromoPlanReservationView struct {
	CodeText    string
	Name        string
	Quantity    string
	Brand       string
	Archived    string
	StatusLabel string
}

func ToPromoPlanReservationView(item *PromoPlanReservation) *PromoPlanReservationView {
	return &PromoPlanReservationView{
		CodeText:    text.Truncate(item.Code, 80),
		Name:        text.Truncate(item.Name, 80),
		Quantity:    strconv.Itoa(item.Quantity),
		Brand:       item.Brand,
		Archived:    fmt.Sprintf("%v", item.Archived),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanReservationViews(items []*PromoPlanReservation) []*PromoPlanReservationView {
	views := []*PromoPlanReservationView{}
	for _, item := range items {
		views = append(views, ToPromoPlanReservationView(item))
	}
	return views
}

func SumPromoPlanReservationView(view *PromoPlanReservationView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedQuantity), nil
}

// PromoPlanReservationWorkflow moves promo plan reservations through their life cycle and keeps a journal of
// what it did.
type PromoPlanReservationWorkflow struct {
	Store     PromoPlanReservationStore
	Validator *PromoPlanReservationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PromoPlanReservationEngine
}

func (p *PromoPlanReservationWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PromoPlanReservationWorkflow) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan reservation %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PromoPlanReservationStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PromoPlanReservationWorkflow) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan reservation %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PromoPlanReservationStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PromoPlanReservationWorkflow) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("promo plan reservation %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PromoPlanReservationWorkflow) Audit(cutoff int) int {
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

func NewPromoPlanReservationWorkflow(store PromoPlanReservationStore, clockValue clock.Clock, flagsValue *flags.Registry) *PromoPlanReservationWorkflow {
	return &PromoPlanReservationWorkflow{
		Store:     store,
		Validator: DefaultPromoPlanReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPromoPlanReservationEngine(flagsValue),
	}
}

// ProbePromoPlanReservation runs the default retry policy against a probe that succeeds late.
func ProbePromoPlanReservation() int {
	policy := retry.DefaultPolicy("promo-plan-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PromoPlanReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
