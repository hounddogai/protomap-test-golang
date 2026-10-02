package review

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RebateEstimateStatus where a rebate estimate is in its life cycle.
type RebateEstimateStatus string

const (
	RebateEstimateStatusCreated   RebateEstimateStatus = "created"
	RebateEstimateStatusValidated RebateEstimateStatus = "validated"
	RebateEstimateStatusPublished RebateEstimateStatus = "published"
	RebateEstimateStatusRetired   RebateEstimateStatus = "retired"
)

// RebateEstimate is the record of a rebate estimate and its current status.
type RebateEstimate struct {
	Code      string
	Name      string
	Brand     string
	Notes     string
	BatchSize int
	Status    RebateEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateEstimate) IsTerminal() bool {
	switch r.Status {
	case RebateEstimateStatusRetired:
		return true
	}
	return false
}

func (r *RebateEstimate) CanMoveTo(next RebateEstimateStatus) bool {
	switch r.Status {
	case RebateEstimateStatusCreated:
		switch next {
		case RebateEstimateStatusValidated, RebateEstimateStatusRetired:
			return true
		}
		return false
	case RebateEstimateStatusValidated:
		switch next {
		case RebateEstimateStatusPublished, RebateEstimateStatusRetired:
			return true
		}
		return false
	case RebateEstimateStatusPublished:
		return next == RebateEstimateStatusRetired
	}
	return false
}

func (r *RebateEstimate) MoveTo(next RebateEstimateStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate estimate %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateEstimate) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *RebateEstimate) MeasuredValue() float64 {
	return float64(r.BatchSize)
}

func (r *RebateEstimate) Copy() *RebateEstimate {
	return &RebateEstimate{
		Code:      r.Code,
		Name:      r.Name,
		Brand:     r.Brand,
		Notes:     r.Notes,
		BatchSize: r.BatchSize,
		Status:    r.Status,
	}
}

func (r *RebateEstimate) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRebateEstimate starts a rebate estimate in status created.
func NewRebateEstimate(code string, name string) *RebateEstimate {
	return &RebateEstimate{
		Code:      code,
		Name:      name,
		Brand:     "",
		Notes:     "",
		BatchSize: 0,
		Status:    RebateEstimateStatusCreated,
	}
}

// RebateEstimateRule is a rule a rebate estimate must pass. Check returns its problems, or none.
type RebateEstimateRule interface {
	Check(item *RebateEstimate) []string
}

type RebateEstimateRequiredCodeRule struct {
	Message string
}

var _ RebateEstimateRule = (*RebateEstimateRequiredCodeRule)(nil)

func (r *RebateEstimateRequiredCodeRule) Check(item *RebateEstimate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateEstimateCodePrefixRule struct {
	Prefix string
}

var _ RebateEstimateRule = (*RebateEstimateCodePrefixRule)(nil)

func (r *RebateEstimateCodePrefixRule) Check(item *RebateEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RebateEstimateAllowedNameRule struct {
	Allowed []string
}

var _ RebateEstimateRule = (*RebateEstimateAllowedNameRule)(nil)

func (r *RebateEstimateAllowedNameRule) Check(item *RebateEstimate) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is too long", item.Name)}
	}
	return []string{}
}

type RebateEstimateRequiredBrandRule struct {
	Message string
}

var _ RebateEstimateRule = (*RebateEstimateRequiredBrandRule)(nil)

func (r *RebateEstimateRequiredBrandRule) Check(item *RebateEstimate) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateEstimateBrandLengthRule struct {
	MaxLength int
}

var _ RebateEstimateRule = (*RebateEstimateBrandLengthRule)(nil)

