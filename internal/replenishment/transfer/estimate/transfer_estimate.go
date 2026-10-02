// Package estimate holds the transfer estimate records of replenishment's transfer work, and the rules,
// stores, and calculations around them.
package estimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferEstimateStatus where a transfer estimate is in its life cycle.
type TransferEstimateStatus string

const (
	TransferEstimateStatusRequested TransferEstimateStatus = "requested"
	TransferEstimateStatusGranted   TransferEstimateStatus = "granted"
	TransferEstimateStatusRevoked   TransferEstimateStatus = "revoked"
	TransferEstimateStatusExpired   TransferEstimateStatus = "expired"
)

// TransferEstimate is one transfer estimate, with what the planners need to act on it.
type TransferEstimate struct {
	Code      string
	Title     string
	Discount  float64
	EndsAt    int
	Threshold float64
	Retries   int
	Minimum   float64
	SKU       string
	Status    TransferEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (te *TransferEstimate) IsTerminal() bool {
	switch te.Status {
	case TransferEstimateStatusExpired:
		return true
	}
	return false
}

func (te *TransferEstimate) CanMoveTo(next TransferEstimateStatus) bool {
	switch te.Status {
	case TransferEstimateStatusRequested:
		switch next {
		case TransferEstimateStatusRevoked, TransferEstimateStatusExpired:
			return true
		}
		return false
	case TransferEstimateStatusGranted:
		return next == TransferEstimateStatusRevoked
	case TransferEstimateStatusRevoked:
		return next == TransferEstimateStatusExpired
	}
	return false
}

func (te *TransferEstimate) MoveTo(next TransferEstimateStatus) error {
	if !te.CanMoveTo(next) {
		return fmt.Errorf("transfer estimate %v cannot move from %v to %v", te.Code, te.Status, next)
	}
	te.Status = next
	te.EndsAt = int(time.Now().Unix())
	return nil
}

func (te *TransferEstimate) Label() string {
	return fmt.Sprintf("%v [%v]", te.Code, te.Title)
}

func (te *TransferEstimate) EffectiveVolume() float64 {
	return math.Round((float64(te.Retries)+te.Threshold)*100) / 100
}

func (te *TransferEstimate) Copy() *TransferEstimate {
	return &TransferEstimate{
		Code:      te.Code,
		Title:     te.Title,
		Discount:  te.Discount,
		EndsAt:    te.EndsAt,
		Threshold: te.Threshold,
		Retries:   te.Retries,
		Minimum:   te.Minimum,
		SKU:       te.SKU,
		Status:    te.Status,
	}
}

func (te *TransferEstimate) GroupKey() string {
	return text.Normalize(te.Title)
}

// NewTransferEstimate starts a transfer estimate in status requested.
func NewTransferEstimate(code string, title string) *TransferEstimate {
	return &TransferEstimate{
		Code:      code,
		Title:     title,
		Discount:  0.0,
		EndsAt:    0,
		Threshold: 0.0,
		Retries:   0,
		Minimum:   0.0,
		SKU:       "",
		Status:    TransferEstimateStatusRequested,
	}
}

// TransferEstimateRule is a rule a transfer estimate must pass. Check returns its problems, or none.
type TransferEstimateRule interface {
	Check(item *TransferEstimate) []string
}

type TransferEstimateDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ TransferEstimateRule = (*TransferEstimateDiscountRangeRule)(nil)

func (tedrr *TransferEstimateDiscountRangeRule) Check(item *TransferEstimate) []string {
	value := item.Discount
	problems := []string{}
	if value < tedrr.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, tedrr.Min))
	}
	if value > tedrr.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, tedrr.Max))
	}
	return problems
}

type TransferEstimateAllowedCodeRule struct {
	Allowed []string
}

var _ TransferEstimateRule = (*TransferEstimateAllowedCodeRule)(nil)

func (teacr *TransferEstimateAllowedCodeRule) Check(item *TransferEstimate) []string {
	if len(teacr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(teacr.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type TransferEstimateRequiredSKURule struct {
	Message string
}

var _ TransferEstimateRule = (*TransferEstimateRequiredSKURule)(nil)

func (tersr *TransferEstimateRequiredSKURule) Check(item *TransferEstimate) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{tersr.Message}
	}
	return []string{}
}

type TransferEstimateThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ TransferEstimateRule = (*TransferEstimateThresholdRangeRule)(nil)

func (tetrr *TransferEstimateThresholdRangeRule) Check(item *TransferEstimate) []string {
	value := item.Threshold
	problems := []string{}
	if value < tetrr.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, tetrr.Min))
	}
	if value > tetrr.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, tetrr.Max))
	}
	return problems
}

// TransferEstimateValidator runs every rule of a transfer estimate.
type TransferEstimateValidator struct {
	Rules []TransferEstimateRule
}

