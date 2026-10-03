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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredShipFromStoreBundleStatus where a tiered ship from store bundle is in its life cycle.
type TieredShipFromStoreBundleStatus string

const (
	TieredShipFromStoreBundleStatusCreated   TieredShipFromStoreBundleStatus = "created"
	TieredShipFromStoreBundleStatusValidated TieredShipFromStoreBundleStatus = "validated"
	TieredShipFromStoreBundleStatusPublished TieredShipFromStoreBundleStatus = "published"
	TieredShipFromStoreBundleStatusRetired   TieredShipFromStoreBundleStatus = "retired"
)

// TieredShipFromStoreBundle is a tiered ship from store bundle as the ship from store team keeps it.
type TieredShipFromStoreBundle struct {
	Code            string
	Label           string
	Region          string
	Margin          float64
	Weight          float64
	DurationMinutes int
	Attributes      map[string]string
	ExternalRef     string
	Discount        float64
	Status          TieredShipFromStoreBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tsfsb *TieredShipFromStoreBundle) IsTerminal() bool {
	switch tsfsb.Status {
	case TieredShipFromStoreBundleStatusRetired:
		return true
	}
	return false
}

func (tsfsb *TieredShipFromStoreBundle) CanMoveTo(next TieredShipFromStoreBundleStatus) bool {
	switch tsfsb.Status {
	case TieredShipFromStoreBundleStatusCreated:
		switch next {
		case TieredShipFromStoreBundleStatusPublished:
			return true
		}
		return false
	case TieredShipFromStoreBundleStatusValidated:
		switch next {
		case TieredShipFromStoreBundleStatusPublished, TieredShipFromStoreBundleStatusRetired:
			return true
		}
		return false
	case TieredShipFromStoreBundleStatusPublished:
		switch next {
		case TieredShipFromStoreBundleStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (tsfsb *TieredShipFromStoreBundle) MoveTo(next TieredShipFromStoreBundleStatus) error {
	if !tsfsb.CanMoveTo(next) {
		return fmt.Errorf("tiered ship from store bundle %v cannot move from %v to %v", tsfsb.Code, tsfsb.Status, next)
	}
	tsfsb.Status = next
	return nil
}

func (tsfsb *TieredShipFromStoreBundle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "tiered ship from store bundle", tsfsb.Code)
}

func (tsfsb *TieredShipFromStoreBundle) Attribute(key string, fallback string) string {
	found, ok := tsfsb.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (tsfsb *TieredShipFromStoreBundle) ProjectedValue() float64 {
	return math.Round(tsfsb.Discount*tsfsb.Weight*100) / 100
}

func (tsfsb *TieredShipFromStoreBundle) Copy() *TieredShipFromStoreBundle {
	return &TieredShipFromStoreBundle{
		Code:            tsfsb.Code,
		Label:           tsfsb.Label,
		Region:          tsfsb.Region,
		Margin:          tsfsb.Margin,
		Weight:          tsfsb.Weight,
		DurationMinutes: tsfsb.DurationMinutes,
		Attributes:      tsfsb.Attributes,
		ExternalRef:     tsfsb.ExternalRef,
		Discount:        tsfsb.Discount,
		Status:          tsfsb.Status,
	}
}

func (tsfsb *TieredShipFromStoreBundle) GroupKey() string {
	return text.Normalize(tsfsb.Region)
}

// NewTieredShipFromStoreBundle starts a tiered ship from store bundle in status created.
func NewTieredShipFromStoreBundle(code string, label string) *TieredShipFromStoreBundle {
	return &TieredShipFromStoreBundle{
		Code:            code,
		Label:           label,
		Region:          "",
		Margin:          0.0,
		Weight:          0.0,
		DurationMinutes: 0,
		Attributes:      map[string]string{},
		ExternalRef:     "",
		Discount:        0.0,
		Status:          TieredShipFromStoreBundleStatusCreated,
	}
}

// TieredShipFromStoreBundleRule is a rule a tiered ship from store bundle must pass. Check returns its
// problems, or none.
type TieredShipFromStoreBundleRule interface {
	Check(item *TieredShipFromStoreBundle) []string
}

type TieredShipFromStoreBundleLabelLengthRule struct {
	MaxLength int
}

var _ TieredShipFromStoreBundleRule = (*TieredShipFromStoreBundleLabelLengthRule)(nil)

func (tsfsbllr *TieredShipFromStoreBundleLabelLengthRule) Check(item *TieredShipFromStoreBundle) []string {
	size := len(item.Label)
	if size > tsfsbllr.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, tsfsbllr.MaxLength)}
	}
	return []string{}
}

