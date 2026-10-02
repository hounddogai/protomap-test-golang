package slot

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

// BasketThresholdStatus where a basket threshold is in its life cycle.
type BasketThresholdStatus string

const (
	BasketThresholdStatusProposed  BasketThresholdStatus = "proposed"
	BasketThresholdStatusApproved  BasketThresholdStatus = "approved"
	BasketThresholdStatusRejected  BasketThresholdStatus = "rejected"
	BasketThresholdStatusWithdrawn BasketThresholdStatus = "withdrawn"
)

// BasketThreshold is a basket threshold as the basket team keeps it.
type BasketThreshold struct {
	Code      string
	Label     string
	Locale    string
	Tags      []string
	CreatedAt int
	Channel   string
	Budget    float64
	Name      string
	Status    BasketThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketThreshold) IsTerminal() bool {
	switch b.Status {
	case BasketThresholdStatusWithdrawn:
		return true
	}
	return false
}

func (b *BasketThreshold) CanMoveTo(next BasketThresholdStatus) bool {
	switch b.Status {
	case BasketThresholdStatusProposed:
		switch next {
		case BasketThresholdStatusRejected, BasketThresholdStatusWithdrawn:
			return true
		}
		return false
	case BasketThresholdStatusApproved:
		return next == BasketThresholdStatusRejected
	case BasketThresholdStatusRejected:
		return next == BasketThresholdStatusWithdrawn
	}
	return false
}

func (b *BasketThreshold) MoveTo(next BasketThresholdStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket threshold %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.CreatedAt = int(time.Now().Unix())
	return nil
}

func (b *BasketThreshold) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "basket threshold", b.Code)
}

