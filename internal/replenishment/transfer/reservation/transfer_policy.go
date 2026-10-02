package reservation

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

// TransferPolicyRule is a rule a transfer policy must pass. Check returns its problems, or none.
type TransferPolicyRule interface {
	Check(item *TransferPolicy) []string
}

type TransferPolicyAllowedDescriptionRule struct {
	Allowed []string
}

var _ TransferPolicyRule = (*TransferPolicyAllowedDescriptionRule)(nil)

func (tpadr *TransferPolicyAllowedDescriptionRule) Check(item *TransferPolicy) []string {
	if len(tpadr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tpadr.Allowed, text.Normalize(item.Description)) {
		return []string{fmt.Sprintf("description %v is above maximum", item.Description)}
	}
	return []string{}
}

type TransferPolicyRequiredCodeRule struct {
	Message string
}

var _ TransferPolicyRule = (*TransferPolicyRequiredCodeRule)(nil)

func (tprcr *TransferPolicyRequiredCodeRule) Check(item *TransferPolicy) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tprcr.Message}
	}
	return []string{}
}

type TransferPolicyRequiredTaxCodeRule struct {
	Message string
}

var _ TransferPolicyRule = (*TransferPolicyRequiredTaxCodeRule)(nil)

func (tprtcr *TransferPolicyRequiredTaxCodeRule) Check(item *TransferPolicy) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{tprtcr.Message}
	}
	return []string{}
}

// TransferPolicyValidator runs every rule of a transfer policy.
type TransferPolicyValidator struct {
	Rules []TransferPolicyRule
}