type TieredShipFromStoreBundleRegionLengthRule struct {
	MaxLength int
}

var _ TieredShipFromStoreBundleRule = (*TieredShipFromStoreBundleRegionLengthRule)(nil)

func (tsfsbrlr *TieredShipFromStoreBundleRegionLengthRule) Check(item *TieredShipFromStoreBundle) []string {
	size := len(item.Region)
	if size > tsfsbrlr.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, tsfsbrlr.MaxLength)}
	}
	return []string{}
}

type TieredShipFromStoreBundleMarginRangeRule struct {
	Min float64
	Max float64
}

var _ TieredShipFromStoreBundleRule = (*TieredShipFromStoreBundleMarginRangeRule)(nil)

func (tsfsbmrr *TieredShipFromStoreBundleMarginRangeRule) Check(item *TieredShipFromStoreBundle) []string {
	value := item.Margin
	problems := []string{}
	if value < tsfsbmrr.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, tsfsbmrr.Min))
	}
	if value > tsfsbmrr.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, tsfsbmrr.Max))
	}
	return problems
}

type TieredShipFromStoreBundleRequiredRegionRule struct {
	Message string
}

var _ TieredShipFromStoreBundleRule = (*TieredShipFromStoreBundleRequiredRegionRule)(nil)

func (tsfsbrrr *TieredShipFromStoreBundleRequiredRegionRule) Check(item *TieredShipFromStoreBundle) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{tsfsbrrr.Message}
	}
	return []string{}
}

type TieredShipFromStoreBundleDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ TieredShipFromStoreBundleRule = (*TieredShipFromStoreBundleDurationMinutesRangeRule)(nil)

func (tsfsbdmrr *TieredShipFromStoreBundleDurationMinutesRangeRule) Check(item *TieredShipFromStoreBundle) []string {
	value := item.DurationMinutes
	if value < tsfsbdmrr.Min || value > tsfsbdmrr.Max {
		return []string{
			fmt.Sprintf("duration minutes %v is outside %v to %v", value, tsfsbdmrr.Min, tsfsbdmrr.Max),
		}
	}
	return []string{}
}

// TieredShipFromStoreBundleValidator runs every rule of a tiered ship from store bundle.
type TieredShipFromStoreBundleValidator struct {
	Rules []TieredShipFromStoreBundleRule
}

