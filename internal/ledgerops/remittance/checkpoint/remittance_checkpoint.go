// Package checkpoint holds the remittance checkpoint records of ledgerops's remittance work, and the rules,
// stores, and calculations around them.
package checkpoint

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceCheckpointStatus where a remittance checkpoint is in its life cycle.
type RemittanceCheckpointStatus string

const (
	RemittanceCheckpointStatusProposed  RemittanceCheckpointStatus = "proposed"
	RemittanceCheckpointStatusApproved  RemittanceCheckpointStatus = "approved"
	RemittanceCheckpointStatusRejected  RemittanceCheckpointStatus = "rejected"
	RemittanceCheckpointStatusWithdrawn RemittanceCheckpointStatus = "withdrawn"
)

// RemittanceCheckpoint is a remittance checkpoint. Its code is unique within a tenant.
type RemittanceCheckpoint struct {
	Code      string
	Label     string
	Active    bool
	Archived  bool
	Currency  string
	Margin    float64
	UnitPrice float64
	Status    RemittanceCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceCheckpoint) IsTerminal() bool {
	switch r.Status {
	case RemittanceCheckpointStatusWithdrawn:
		return true
	}
	return false
}

func (r *RemittanceCheckpoint) CanMoveTo(next RemittanceCheckpointStatus) bool {
	switch r.Status {
	case RemittanceCheckpointStatusProposed:
		switch next {
		case RemittanceCheckpointStatusRejected:
			return true
		}
		return false
	case RemittanceCheckpointStatusApproved:
		switch next {
		case RemittanceCheckpointStatusRejected, RemittanceCheckpointStatusWithdrawn:
			return true
		}
		return false
	case RemittanceCheckpointStatusRejected:
		switch next {
		case RemittanceCheckpointStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RemittanceCheckpoint) MoveTo(next RemittanceCheckpointStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance checkpoint %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RemittanceCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Label)
}

func (r *RemittanceCheckpoint) EffectiveExposure() float64 {
	return math.Round((r.UnitPrice-r.Margin)*100) / 100
}

func (r *RemittanceCheckpoint) Copy() *RemittanceCheckpoint {
	return &RemittanceCheckpoint{
		Code:      r.Code,
		Label:     r.Label,
		Active:    r.Active,
		Archived:  r.Archived,
		Currency:  r.Currency,
		Margin:    r.Margin,
		UnitPrice: r.UnitPrice,
		Status:    r.Status,
	}
}

func (r *RemittanceCheckpoint) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRemittanceCheckpoint starts a remittance checkpoint in status proposed.
func NewRemittanceCheckpoint(code string, label string) *RemittanceCheckpoint {
	return &RemittanceCheckpoint{
		Code:      code,
		Label:     label,
		Active:    false,
		Archived:  false,
		Currency:  "",
		Margin:    0.0,
		UnitPrice: 0.0,
		Status:    RemittanceCheckpointStatusProposed,
	}
}

// RemittanceCheckpointRule is a rule a remittance checkpoint must pass. Check returns its problems, or none.
type RemittanceCheckpointRule interface {
	Check(item *RemittanceCheckpoint) []string
}

type RemittanceCheckpointUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ RemittanceCheckpointRule = (*RemittanceCheckpointUnitPriceRangeRule)(nil)

func (r *RemittanceCheckpointUnitPriceRangeRule) Check(item *RemittanceCheckpoint) []string {
	value := item.UnitPrice
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RemittanceCheckpointLabelLengthRule struct {
	MaxLength int
}

var _ RemittanceCheckpointRule = (*RemittanceCheckpointLabelLengthRule)(nil)

func (r *RemittanceCheckpointLabelLengthRule) Check(item *RemittanceCheckpoint) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceCheckpointCodePrefixRule struct {
	Prefix string
}

var _ RemittanceCheckpointRule = (*RemittanceCheckpointCodePrefixRule)(nil)

func (r *RemittanceCheckpointCodePrefixRule) Check(item *RemittanceCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RemittanceCheckpointCurrencyLengthRule struct {
	MaxLength int
}

var _ RemittanceCheckpointRule = (*RemittanceCheckpointCurrencyLengthRule)(nil)

func (r *RemittanceCheckpointCurrencyLengthRule) Check(item *RemittanceCheckpoint) []string {
	size := len(item.Currency)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceCheckpointRequiredCodeRule struct {
	Message string
}

var _ RemittanceCheckpointRule = (*RemittanceCheckpointRequiredCodeRule)(nil)

func (r *RemittanceCheckpointRequiredCodeRule) Check(item *RemittanceCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RemittanceCheckpointValidator runs every rule of a remittance checkpoint.
type RemittanceCheckpointValidator struct {
	Rules []RemittanceCheckpointRule
}

func (r *RemittanceCheckpointValidator) Validate(item *RemittanceCheckpoint) []string {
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

func (r *RemittanceCheckpointValidator) RequireValid(item *RemittanceCheckpoint) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceCheckpointValidator) ValidateAll(items []*RemittanceCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceCheckpointValidator() *RemittanceCheckpointValidator {
	return &RemittanceCheckpointValidator{
		Rules: []RemittanceCheckpointRule{
			&RemittanceCheckpointUnitPriceRangeRule{Min: 2.7, Max: 1751.4},
			&RemittanceCheckpointLabelLengthRule{MaxLength: 3600},
			&RemittanceCheckpointCodePrefixRule{Prefix: "ACM"},
			&RemittanceCheckpointCurrencyLengthRule{MaxLength: 32},
			&RemittanceCheckpointRequiredCodeRule{Message: "remittance checkpoint needs this field"},
		},
	}
}

// RemittanceCheckpointStore keeps remittance checkpoints by code.
type RemittanceCheckpointStore interface {
	Find(code string) (*RemittanceCheckpoint, bool)
	Save(item *RemittanceCheckpoint)
	Remove(code string) bool
	List() []*RemittanceCheckpoint
}

// MemoryRemittanceCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceCheckpointStore struct {
	Items map[string]*RemittanceCheckpoint
	Order []string
}

var _ RemittanceCheckpointStore = (*MemoryRemittanceCheckpointStore)(nil)

func (m *MemoryRemittanceCheckpointStore) Find(code string) (*RemittanceCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceCheckpointStore) Save(item *RemittanceCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceCheckpointStore) Remove(code string) bool {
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

func (m *MemoryRemittanceCheckpointStore) List() []*RemittanceCheckpoint {
	out := []*RemittanceCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceCheckpointStore() RemittanceCheckpointStore {
	return &MemoryRemittanceCheckpointStore{Items: map[string]*RemittanceCheckpoint{}, Order: []string{}}
}

// CachedRemittanceCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceCheckpointStore struct {
	Inner  RemittanceCheckpointStore
	Cache  *cache.TTLCache[*RemittanceCheckpoint]
	Hits   int
	Misses int
}

var _ RemittanceCheckpointStore = (*CachedRemittanceCheckpointStore)(nil)

func (c *CachedRemittanceCheckpointStore) Find(code string) (*RemittanceCheckpoint, bool) {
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

func (c *CachedRemittanceCheckpointStore) Save(item *RemittanceCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceCheckpointStore) List() []*RemittanceCheckpoint {
	return c.Inner.List()
}

func NewCachedRemittanceCheckpointStore(inner RemittanceCheckpointStore, ttl int, clockValue clock.Clock) RemittanceCheckpointStore {
	return &CachedRemittanceCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceCheckpoint](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceCheckpointQuery selects remittance checkpoints. Empty fields match all.
type RemittanceCheckpointQuery struct {
	Label     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (r *RemittanceCheckpointQuery) Matches(item *RemittanceCheckpoint) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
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

func (r *RemittanceCheckpointQuery) Apply(items []*RemittanceCheckpoint) []*RemittanceCheckpoint {
	matched := collections.Filter(items, func(candidate *RemittanceCheckpoint) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceCheckpoints(store RemittanceCheckpointStore, query *RemittanceCheckpointQuery) []*RemittanceCheckpoint {
	return query.Apply(store.List())
}

// RemittanceCheckpointAdjuster is one step of the remittance checkpoint calculation.
type RemittanceCheckpointAdjuster interface {
	Describe() string
	Adjust(item *RemittanceCheckpoint, value float64) float64
}

type PercentRemittanceCheckpointAdjuster struct {
	Percent float64
}

var _ RemittanceCheckpointAdjuster = (*PercentRemittanceCheckpointAdjuster)(nil)

func (p *PercentRemittanceCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRemittanceCheckpointAdjuster) Adjust(item *RemittanceCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelRemittanceCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ RemittanceCheckpointAdjuster = (*LabelRemittanceCheckpointAdjuster)(nil)

func (l *LabelRemittanceCheckpointAdjuster) Describe() string {
	return "by label"
}

func (l *LabelRemittanceCheckpointAdjuster) Adjust(item *RemittanceCheckpoint, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredRemittanceCheckpointAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RemittanceCheckpointAdjuster = (*TieredRemittanceCheckpointAdjuster)(nil)

func (trca *TieredRemittanceCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trca.Bounds))
}

func (trca *TieredRemittanceCheckpointAdjuster) Adjust(item *RemittanceCheckpoint, value float64) float64 {
	for index := range len(trca.Bounds) {
		if value <= trca.Bounds[index] && index < len(trca.Rates) {
			return value * trca.Rates[index]
		}
	}
	return value
}

type CapRemittanceCheckpointAdjuster struct {
	Cap float64
}

var _ RemittanceCheckpointAdjuster = (*CapRemittanceCheckpointAdjuster)(nil)

func (c *CapRemittanceCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRemittanceCheckpointAdjuster) Adjust(item *RemittanceCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingRemittanceCheckpointAdjuster struct {
	Step float64
}

var _ RemittanceCheckpointAdjuster = (*RoundingRemittanceCheckpointAdjuster)(nil)

func (r *RoundingRemittanceCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRemittanceCheckpointAdjuster) Adjust(item *RemittanceCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumRemittanceCheckpointAdjuster struct {
	Minimum float64
}

var _ RemittanceCheckpointAdjuster = (*MinimumRemittanceCheckpointAdjuster)(nil)

func (m *MinimumRemittanceCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRemittanceCheckpointAdjuster) Adjust(item *RemittanceCheckpoint, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// RemittanceCheckpointEngine runs the remittance checkpoint steps in order and keeps a trace of each.
type RemittanceCheckpointEngine struct {
	Steps   []RemittanceCheckpointAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceCheckpointEngine) Evaluate(item *RemittanceCheckpoint) float64 {
	current := item.EffectiveExposure()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RemittanceCheckpointEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceCheckpointEngine) EvaluateAll(items []*RemittanceCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRemittanceCheckpointEngine() *RemittanceCheckpointEngine {
	return &RemittanceCheckpointEngine{
		Steps: []RemittanceCheckpointAdjuster{
			&PercentRemittanceCheckpointAdjuster{Percent: 18.5},
			&LabelRemittanceCheckpointAdjuster{Factors: map[string]float64{"central": 1.38}},
			&TieredRemittanceCheckpointAdjuster{
				Bounds: []float64{1269.0, 2589.0, 6468.0, 9493.0},
				Rates:  []float64{1.02, 1.02, 1.06, 0.91},
			},
			&CapRemittanceCheckpointAdjuster{Cap: 49257.0},
			&RoundingRemittanceCheckpointAdjuster{Step: 0.1},
			&MinimumRemittanceCheckpointAdjuster{Minimum: 34.7},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 92139.5,
	}
}

// RemittanceCheckpointCoordinator moves remittance checkpoints through their life cycle and keeps a journal
// of what it did.
type RemittanceCheckpointCoordinator struct {
	Store     RemittanceCheckpointStore
	Validator *RemittanceCheckpointValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RemittanceCheckpointEngine
}

func (r *RemittanceCheckpointCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RemittanceCheckpointCoordinator) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance checkpoint %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RemittanceCheckpointStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *RemittanceCheckpointCoordinator) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RemittanceCheckpointStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *RemittanceCheckpointCoordinator) Estimate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("remittance checkpoint %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RemittanceCheckpointCoordinator) Audit(cutoff int) int {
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

func NewRemittanceCheckpointCoordinator(store RemittanceCheckpointStore, clockValue clock.Clock) *RemittanceCheckpointCoordinator {
	return &RemittanceCheckpointCoordinator{
		Store:     store,
		Validator: DefaultRemittanceCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRemittanceCheckpointEngine(),
	}
}

// NormalizeRemittanceCheckpointCode puts a remittance checkpoint code in its canonical RC- form.
func NormalizeRemittanceCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RC-") {
		return clean
	}
	return fmt.Sprintf("RC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// RemittanceCheckpointBudgetFit counts how many amounts fit in a budget of 71089.0, in order.
func RemittanceCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 71089.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeRemittanceCheckpointLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeRemittanceCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeRemittanceCheckpoint() int {
	policy := retry.DefaultPolicy("remittance-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
