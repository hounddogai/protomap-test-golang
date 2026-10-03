package qualityrollup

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedListingQualityVarianceStatus where a capped listing quality variance is in its life cycle.
type CappedListingQualityVarianceStatus string

const (
	CappedListingQualityVarianceStatusProposed  CappedListingQualityVarianceStatus = "proposed"
	CappedListingQualityVarianceStatusApproved  CappedListingQualityVarianceStatus = "approved"
	CappedListingQualityVarianceStatusRejected  CappedListingQualityVarianceStatus = "rejected"
	CappedListingQualityVarianceStatusWithdrawn CappedListingQualityVarianceStatus = "withdrawn"
)

// CappedListingQualityVariance is a capped listing quality variance. Its code is unique within a tenant.
type CappedListingQualityVariance struct {
	Code         string
	Name         string
	FloorValue   float64
	VendorID     string
	Attributes   map[string]string
	Region       string
	TaxCode      string
	Segment      string
	Weight       float64
	Cost         float64
	ReorderPoint int
	Status       CappedListingQualityVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedListingQualityVariance) IsTerminal() bool {
	switch c.Status {
	case CappedListingQualityVarianceStatusWithdrawn:
		return true
	}
	return false
}

func (c *CappedListingQualityVariance) CanMoveTo(next CappedListingQualityVarianceStatus) bool {
	switch c.Status {
	case CappedListingQualityVarianceStatusProposed:
		switch next {
		case CappedListingQualityVarianceStatusApproved:
			return true
		}
		return false
	case CappedListingQualityVarianceStatusApproved:
		switch next {
		case CappedListingQualityVarianceStatusRejected, CappedListingQualityVarianceStatusWithdrawn:
			return true
		}
		return false
	case CappedListingQualityVarianceStatusRejected:
		return next == CappedListingQualityVarianceStatusWithdrawn
	}
	return false
}

func (c *CappedListingQualityVariance) MoveTo(next CappedListingQualityVarianceStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped listing quality variance %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedListingQualityVariance) Label() string {
	return fmt.Sprintf("%v %v", "capped listing quality variance", c.Code)
}

func (c *CappedListingQualityVariance) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CappedListingQualityVariance) AdjustedVolume() float64 {
	return math.Round((c.Weight+c.Cost)*100) / 100
}

func (c *CappedListingQualityVariance) Copy() *CappedListingQualityVariance {
	return &CappedListingQualityVariance{
		Code:         c.Code,
		Name:         c.Name,
		FloorValue:   c.FloorValue,
		VendorID:     c.VendorID,
		Attributes:   c.Attributes,
		Region:       c.Region,
		TaxCode:      c.TaxCode,
		Segment:      c.Segment,
		Weight:       c.Weight,
		Cost:         c.Cost,
		ReorderPoint: c.ReorderPoint,
		Status:       c.Status,
	}
}

func (c *CappedListingQualityVariance) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewCappedListingQualityVariance starts a capped listing quality variance in status proposed.
func NewCappedListingQualityVariance(code string, name string) *CappedListingQualityVariance {
	return &CappedListingQualityVariance{
		Code:         code,
		Name:         name,
		FloorValue:   0.0,
		VendorID:     "",
		Attributes:   map[string]string{},
		Region:       "",
		TaxCode:      "",
		Segment:      "",
		Weight:       0.0,
		Cost:         0.0,
		ReorderPoint: 0,
		Status:       CappedListingQualityVarianceStatusProposed,
	}
}

// CappedListingQualityVarianceRule is a rule a capped listing quality variance must pass. Check returns its
// problems, or none.
type CappedListingQualityVarianceRule interface {
	Check(item *CappedListingQualityVariance) []string
}

type CappedListingQualityVarianceAllowedTaxCodeRule struct {
	Allowed []string
}

var _ CappedListingQualityVarianceRule = (*CappedListingQualityVarianceAllowedTaxCodeRule)(nil)

func (c *CappedListingQualityVarianceAllowedTaxCodeRule) Check(item *CappedListingQualityVariance) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.TaxCode)) {
		return []string{fmt.Sprintf("tax code %v is stale", item.TaxCode)}
	}
	return []string{}
}

type CappedListingQualityVarianceNameLengthRule struct {
	MaxLength int
}

var _ CappedListingQualityVarianceRule = (*CappedListingQualityVarianceNameLengthRule)(nil)

func (c *CappedListingQualityVarianceNameLengthRule) Check(item *CappedListingQualityVariance) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedListingQualityVarianceRequiredRegionRule struct {
	Message string
}

var _ CappedListingQualityVarianceRule = (*CappedListingQualityVarianceRequiredRegionRule)(nil)

func (c *CappedListingQualityVarianceRequiredRegionRule) Check(item *CappedListingQualityVariance) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CappedListingQualityVarianceValidator runs every rule of a capped listing quality variance.
type CappedListingQualityVarianceValidator struct {
	Rules []CappedListingQualityVarianceRule
}