func (tev *TransferEstimateValidator) Validate(item *TransferEstimate) []string {
	problems := []string{}
	for _, rule := range tev.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tev *TransferEstimateValidator) RequireValid(item *TransferEstimate) error {
	problems := tev.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tev *TransferEstimateValidator) ValidateAll(items []*TransferEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tev.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferEstimateValidator() *TransferEstimateValidator {
	return &TransferEstimateValidator{
		Rules: []TransferEstimateRule{
			&TransferEstimateDiscountRangeRule{Min: 1.2, Max: 1989.0},
			&TransferEstimateAllowedCodeRule{Allowed: []string{"batched", "fallback", "primary"}},
			&TransferEstimateRequiredSKURule{Message: "transfer estimate needs a value"},
			&TransferEstimateThresholdRangeRule{Min: 1.6, Max: 2238.5},
		},
	}
}

// TransferEstimateStore keeps transfer estimates by code.
type TransferEstimateStore interface {
	Find(code string) (*TransferEstimate, bool)
	Save(item *TransferEstimate)
	Remove(code string) bool
	List() []*TransferEstimate
}

// MemoryTransferEstimateStore keeps records in memory, in the order they were first saved.
type MemoryTransferEstimateStore struct {
	Items map[string]*TransferEstimate
	Order []string
}

var _ TransferEstimateStore = (*MemoryTransferEstimateStore)(nil)

func (m *MemoryTransferEstimateStore) Find(code string) (*TransferEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferEstimateStore) Save(item *TransferEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferEstimateStore) Remove(code string) bool {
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

func (m *MemoryTransferEstimateStore) List() []*TransferEstimate {
	out := []*TransferEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferEstimateStore() TransferEstimateStore {
	return &MemoryTransferEstimateStore{Items: map[string]*TransferEstimate{}, Order: []string{}}
}

// CachedTransferEstimateStore serves reads from a short-lived cache in front of another store.
type CachedTransferEstimateStore struct {
	Inner  TransferEstimateStore
	Cache  *cache.TTLCache[*TransferEstimate]
	Hits   int
	Misses int
}

var _ TransferEstimateStore = (*CachedTransferEstimateStore)(nil)

func (c *CachedTransferEstimateStore) Find(code string) (*TransferEstimate, bool) {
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

func (c *CachedTransferEstimateStore) Save(item *TransferEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferEstimateStore) List() []*TransferEstimate {
	return c.Inner.List()
}

func NewCachedTransferEstimateStore(inner TransferEstimateStore, ttl int, clockValue clock.Clock) TransferEstimateStore {
	return &CachedTransferEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferEstimate](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferEstimateQuery selects transfer estimates. Empty fields match all.
type TransferEstimateQuery struct {
	Title        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (teq *TransferEstimateQuery) Matches(item *TransferEstimate) bool {
	if teq.Title != "" && text.Normalize(item.Title) != text.Normalize(teq.Title) {
		return false
	}
	if item.Threshold < teq.MinThreshold {
		return false
	}
	if len(teq.Statuses) > 0 && !slices.Contains(teq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (teq *TransferEstimateQuery) Apply(items []*TransferEstimate) []*TransferEstimate {
	matched := collections.Filter(items, func(candidate *TransferEstimate) bool { return teq.Matches(candidate) })
	if teq.Limit > 0 && len(matched) > teq.Limit {
		return collections.Take(matched, teq.Limit)
	}
	return matched
}

func FindTransferEstimates(store TransferEstimateStore, query *TransferEstimateQuery) []*TransferEstimate {
	return query.Apply(store.List())
}

// TransferEstimateFactor is one step of the transfer estimate calculation.
type TransferEstimateFactor interface {
	Describe() string
	Adjust(item *TransferEstimate, value float64) float64
}

type TransferEstimateDiscountOffsetAdjuster struct {
	Weight float64
}

var _ TransferEstimateFactor = (*TransferEstimateDiscountOffsetAdjuster)(nil)

func (tedoa *TransferEstimateDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", tedoa.Weight)
}

func (tedoa *TransferEstimateDiscountOffsetAdjuster) Adjust(item *TransferEstimate, value float64) float64 {
	return value + item.Discount*tedoa.Weight
}

type PercentTransferEstimateAdjuster struct {
	Percent float64
}

var _ TransferEstimateFactor = (*PercentTransferEstimateAdjuster)(nil)

func (p *PercentTransferEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTransferEstimateAdjuster) Adjust(item *TransferEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumTransferEstimateAdjuster struct {
	Minimum float64
}

var _ TransferEstimateFactor = (*MinimumTransferEstimateAdjuster)(nil)

func (m *MinimumTransferEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTransferEstimateAdjuster) Adjust(item *TransferEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedTransferEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TransferEstimateFactor = (*FlaggedTransferEstimateAdjuster)(nil)

func (f *FlaggedTransferEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTransferEstimateAdjuster) Adjust(item *TransferEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredTransferEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TransferEstimateFactor = (*TieredTransferEstimateAdjuster)(nil)

func (ttea *TieredTransferEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttea.Bounds))
}

func (ttea *TieredTransferEstimateAdjuster) Adjust(item *TransferEstimate, value float64) float64 {
	for index := range len(ttea.Bounds) {
		if value <= ttea.Bounds[index] && index < len(ttea.Rates) {
			return value * ttea.Rates[index]
		}
	}
	return value
}

type TitleTransferEstimateAdjuster struct {
	Factors map[string]float64
}

var _ TransferEstimateFactor = (*TitleTransferEstimateAdjuster)(nil)

func (ttea *TitleTransferEstimateAdjuster) Describe() string {
	return "by title"
}

func (ttea *TitleTransferEstimateAdjuster) Adjust(item *TransferEstimate, value float64) float64 {
	factor, ok := ttea.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// TransferEstimateEngine runs the transfer estimate steps in order and keeps a trace of each.
type TransferEstimateEngine struct {
	Steps   []TransferEstimateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tee *TransferEstimateEngine) Price(item *TransferEstimate) float64 {
	current := item.EffectiveVolume()
	tee.Trace = []string{}
	for index := range len(tee.Steps) {
		step := tee.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tee.Trace = append(tee.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tee.Floor {
		return tee.Floor
	}
	if current > tee.Ceiling {
		return tee.Ceiling
	}
	return current
}

func (tee *TransferEstimateEngine) Explain() string {
	return strings.Join(tee.Trace, "\n")
}

func (tee *TransferEstimateEngine) EvaluateAll(items []*TransferEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tee.Price(item)
	}
	return results
}

func DefaultTransferEstimateEngine(flagsValue *flags.Registry) *TransferEstimateEngine {
	return &TransferEstimateEngine{
		Steps: []TransferEstimateFactor{
			&TransferEstimateDiscountOffsetAdjuster{Weight: 0.79},
			&PercentTransferEstimateAdjuster{Percent: 6.8},
			&MinimumTransferEstimateAdjuster{Minimum: 19.0},
			&FlaggedTransferEstimateAdjuster{Flags: flagsValue, Flag: "transfer-estimate-capped", Percent: -6.9},
			&TieredTransferEstimateAdjuster{Bounds: []float64{454.0, 7388.0}, Rates: []float64{1.14, 1.05}},
			&TitleTransferEstimateAdjuster{
				Factors: map[string]float64{"east": 1.29, "south": 0.84, "west": 1.16},
			},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 71011.6,
	}
}

// TransferEstimateView how screens and exports show a transfer estimate.
type TransferEstimateView struct {
	Code        string
	TitleText   string
	Discount    string
	EndsAt      string
	Threshold   string
	Retries     string
	Minimum     string
	SKU         string
	StatusLabel string
}

func ToTransferEstimateView(item *TransferEstimate) *TransferEstimateView {
	return &TransferEstimateView{
		Code:        item.Code,
		TitleText:   item.Title,
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		EndsAt:      strconv.Itoa(item.EndsAt),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Retries:     strconv.Itoa(item.Retries),
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		SKU:         item.SKU,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToTransferEstimateViews(items []*TransferEstimate) []*TransferEstimateView {
	views := []*TransferEstimateView{}
	for _, item := range items {
		views = append(views, ToTransferEstimateView(item))
	}
	return views
}

func SumTransferEstimateView(view *TransferEstimateView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedDiscount + float64(parsedEndsAt) + parsedThreshold, nil
}

// TransferEstimateManager moves transfer estimates through their life cycle and keeps a journal of what it
// did.
type TransferEstimateManager struct {
	Store     TransferEstimateStore
	Validator *TransferEstimateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TransferEstimateEngine
}

func (tem *TransferEstimateManager) note(message string) {
	tem.Journal = append(tem.Journal, fmt.Sprintf("%v %v", tem.Clock.Now(), message))
}

func (tem *TransferEstimateManager) Submit(code string) error {
	item, ok := tem.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer estimate %v not found", code)
	}
	if err := tem.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TransferEstimateStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tem.Store.Save(item)
	tem.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (tem *TransferEstimateManager) Close(code string, reason string) error {
	item, ok := tem.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer estimate %v not found", code)
	}
	if item.IsTerminal() {
		tem.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TransferEstimateStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tem.Store.Save(item)
	tem.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (tem *TransferEstimateManager) Evaluate(code string) (float64, error) {
	item, ok := tem.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("transfer estimate %v not found", code)
	}
	result := tem.Engine.Price(item)
	tem.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tem *TransferEstimateManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range tem.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := tem.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tem.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTransferEstimateManager(store TransferEstimateStore, clockValue clock.Clock, flagsValue *flags.Registry) *TransferEstimateManager {
	return &TransferEstimateManager{
		Store:     store,
		Validator: DefaultTransferEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTransferEstimateEngine(flagsValue),
	}
}

func MergeTransferEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// TransferEstimateBudgetFit counts how many amounts fit in a budget of 3725.0, in order.
func TransferEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 3725.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyTransferEstimate names the band a transfer estimate score falls in.
func ClassifyTransferEstimate(score float64) string {
	if score < 15.3 {
		return "critical"
	}
	if score < 85.6 {
		return "low"
	}
	if score < 91.5 {
		return "ok"
	}
	return "minimal"
}

func TransferEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.88
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