func (r *RebateEstimateBrandLengthRule) Check(item *RebateEstimate) []string {
	size := len(item.Brand)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateEstimateRequiredNotesRule struct {
	Message string
}

var _ RebateEstimateRule = (*RebateEstimateRequiredNotesRule)(nil)

func (r *RebateEstimateRequiredNotesRule) Check(item *RebateEstimate) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RebateEstimateValidator runs every rule of a rebate estimate.
type RebateEstimateValidator struct {
	Rules []RebateEstimateRule
}

func (r *RebateEstimateValidator) Validate(item *RebateEstimate) []string {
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

func (r *RebateEstimateValidator) RequireValid(item *RebateEstimate) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateEstimateValidator) ValidateAll(items []*RebateEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateEstimateValidator() *RebateEstimateValidator {
	return &RebateEstimateValidator{
		Rules: []RebateEstimateRule{
			&RebateEstimateRequiredCodeRule{Message: "rebate estimate needs this field"},
			&RebateEstimateCodePrefixRule{Prefix: "REF"},
			&RebateEstimateAllowedNameRule{Allowed: []string{"seasonal", "seasonal", "capped"}},
			&RebateEstimateRequiredBrandRule{Message: "rebate estimate needs this field"},
			&RebateEstimateBrandLengthRule{MaxLength: 16},
			&RebateEstimateRequiredNotesRule{Message: "rebate estimate needs this field"},
		},
	}
}

// RebateEstimateStore keeps rebate estimates by code.
type RebateEstimateStore interface {
	Find(code string) (*RebateEstimate, bool)
	Save(item *RebateEstimate)
	Remove(code string) bool
	List() []*RebateEstimate
}

// MemoryRebateEstimateStore keeps records in memory, in the order they were first saved.
type MemoryRebateEstimateStore struct {
	Items map[string]*RebateEstimate
	Order []string
}

var _ RebateEstimateStore = (*MemoryRebateEstimateStore)(nil)

func (m *MemoryRebateEstimateStore) Find(code string) (*RebateEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateEstimateStore) Save(item *RebateEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateEstimateStore) Remove(code string) bool {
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

func (m *MemoryRebateEstimateStore) List() []*RebateEstimate {
	out := []*RebateEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateEstimateStore() RebateEstimateStore {
	return &MemoryRebateEstimateStore{Items: map[string]*RebateEstimate{}, Order: []string{}}
}

// CachedRebateEstimateStore serves reads from a short-lived cache in front of another store.
type CachedRebateEstimateStore struct {
	Inner  RebateEstimateStore
	Cache  *cache.TTLCache[*RebateEstimate]
	Hits   int
	Misses int
}

var _ RebateEstimateStore = (*CachedRebateEstimateStore)(nil)

func (c *CachedRebateEstimateStore) Find(code string) (*RebateEstimate, bool) {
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

func (c *CachedRebateEstimateStore) Save(item *RebateEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateEstimateStore) List() []*RebateEstimate {
	return c.Inner.List()
}

func NewCachedRebateEstimateStore(inner RebateEstimateStore, ttl int, clockValue clock.Clock) RebateEstimateStore {
	return &CachedRebateEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateEstimate](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateEstimateQuery selects rebate estimates. Empty fields match all.
type RebateEstimateQuery struct {
	Name         string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (r *RebateEstimateQuery) Matches(item *RebateEstimate) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.BatchSize < r.MinBatchSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateEstimateQuery) Apply(items []*RebateEstimate) []*RebateEstimate {
	matched := collections.Filter(items, func(candidate *RebateEstimate) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateEstimates(store RebateEstimateStore, query *RebateEstimateQuery) []*RebateEstimate {
	return query.Apply(store.List())
}

// RebateEstimateAdjuster is one step of the rebate estimate calculation.
type RebateEstimateAdjuster interface {
	Describe() string
	Adjust(item *RebateEstimate, value float64) float64
}

type NameRebateEstimateAdjuster struct {
	Factors map[string]float64
}

var _ RebateEstimateAdjuster = (*NameRebateEstimateAdjuster)(nil)

func (n *NameRebateEstimateAdjuster) Describe() string {
	return "by name"
}

func (n *NameRebateEstimateAdjuster) Adjust(item *RebateEstimate, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RebateEstimateBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ RebateEstimateAdjuster = (*RebateEstimateBatchSizeOffsetAdjuster)(nil)

func (r *RebateEstimateBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", r.Weight)
}

func (r *RebateEstimateBatchSizeOffsetAdjuster) Adjust(item *RebateEstimate, value float64) float64 {
	return value + float64(item.BatchSize)*r.Weight
}

type TieredRebateEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RebateEstimateAdjuster = (*TieredRebateEstimateAdjuster)(nil)

func (trea *TieredRebateEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trea.Bounds))
}

func (trea *TieredRebateEstimateAdjuster) Adjust(item *RebateEstimate, value float64) float64 {
	for index := range len(trea.Bounds) {
		if value <= trea.Bounds[index] && index < len(trea.Rates) {
			return value * trea.Rates[index]
		}
	}
	return value
}

type FlaggedRebateEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RebateEstimateAdjuster = (*FlaggedRebateEstimateAdjuster)(nil)

func (f *FlaggedRebateEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRebateEstimateAdjuster) Adjust(item *RebateEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RebateEstimateEngine runs the rebate estimate steps in order and keeps a trace of each.
type RebateEstimateEngine struct {
	Steps   []RebateEstimateAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateEstimateEngine) Run(item *RebateEstimate) float64 {
	current := item.MeasuredValue()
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

func (r *RebateEstimateEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateEstimateEngine) EvaluateAll(items []*RebateEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRebateEstimateEngine(flagsValue *flags.Registry) *RebateEstimateEngine {
	return &RebateEstimateEngine{
		Steps: []RebateEstimateAdjuster{
			&NameRebateEstimateAdjuster{Factors: map[string]float64{"west": 1.02, "east": 1.17}},
			&RebateEstimateBatchSizeOffsetAdjuster{Weight: 0.47},
			&TieredRebateEstimateAdjuster{Bounds: []float64{1316.0, 5206.0}, Rates: []float64{1.08, 1.19}},
			&FlaggedRebateEstimateAdjuster{Flags: flagsValue, Flag: "rebate-estimate-strict", Percent: -2.0},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 87208.8,
	}
}

// RebateEstimateManager moves rebate estimates through their life cycle and keeps a journal of what it did.
type RebateEstimateManager struct {
	Store     RebateEstimateStore
	Validator *RebateEstimateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RebateEstimateEngine
}

func (r *RebateEstimateManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateEstimateManager) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate estimate %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateEstimateStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RebateEstimateManager) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate estimate %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateEstimateStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RebateEstimateManager) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rebate estimate %v not found", code)
	}
	result := r.Engine.Run(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RebateEstimateManager) ReviewStale(cutoff int) int {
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

func NewRebateEstimateManager(store RebateEstimateStore, clockValue clock.Clock, flagsValue *flags.Registry) *RebateEstimateManager {
	return &RebateEstimateManager{
		Store:     store,
		Validator: DefaultRebateEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRebateEstimateEngine(flagsValue),
	}
}

// NormalizeRebateEstimateCode puts a rebate estimate code in its canonical RE- form.
func NormalizeRebateEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RE-") {
		return clean
	}
	return fmt.Sprintf("RE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeRebateEstimate runs the default retry policy against a probe that succeeds late.
func ProbeRebateEstimate() int {
	policy := retry.DefaultPolicy("rebate-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func RebateEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