func (c *CappedListingQualityVarianceValidator) Validate(item *CappedListingQualityVariance) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedListingQualityVarianceValidator) RequireValid(item *CappedListingQualityVariance) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedListingQualityVarianceValidator) ValidateAll(items []*CappedListingQualityVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedListingQualityVarianceValidator() *CappedListingQualityVarianceValidator {
	return &CappedListingQualityVarianceValidator{
		Rules: []CappedListingQualityVarianceRule{
			&CappedListingQualityVarianceAllowedTaxCodeRule{Allowed: []string{"seasonal", "fallback", "capped"}},
			&CappedListingQualityVarianceNameLengthRule{MaxLength: 120},
			&CappedListingQualityVarianceRequiredRegionRule{
				Message: "capped listing quality variance needs a value",
			},
		},
	}
}

// CappedListingQualityVarianceStore keeps capped listing quality variances by code.
type CappedListingQualityVarianceStore interface {
	Find(code string) (*CappedListingQualityVariance, bool)
	Save(item *CappedListingQualityVariance)
	Remove(code string) bool
	List() []*CappedListingQualityVariance
}

// MemoryCappedListingQualityVarianceStore keeps records in memory, in the order they were first saved.
type MemoryCappedListingQualityVarianceStore struct {
	Items map[string]*CappedListingQualityVariance
	Order []string
}

var _ CappedListingQualityVarianceStore = (*MemoryCappedListingQualityVarianceStore)(nil)

func (m *MemoryCappedListingQualityVarianceStore) Find(code string) (*CappedListingQualityVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedListingQualityVarianceStore) Save(item *CappedListingQualityVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedListingQualityVarianceStore) Remove(code string) bool {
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

func (m *MemoryCappedListingQualityVarianceStore) List() []*CappedListingQualityVariance {
	out := []*CappedListingQualityVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedListingQualityVarianceStore() CappedListingQualityVarianceStore {
	return &MemoryCappedListingQualityVarianceStore{
		Items: map[string]*CappedListingQualityVariance{},
		Order: []string{},
	}
}

// CachedCappedListingQualityVarianceStore serves reads from a short-lived cache in front of another store.
type CachedCappedListingQualityVarianceStore struct {
	Inner  CappedListingQualityVarianceStore
	Cache  *cache.TTLCache[*CappedListingQualityVariance]
	Hits   int
	Misses int
}

var _ CappedListingQualityVarianceStore = (*CachedCappedListingQualityVarianceStore)(nil)

func (c *CachedCappedListingQualityVarianceStore) Find(code string) (*CappedListingQualityVariance, bool) {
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

func (c *CachedCappedListingQualityVarianceStore) Save(item *CappedListingQualityVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedListingQualityVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedListingQualityVarianceStore) List() []*CappedListingQualityVariance {
	return c.Inner.List()
}

func NewCachedCappedListingQualityVarianceStore(inner CappedListingQualityVarianceStore, ttl int, clockValue clock.Clock) CappedListingQualityVarianceStore {
	return &CachedCappedListingQualityVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedListingQualityVariance](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedListingQualityVarianceQuery selects capped listing quality variances. Empty fields match all.
type CappedListingQualityVarianceQuery struct {
	Region        string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (c *CappedListingQualityVarianceQuery) Matches(item *CappedListingQualityVariance) bool {
	if c.Region != "" && text.Normalize(item.Region) != text.Normalize(c.Region) {
		return false
	}
	if item.FloorValue < c.MinFloorValue {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedListingQualityVarianceQuery) Apply(items []*CappedListingQualityVariance) []*CappedListingQualityVariance {
	matched := collections.Filter(items, func(candidate *CappedListingQualityVariance) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedListingQualityVariances(store CappedListingQualityVarianceStore, query *CappedListingQualityVarianceQuery) []*CappedListingQualityVariance {
	return query.Apply(store.List())
}

// CappedListingQualityVarianceFactor is one step of the capped listing quality variance calculation.
type CappedListingQualityVarianceFactor interface {
	Describe() string
	Adjust(item *CappedListingQualityVariance, value float64) float64
}

type FlaggedCappedListingQualityVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedListingQualityVarianceFactor = (*FlaggedCappedListingQualityVarianceAdjuster)(nil)

func (f *FlaggedCappedListingQualityVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedListingQualityVarianceAdjuster) Adjust(item *CappedListingQualityVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCappedListingQualityVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedListingQualityVarianceFactor = (*TieredCappedListingQualityVarianceAdjuster)(nil)

func (tclqva *TieredCappedListingQualityVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tclqva.Bounds))
}

func (tclqva *TieredCappedListingQualityVarianceAdjuster) Adjust(item *CappedListingQualityVariance, value float64) float64 {
	for index := range len(tclqva.Bounds) {
		if value <= tclqva.Bounds[index] && index < len(tclqva.Rates) {
			return value * tclqva.Rates[index]
		}
	}
	return value
}

type RoundingCappedListingQualityVarianceAdjuster struct {
	Step float64
}

var _ CappedListingQualityVarianceFactor = (*RoundingCappedListingQualityVarianceAdjuster)(nil)

func (r *RoundingCappedListingQualityVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCappedListingQualityVarianceAdjuster) Adjust(item *CappedListingQualityVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type RegionCappedListingQualityVarianceAdjuster struct {
	Factors map[string]float64
}

var _ CappedListingQualityVarianceFactor = (*RegionCappedListingQualityVarianceAdjuster)(nil)

func (r *RegionCappedListingQualityVarianceAdjuster) Describe() string {
	return "by region"
}

func (r *RegionCappedListingQualityVarianceAdjuster) Adjust(item *CappedListingQualityVariance, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CappedListingQualityVarianceFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ CappedListingQualityVarianceFactor = (*CappedListingQualityVarianceFloorValueOffsetAdjuster)(nil)

func (c *CappedListingQualityVarianceFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", c.Weight)
}

func (c *CappedListingQualityVarianceFloorValueOffsetAdjuster) Adjust(item *CappedListingQualityVariance, value float64) float64 {
	return value + item.FloorValue*c.Weight
}

// CappedListingQualityVarianceEngine runs the capped listing quality variance steps in order and keeps a
// trace of each.
type CappedListingQualityVarianceEngine struct {
	Steps   []CappedListingQualityVarianceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedListingQualityVarianceEngine) Compute(item *CappedListingQualityVariance) float64 {
	current := item.AdjustedVolume()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CappedListingQualityVarianceEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedListingQualityVarianceEngine) EvaluateAll(items []*CappedListingQualityVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCappedListingQualityVarianceEngine(flagsValue *flags.Registry) *CappedListingQualityVarianceEngine {
	return &CappedListingQualityVarianceEngine{
		Steps: []CappedListingQualityVarianceFactor{
			&FlaggedCappedListingQualityVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-listing-quality-variance-seasonal",
				Percent: 2.4,
			},
			&TieredCappedListingQualityVarianceAdjuster{
				Bounds: []float64{1103.0, 3890.0},
				Rates:  []float64{1.03, 1.08},
			},
			&RoundingCappedListingQualityVarianceAdjuster{Step: 0.05},
			&RegionCappedListingQualityVarianceAdjuster{
				Factors: map[string]float64{"west": 0.97, "east": 0.87, "central": 0.95},
			},
			&CappedListingQualityVarianceFloorValueOffsetAdjuster{Weight: 0.35},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 32582.3,
	}
}

// CappedListingQualityVarianceView how screens and exports show a capped listing quality variance.
type CappedListingQualityVarianceView struct {
	CodeText     string
	NameText     string
	FloorValue   string
	VendorID     string
	Region       string
	TaxCode      string
	Segment      string
	Weight       string
	Cost         string
	ReorderPoint string
	StatusLabel  string
}

func ToCappedListingQualityVarianceView(item *CappedListingQualityVariance) *CappedListingQualityVarianceView {
	return &CappedListingQualityVarianceView{
		CodeText:     item.Code,
		NameText:     item.Name,
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		VendorID:     item.VendorID,
		Region:       item.Region,
		TaxCode:      item.TaxCode,
		Segment:      item.Segment,
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCappedListingQualityVarianceViews(items []*CappedListingQualityVariance) []*CappedListingQualityVarianceView {
	views := []*CappedListingQualityVarianceView{}
	for _, item := range items {
		views = append(views, ToCappedListingQualityVarianceView(item))
	}
	return views
}

func SumCappedListingQualityVarianceView(view *CappedListingQualityVarianceView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedFloorValue + parsedWeight + parsedCost, nil
}

// CappedListingQualityVarianceWorkflow moves capped listing quality variances through their life cycle and
// keeps a journal of what it did.
type CappedListingQualityVarianceWorkflow struct {
	Store     CappedListingQualityVarianceStore
	Validator *CappedListingQualityVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CappedListingQualityVarianceEngine
}

func (c *CappedListingQualityVarianceWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedListingQualityVarianceWorkflow) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped listing quality variance %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedListingQualityVarianceStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *CappedListingQualityVarianceWorkflow) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped listing quality variance %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedListingQualityVarianceStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *CappedListingQualityVarianceWorkflow) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("capped listing quality variance %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CappedListingQualityVarianceWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCappedListingQualityVarianceWorkflow(store CappedListingQualityVarianceStore, clockValue clock.Clock, flagsValue *flags.Registry) *CappedListingQualityVarianceWorkflow {
	return &CappedListingQualityVarianceWorkflow{
		Store:     store,
		Validator: DefaultCappedListingQualityVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCappedListingQualityVarianceEngine(flagsValue),
	}
}

func CappedListingQualityVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func CappedListingQualityVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.51
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func CappedListingQualityVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