func (tsfsbv *TieredShipFromStoreBundleValidator) Validate(item *TieredShipFromStoreBundle) []string {
	problems := []string{}
	for _, rule := range tsfsbv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tsfsbv *TieredShipFromStoreBundleValidator) RequireValid(item *TieredShipFromStoreBundle) error {
	problems := tsfsbv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tsfsbv *TieredShipFromStoreBundleValidator) ValidateAll(items []*TieredShipFromStoreBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tsfsbv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredShipFromStoreBundleValidator() *TieredShipFromStoreBundleValidator {
	return &TieredShipFromStoreBundleValidator{
		Rules: []TieredShipFromStoreBundleRule{
			&TieredShipFromStoreBundleLabelLengthRule{MaxLength: 3600},
			&TieredShipFromStoreBundleRegionLengthRule{MaxLength: 80},
			&TieredShipFromStoreBundleMarginRangeRule{Min: 1.6, Max: 1482.3},
			&TieredShipFromStoreBundleRequiredRegionRule{Message: "tiered ship from store bundle needs a value"},
			&TieredShipFromStoreBundleDurationMinutesRangeRule{Min: 1000, Max: 86400},
		},
	}
}

// TieredShipFromStoreBundleStore keeps tiered ship from store bundles by code.
type TieredShipFromStoreBundleStore interface {
	Find(code string) (*TieredShipFromStoreBundle, bool)
	Save(item *TieredShipFromStoreBundle)
	Remove(code string) bool
	List() []*TieredShipFromStoreBundle
}

// MemoryTieredShipFromStoreBundleStore keeps records in memory, in the order they were first saved.
type MemoryTieredShipFromStoreBundleStore struct {
	Items map[string]*TieredShipFromStoreBundle
	Order []string
}

var _ TieredShipFromStoreBundleStore = (*MemoryTieredShipFromStoreBundleStore)(nil)

func (m *MemoryTieredShipFromStoreBundleStore) Find(code string) (*TieredShipFromStoreBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredShipFromStoreBundleStore) Save(item *TieredShipFromStoreBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredShipFromStoreBundleStore) Remove(code string) bool {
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

func (m *MemoryTieredShipFromStoreBundleStore) List() []*TieredShipFromStoreBundle {
	out := []*TieredShipFromStoreBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredShipFromStoreBundleStore() TieredShipFromStoreBundleStore {
	return &MemoryTieredShipFromStoreBundleStore{
		Items: map[string]*TieredShipFromStoreBundle{},
		Order: []string{},
	}
}

// CachedTieredShipFromStoreBundleStore serves reads from a short-lived cache in front of another store.
type CachedTieredShipFromStoreBundleStore struct {
	Inner  TieredShipFromStoreBundleStore
	Cache  *cache.TTLCache[*TieredShipFromStoreBundle]
	Hits   int
	Misses int
}

var _ TieredShipFromStoreBundleStore = (*CachedTieredShipFromStoreBundleStore)(nil)

func (c *CachedTieredShipFromStoreBundleStore) Find(code string) (*TieredShipFromStoreBundle, bool) {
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

func (c *CachedTieredShipFromStoreBundleStore) Save(item *TieredShipFromStoreBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredShipFromStoreBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredShipFromStoreBundleStore) List() []*TieredShipFromStoreBundle {
	return c.Inner.List()
}

func NewCachedTieredShipFromStoreBundleStore(inner TieredShipFromStoreBundleStore, ttl int, clockValue clock.Clock) TieredShipFromStoreBundleStore {
	return &CachedTieredShipFromStoreBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredShipFromStoreBundle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredShipFromStoreBundleQuery selects tiered ship from store bundles. Empty fields match all.
type TieredShipFromStoreBundleQuery struct {
	Region             string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (tsfsbq *TieredShipFromStoreBundleQuery) Matches(item *TieredShipFromStoreBundle) bool {
	if tsfsbq.Region != "" && text.Normalize(item.Region) != text.Normalize(tsfsbq.Region) {
		return false
	}
	if item.DurationMinutes < tsfsbq.MinDurationMinutes {
		return false
	}
	if len(tsfsbq.Statuses) > 0 && !slices.Contains(tsfsbq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tsfsbq *TieredShipFromStoreBundleQuery) Apply(items []*TieredShipFromStoreBundle) []*TieredShipFromStoreBundle {
	matched := collections.Filter(items, func(candidate *TieredShipFromStoreBundle) bool { return tsfsbq.Matches(candidate) })
	if tsfsbq.Limit > 0 && len(matched) > tsfsbq.Limit {
		return collections.Take(matched, tsfsbq.Limit)
	}
	return matched
}

func FindTieredShipFromStoreBundles(store TieredShipFromStoreBundleStore, query *TieredShipFromStoreBundleQuery) []*TieredShipFromStoreBundle {
	return query.Apply(store.List())
}

// TieredShipFromStoreBundleStep is one step of the tiered ship from store bundle calculation.
type TieredShipFromStoreBundleStep interface {
	Describe() string
	Adjust(item *TieredShipFromStoreBundle, value float64) float64
}

type TieredShipFromStoreBundleWeightOffsetAdjuster struct {
	Weight float64
}

var _ TieredShipFromStoreBundleStep = (*TieredShipFromStoreBundleWeightOffsetAdjuster)(nil)

func (tsfsbwoa *TieredShipFromStoreBundleWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", tsfsbwoa.Weight)
}

func (tsfsbwoa *TieredShipFromStoreBundleWeightOffsetAdjuster) Adjust(item *TieredShipFromStoreBundle, value float64) float64 {
	return value + item.Weight*tsfsbwoa.Weight
}

type CapTieredShipFromStoreBundleAdjuster struct {
	Cap float64
}

var _ TieredShipFromStoreBundleStep = (*CapTieredShipFromStoreBundleAdjuster)(nil)

func (c *CapTieredShipFromStoreBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTieredShipFromStoreBundleAdjuster) Adjust(item *TieredShipFromStoreBundle, value float64) float64 {
	return min(value, c.Cap)
}

type PercentTieredShipFromStoreBundleAdjuster struct {
	Percent float64
}

var _ TieredShipFromStoreBundleStep = (*PercentTieredShipFromStoreBundleAdjuster)(nil)

func (p *PercentTieredShipFromStoreBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredShipFromStoreBundleAdjuster) Adjust(item *TieredShipFromStoreBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RegionTieredShipFromStoreBundleAdjuster struct {
	Factors map[string]float64
}

var _ TieredShipFromStoreBundleStep = (*RegionTieredShipFromStoreBundleAdjuster)(nil)

func (r *RegionTieredShipFromStoreBundleAdjuster) Describe() string {
	return "by region"
}

func (r *RegionTieredShipFromStoreBundleAdjuster) Adjust(item *TieredShipFromStoreBundle, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// TieredShipFromStoreBundleEngine runs the tiered ship from store bundle steps in order and keeps a trace of
// each.
type TieredShipFromStoreBundleEngine struct {
	Steps   []TieredShipFromStoreBundleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tsfsbe *TieredShipFromStoreBundleEngine) Price(item *TieredShipFromStoreBundle) float64 {
	current := item.ProjectedValue()
	tsfsbe.Trace = []string{}
	for _, step := range tsfsbe.Steps {
		next := step.Adjust(item, current)
		tsfsbe.Trace = append(tsfsbe.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tsfsbe.Floor, tsfsbe.Ceiling)
}

func (tsfsbe *TieredShipFromStoreBundleEngine) Explain() string {
	return strings.Join(tsfsbe.Trace, "\n")
}

func (tsfsbe *TieredShipFromStoreBundleEngine) EvaluateAll(items []*TieredShipFromStoreBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tsfsbe.Price(item)
	}
	return results
}

func DefaultTieredShipFromStoreBundleEngine() *TieredShipFromStoreBundleEngine {
	return &TieredShipFromStoreBundleEngine{
		Steps: []TieredShipFromStoreBundleStep{
			&TieredShipFromStoreBundleWeightOffsetAdjuster{Weight: 0.82},
			&CapTieredShipFromStoreBundleAdjuster{Cap: 33536.0},
			&PercentTieredShipFromStoreBundleAdjuster{Percent: -22.2},
			&RegionTieredShipFromStoreBundleAdjuster{Factors: map[string]float64{"south": 0.94}},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 23309.6,
	}
}

// TieredShipFromStoreBundleManager moves tiered ship from store bundles through their life cycle and keeps a
// journal of what it did.
type TieredShipFromStoreBundleManager struct {
	Store     TieredShipFromStoreBundleStore
	Validator *TieredShipFromStoreBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredShipFromStoreBundleEngine
}

func (tsfsbm *TieredShipFromStoreBundleManager) note(message string) {
	tsfsbm.Journal = append(tsfsbm.Journal, fmt.Sprintf("%v %v", tsfsbm.Clock.Now(), message))
}

func (tsfsbm *TieredShipFromStoreBundleManager) Submit(code string) error {
	item, ok := tsfsbm.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered ship from store bundle %v not found", code)
	}
	if err := tsfsbm.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredShipFromStoreBundleStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tsfsbm.Store.Save(item)
	tsfsbm.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (tsfsbm *TieredShipFromStoreBundleManager) Retire(code string, reason string) error {
	item, ok := tsfsbm.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered ship from store bundle %v not found", code)
	}
	if item.IsTerminal() {
		tsfsbm.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredShipFromStoreBundleStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tsfsbm.Store.Save(item)
	tsfsbm.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (tsfsbm *TieredShipFromStoreBundleManager) Score(code string) (float64, error) {
	item, ok := tsfsbm.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered ship from store bundle %v not found", code)
	}
	result := tsfsbm.Engine.Price(item)
	tsfsbm.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tsfsbm *TieredShipFromStoreBundleManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range tsfsbm.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tsfsbm.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tsfsbm.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredShipFromStoreBundleManager(store TieredShipFromStoreBundleStore, clockValue clock.Clock) *TieredShipFromStoreBundleManager {
	return &TieredShipFromStoreBundleManager{
		Store:     store,
		Validator: DefaultTieredShipFromStoreBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredShipFromStoreBundleEngine(),
	}
}

func MergeTieredShipFromStoreBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeTieredShipFromStoreBundle runs the default retry policy against a probe that succeeds late.
func ProbeTieredShipFromStoreBundle() int {
	policy := retry.DefaultPolicy("tiered-ship-from-store-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyTieredShipFromStoreBundle names the band a tiered ship from store bundle score falls in.
func ClassifyTieredShipFromStoreBundle(score float64) string {
	if score < 4.1 {
		return "watch"
	}
	if score < 47.1 {
		return "low"
	}
	if score < 85.6 {
		return "ok"
	}
	return "elevated"
}