func (b *BasketThreshold) HasTag(tag string) bool {
	for _, candidate := range b.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (b *BasketThreshold) WeightedLoad() float64 {
	return math.Round(float64(b.CreatedAt)*b.Budget*100) / 100
}

func (b *BasketThreshold) Copy() *BasketThreshold {
	return &BasketThreshold{
		Code:      b.Code,
		Label:     b.Label,
		Locale:    b.Locale,
		Tags:      b.Tags,
		CreatedAt: b.CreatedAt,
		Channel:   b.Channel,
		Budget:    b.Budget,
		Name:      b.Name,
		Status:    b.Status,
	}
}

func (b *BasketThreshold) GroupKey() string {
	return text.Normalize(b.Locale)
}

// NewBasketThreshold starts a basket threshold in status proposed.
func NewBasketThreshold(code string, label string) *BasketThreshold {
	return &BasketThreshold{
		Code:      code,
		Label:     label,
		Locale:    "",
		Tags:      []string{},
		CreatedAt: 0,
		Channel:   "",
		Budget:    0.0,
		Name:      "",
		Status:    BasketThresholdStatusProposed,
	}
}

// BasketThresholdRule is a rule a basket threshold must pass. Check returns its problems, or none.
type BasketThresholdRule interface {
	Check(item *BasketThreshold) []string
}

type BasketThresholdTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ BasketThresholdRule = (*BasketThresholdTagsLimitRule)(nil)

func (b *BasketThresholdTagsLimitRule) Check(item *BasketThreshold) []string {
	problems := []string{}
	if len(item.Tags) > b.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), b.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(b.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type BasketThresholdRequiredLocaleRule struct {
	Message string
}

var _ BasketThresholdRule = (*BasketThresholdRequiredLocaleRule)(nil)

func (b *BasketThresholdRequiredLocaleRule) Check(item *BasketThreshold) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketThresholdCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ BasketThresholdRule = (*BasketThresholdCreatedAtRangeRule)(nil)

func (b *BasketThresholdCreatedAtRangeRule) Check(item *BasketThreshold) []string {
	value := item.CreatedAt
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BasketThresholdCodeLengthRule struct {
	MaxLength int
}

var _ BasketThresholdRule = (*BasketThresholdCodeLengthRule)(nil)

func (b *BasketThresholdCodeLengthRule) Check(item *BasketThreshold) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketThresholdRequiredCodeRule struct {
	Message string
}

var _ BasketThresholdRule = (*BasketThresholdRequiredCodeRule)(nil)

func (b *BasketThresholdRequiredCodeRule) Check(item *BasketThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketThresholdCodePrefixRule struct {
	Prefix string
}

var _ BasketThresholdRule = (*BasketThresholdCodePrefixRule)(nil)

func (b *BasketThresholdCodePrefixRule) Check(item *BasketThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

// BasketThresholdValidator runs every rule of a basket threshold.
type BasketThresholdValidator struct {
	Rules []BasketThresholdRule
}

func (b *BasketThresholdValidator) Validate(item *BasketThreshold) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BasketThresholdValidator) RequireValid(item *BasketThreshold) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketThresholdValidator) ValidateAll(items []*BasketThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketThresholdValidator() *BasketThresholdValidator {
	return &BasketThresholdValidator{
		Rules: []BasketThresholdRule{
			&BasketThresholdTagsLimitRule{MaxCount: 255, Banned: []string{"pending", "adaptive"}},
			&BasketThresholdRequiredLocaleRule{Message: "basket threshold needs a value"},
			&BasketThresholdCreatedAtRangeRule{Min: 255, Max: 1000},
			&BasketThresholdCodeLengthRule{MaxLength: 255},
			&BasketThresholdRequiredCodeRule{Message: "basket threshold needs this field"},
			&BasketThresholdCodePrefixRule{Prefix: "X"},
		},
	}
}

// BasketThresholdStore keeps basket thresholds by code.
type BasketThresholdStore interface {
	Find(code string) (*BasketThreshold, bool)
	Save(item *BasketThreshold)
	Remove(code string) bool
	List() []*BasketThreshold
}

// MemoryBasketThresholdStore keeps records in memory, in the order they were first saved.
type MemoryBasketThresholdStore struct {
	Items map[string]*BasketThreshold
	Order []string
}

var _ BasketThresholdStore = (*MemoryBasketThresholdStore)(nil)

func (m *MemoryBasketThresholdStore) Find(code string) (*BasketThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketThresholdStore) Save(item *BasketThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketThresholdStore) Remove(code string) bool {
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

func (m *MemoryBasketThresholdStore) List() []*BasketThreshold {
	out := []*BasketThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketThresholdStore() BasketThresholdStore {
	return &MemoryBasketThresholdStore{Items: map[string]*BasketThreshold{}, Order: []string{}}
}

// CachedBasketThresholdStore serves reads from a short-lived cache in front of another store.
type CachedBasketThresholdStore struct {
	Inner  BasketThresholdStore
	Cache  *cache.TTLCache[*BasketThreshold]
	Hits   int
	Misses int
}

var _ BasketThresholdStore = (*CachedBasketThresholdStore)(nil)

func (c *CachedBasketThresholdStore) Find(code string) (*BasketThreshold, bool) {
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

func (c *CachedBasketThresholdStore) Save(item *BasketThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketThresholdStore) List() []*BasketThreshold {
	return c.Inner.List()
}

func NewCachedBasketThresholdStore(inner BasketThresholdStore, ttl int, clockValue clock.Clock) BasketThresholdStore {
	return &CachedBasketThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketThreshold](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketThresholdQuery selects basket thresholds. Empty fields match all.
type BasketThresholdQuery struct {
	Locale    string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (b *BasketThresholdQuery) Matches(item *BasketThreshold) bool {
	if b.Locale != "" && text.Normalize(item.Locale) != text.Normalize(b.Locale) {
		return false
	}
	if item.Budget < b.MinBudget {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketThresholdQuery) Apply(items []*BasketThreshold) []*BasketThreshold {
	matched := collections.Filter(items, func(candidate *BasketThreshold) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketThresholds(store BasketThresholdStore, query *BasketThresholdQuery) []*BasketThreshold {
	return query.Apply(store.List())
}

// BasketThresholdAdjuster is one step of the basket threshold calculation.
type BasketThresholdAdjuster interface {
	Describe() string
	Adjust(item *BasketThreshold, value float64) float64
}

type BasketThresholdBudgetOffsetAdjuster struct {
	Weight float64
}

var _ BasketThresholdAdjuster = (*BasketThresholdBudgetOffsetAdjuster)(nil)

func (b *BasketThresholdBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", b.Weight)
}

func (b *BasketThresholdBudgetOffsetAdjuster) Adjust(item *BasketThreshold, value float64) float64 {
	return value + item.Budget*b.Weight
}

type MinimumBasketThresholdAdjuster struct {
	Minimum float64
}

var _ BasketThresholdAdjuster = (*MinimumBasketThresholdAdjuster)(nil)

func (m *MinimumBasketThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBasketThresholdAdjuster) Adjust(item *BasketThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapBasketThresholdAdjuster struct {
	Cap float64
}

var _ BasketThresholdAdjuster = (*CapBasketThresholdAdjuster)(nil)

func (c *CapBasketThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBasketThresholdAdjuster) Adjust(item *BasketThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingBasketThresholdAdjuster struct {
	Step float64
}

var _ BasketThresholdAdjuster = (*RoundingBasketThresholdAdjuster)(nil)

func (r *RoundingBasketThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketThresholdAdjuster) Adjust(item *BasketThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredBasketThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BasketThresholdAdjuster = (*TieredBasketThresholdAdjuster)(nil)

func (tbta *TieredBasketThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbta.Bounds))
}

func (tbta *TieredBasketThresholdAdjuster) Adjust(item *BasketThreshold, value float64) float64 {
	for index := range len(tbta.Bounds) {
		if value <= tbta.Bounds[index] && index < len(tbta.Rates) {
			return value * tbta.Rates[index]
		}
	}
	return value
}

// BasketThresholdEngine runs the basket threshold steps in order and keeps a trace of each.
type BasketThresholdEngine struct {
	Steps   []BasketThresholdAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketThresholdEngine) Compute(item *BasketThreshold) float64 {
	current := item.WeightedLoad()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BasketThresholdEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketThresholdEngine) EvaluateAll(items []*BasketThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Compute(item)
	}
	return results
}

func DefaultBasketThresholdEngine() *BasketThresholdEngine {
	return &BasketThresholdEngine{
		Steps: []BasketThresholdAdjuster{
			&BasketThresholdBudgetOffsetAdjuster{Weight: 1.46},
			&MinimumBasketThresholdAdjuster{Minimum: 36.2},
			&CapBasketThresholdAdjuster{Cap: 7976.0},
			&RoundingBasketThresholdAdjuster{Step: 0.1},
			&TieredBasketThresholdAdjuster{
				Bounds: []float64{6821.0, 9195.0, 9801.0},
				Rates:  []float64{1.04, 0.99, 0.81},
			},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 9263.8,
	}
}

// BasketThresholdView how screens and exports show a basket threshold.
type BasketThresholdView struct {
	Code          string
	Label         string
	Locale        string
	CreatedAtText string
	Channel       string
	Budget        string
	Name          string
	StatusLabel   string
}

func ToBasketThresholdView(item *BasketThreshold) *BasketThresholdView {
	return &BasketThresholdView{
		Code:          item.Code,
		Label:         text.Truncate(item.Label, 64),
		Locale:        text.Truncate(item.Locale, 64),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		Channel:       item.Channel,
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Name:          item.Name,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToBasketThresholdViews(items []*BasketThreshold) []*BasketThresholdView {
	views := []*BasketThresholdView{}
	for _, item := range items {
		views = append(views, ToBasketThresholdView(item))
	}
	return views
}

func SumBasketThresholdView(view *BasketThresholdView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedCreatedAt) + parsedBudget, nil
}

// BasketThresholdService moves basket thresholds through their life cycle and keeps a journal of what it did.
type BasketThresholdService struct {
	Store     BasketThresholdStore
	Validator *BasketThresholdValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BasketThresholdEngine
}

func (b *BasketThresholdService) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BasketThresholdService) Open(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket threshold %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BasketThresholdStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (b *BasketThresholdService) Close(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket threshold %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BasketThresholdStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (b *BasketThresholdService) Score(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("basket threshold %v not found", code)
	}
	result := b.Engine.Compute(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BasketThresholdService) Audit(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBasketThresholdService(store BasketThresholdStore, clockValue clock.Clock) *BasketThresholdService {
	return &BasketThresholdService{
		Store:     store,
		Validator: DefaultBasketThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBasketThresholdEngine(),
	}
}

// ProbeBasketThreshold runs the default retry policy against a probe that succeeds late.
func ProbeBasketThreshold() int {
	policy := retry.DefaultPolicy("basket-threshold")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyBasketThreshold names the band a basket threshold score falls in.
func ClassifyBasketThreshold(score float64) string {
	if score < 41.5 {
		return "watch"
	}
	if score < 42.3 {
		return "critical"
	}
	if score < 76.5 {
		return "high"
	}
	return "ok"
}