func (tpv *TransferPolicyValidator) Validate(item *TransferPolicy) []string {
	problems := []string{}
	for _, rule := range tpv.Rules {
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

func (tpv *TransferPolicyValidator) RequireValid(item *TransferPolicy) error {
	problems := tpv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tpv *TransferPolicyValidator) ValidateAll(items []*TransferPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tpv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferPolicyValidator() *TransferPolicyValidator {
	return &TransferPolicyValidator{
		Rules: []TransferPolicyRule{
			&TransferPolicyAllowedDescriptionRule{Allowed: []string{}},
			&TransferPolicyRequiredCodeRule{Message: "transfer policy needs a value"},
			&TransferPolicyRequiredTaxCodeRule{Message: "transfer policy needs this field"},
		},
	}
}

// TransferPolicyStore keeps transfer policies by code.
type TransferPolicyStore interface {
	Find(code string) (*TransferPolicy, bool)
	Save(item *TransferPolicy)
	Remove(code string) bool
	List() []*TransferPolicy
}

// MemoryTransferPolicyStore keeps records in memory, in the order they were first saved.
type MemoryTransferPolicyStore struct {
	Items map[string]*TransferPolicy
	Order []string
}

var _ TransferPolicyStore = (*MemoryTransferPolicyStore)(nil)

func (m *MemoryTransferPolicyStore) Find(code string) (*TransferPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferPolicyStore) Save(item *TransferPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferPolicyStore) Remove(code string) bool {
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

func (m *MemoryTransferPolicyStore) List() []*TransferPolicy {
	out := []*TransferPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferPolicyStore() TransferPolicyStore {
	return &MemoryTransferPolicyStore{Items: map[string]*TransferPolicy{}, Order: []string{}}
}

// CachedTransferPolicyStore serves reads from a short-lived cache in front of another store.
type CachedTransferPolicyStore struct {
	Inner  TransferPolicyStore
	Cache  *cache.TTLCache[*TransferPolicy]
	Hits   int
	Misses int
}

var _ TransferPolicyStore = (*CachedTransferPolicyStore)(nil)

func (c *CachedTransferPolicyStore) Find(code string) (*TransferPolicy, bool) {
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

func (c *CachedTransferPolicyStore) Save(item *TransferPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferPolicyStore) List() []*TransferPolicy {
	return c.Inner.List()
}

func NewCachedTransferPolicyStore(inner TransferPolicyStore, ttl int, clockValue clock.Clock) TransferPolicyStore {
	return &CachedTransferPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferPolicy](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferPolicyQuery selects transfer policies. Empty fields match all.
type TransferPolicyQuery struct {
	Segment     string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (tpq *TransferPolicyQuery) Matches(item *TransferPolicy) bool {
	if tpq.Segment != "" && text.Normalize(item.Segment) != text.Normalize(tpq.Segment) {
		return false
	}
	if item.Capacity < tpq.MinCapacity {
		return false
	}
	if len(tpq.Statuses) > 0 && !slices.Contains(tpq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tpq *TransferPolicyQuery) Apply(items []*TransferPolicy) []*TransferPolicy {
	matched := collections.Filter(items, func(candidate *TransferPolicy) bool { return tpq.Matches(candidate) })
	if tpq.Limit > 0 && len(matched) > tpq.Limit {
		return collections.Take(matched, tpq.Limit)
	}
	return matched
}

func FindTransferPolicies(store TransferPolicyStore, query *TransferPolicyQuery) []*TransferPolicy {
	return query.Apply(store.List())
}

// TransferPolicyFactor is one step of the transfer policy calculation.
type TransferPolicyFactor interface {
	Describe() string
	Adjust(item *TransferPolicy, value float64) float64
}

type SegmentTransferPolicyAdjuster struct {
	Factors map[string]float64
}

var _ TransferPolicyFactor = (*SegmentTransferPolicyAdjuster)(nil)

func (s *SegmentTransferPolicyAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentTransferPolicyAdjuster) Adjust(item *TransferPolicy, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingTransferPolicyAdjuster struct {
	Step float64
}

var _ TransferPolicyFactor = (*RoundingTransferPolicyAdjuster)(nil)

func (r *RoundingTransferPolicyAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTransferPolicyAdjuster) Adjust(item *TransferPolicy, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedTransferPolicyAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TransferPolicyFactor = (*FlaggedTransferPolicyAdjuster)(nil)

func (f *FlaggedTransferPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTransferPolicyAdjuster) Adjust(item *TransferPolicy, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapTransferPolicyAdjuster struct {
	Cap float64
}

var _ TransferPolicyFactor = (*CapTransferPolicyAdjuster)(nil)

func (c *CapTransferPolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTransferPolicyAdjuster) Adjust(item *TransferPolicy, value float64) float64 {
	return min(value, c.Cap)
}

type TieredTransferPolicyAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TransferPolicyFactor = (*TieredTransferPolicyAdjuster)(nil)

func (ttpa *TieredTransferPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttpa.Bounds))
}

func (ttpa *TieredTransferPolicyAdjuster) Adjust(item *TransferPolicy, value float64) float64 {
	for index := range len(ttpa.Bounds) {
		if value <= ttpa.Bounds[index] && index < len(ttpa.Rates) {
			return value * ttpa.Rates[index]
		}
	}
	return value
}

type MinimumTransferPolicyAdjuster struct {
	Minimum float64
}

var _ TransferPolicyFactor = (*MinimumTransferPolicyAdjuster)(nil)

func (m *MinimumTransferPolicyAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTransferPolicyAdjuster) Adjust(item *TransferPolicy, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// TransferPolicyEngine runs the transfer policy steps in order and keeps a trace of each.
type TransferPolicyEngine struct {
	Steps   []TransferPolicyFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tpe *TransferPolicyEngine) Run(item *TransferPolicy) float64 {
	current := item.EffectiveExposure()
	tpe.Trace = []string{}
	for _, step := range tpe.Steps {
		next := step.Adjust(item, current)
		tpe.Trace = append(tpe.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tpe.Floor, tpe.Ceiling)
}

func (tpe *TransferPolicyEngine) Explain() string {
	return strings.Join(tpe.Trace, "\n")
}

func (tpe *TransferPolicyEngine) EvaluateAll(items []*TransferPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tpe.Run(item)
	}
	return results
}

func DefaultTransferPolicyEngine(flagsValue *flags.Registry) *TransferPolicyEngine {
	return &TransferPolicyEngine{
		Steps: []TransferPolicyFactor{
			&SegmentTransferPolicyAdjuster{Factors: map[string]float64{"retail": 1.03, "online": 1.07}},
			&RoundingTransferPolicyAdjuster{Step: 0.5},
			&FlaggedTransferPolicyAdjuster{Flags: flagsValue, Flag: "transfer-policy-weighted", Percent: 5.2},
			&CapTransferPolicyAdjuster{Cap: 15194.0},
			&TieredTransferPolicyAdjuster{Bounds: []float64{500.0, 1534.0}, Rates: []float64{1.07, 1.16}},
			&MinimumTransferPolicyAdjuster{Minimum: 1.0},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 73818.7,
	}
}

// TransferPolicyView how screens and exports show a transfer policy.
type TransferPolicyView struct {
	CodeText        string
	Title           string
	PromoCode       string
	TaxCode         string
	PriorityText    string
	Capacity        string
	SegmentText     string
	DescriptionText string
	StatusLabel     string
}

func ToTransferPolicyView(item *TransferPolicy) *TransferPolicyView {
	return &TransferPolicyView{
		CodeText:        text.Truncate(item.Code, 80),
		Title:           item.Title,
		PromoCode:       item.PromoCode,
		TaxCode:         item.TaxCode,
		PriorityText:    strconv.Itoa(item.Priority),
		Capacity:        strconv.Itoa(item.Capacity),
		SegmentText:     text.Truncate(item.Segment, 40),
		DescriptionText: item.Description,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToTransferPolicyViews(items []*TransferPolicy) []*TransferPolicyView {
	views := []*TransferPolicyView{}
	for _, item := range items {
		views = append(views, ToTransferPolicyView(item))
	}
	return views
}

func SumTransferPolicyView(view *TransferPolicyView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return float64(parsedPriority) + float64(parsedCapacity), nil
}

// TransferPolicyDesk moves transfer policies through their life cycle and keeps a journal of what it did.
type TransferPolicyDesk struct {
	Store     TransferPolicyStore
	Validator *TransferPolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TransferPolicyEngine
}

func (tpd *TransferPolicyDesk) note(message string) {
	tpd.Journal = append(tpd.Journal, fmt.Sprintf("%v %v", tpd.Clock.Now(), message))
}

func (tpd *TransferPolicyDesk) Advance(code string) error {
	item, ok := tpd.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer policy %v not found", code)
	}
	if err := tpd.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TransferPolicyStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tpd.Store.Save(item)
	tpd.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (tpd *TransferPolicyDesk) Close(code string, reason string) error {
	item, ok := tpd.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer policy %v not found", code)
	}
	if item.IsTerminal() {
		tpd.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TransferPolicyStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tpd.Store.Save(item)
	tpd.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (tpd *TransferPolicyDesk) Quote(code string) (float64, error) {
	item, ok := tpd.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("transfer policy %v not found", code)
	}
	result := tpd.Engine.Run(item)
	tpd.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tpd *TransferPolicyDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range tpd.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tpd.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tpd.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTransferPolicyDesk(store TransferPolicyStore, clockValue clock.Clock, flagsValue *flags.Registry) *TransferPolicyDesk {
	return &TransferPolicyDesk{
		Store:     store,
		Validator: DefaultTransferPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTransferPolicyEngine(flagsValue),
	}
}

func MergeTransferPolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeTransferPolicy runs the default retry policy against a probe that succeeds late.
func ProbeTransferPolicy() int {
	policy := retry.DefaultPolicy("transfer-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func TransferPolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.4
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
