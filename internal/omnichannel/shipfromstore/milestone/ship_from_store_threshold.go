package milestone

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShipFromStoreThresholdStatus where a ship from store threshold is in its life cycle.
type ShipFromStoreThresholdStatus string

const (
	ShipFromStoreThresholdStatusIdle     ShipFromStoreThresholdStatus = "idle"
	ShipFromStoreThresholdStatusWarming  ShipFromStoreThresholdStatus = "warming"
	ShipFromStoreThresholdStatusReady    ShipFromStoreThresholdStatus = "ready"
	ShipFromStoreThresholdStatusDraining ShipFromStoreThresholdStatus = "draining"
	ShipFromStoreThresholdStatusStopped  ShipFromStoreThresholdStatus = "stopped"
)

// ShipFromStoreThreshold is a ship from store threshold. Its code is unique within a tenant.
type ShipFromStoreThreshold struct {
	Code        string
	Label       string
	Cost        float64
	Description string
	Ratio       float64
	Aisle       string
	Retries     int
	SKU         string
	Status      ShipFromStoreThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreThreshold) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreThresholdStatusStopped:
		return true
	}
	return false
}

func (s *ShipFromStoreThreshold) CanMoveTo(next ShipFromStoreThresholdStatus) bool {
	switch s.Status {
	case ShipFromStoreThresholdStatusIdle:
		switch next {
		case ShipFromStoreThresholdStatusReady, ShipFromStoreThresholdStatusDraining:
			return true
		}
		return false
	case ShipFromStoreThresholdStatusWarming:
		switch next {
		case ShipFromStoreThresholdStatusReady, ShipFromStoreThresholdStatusStopped:
			return true
		}
		return false
	case ShipFromStoreThresholdStatusReady:
		return next == ShipFromStoreThresholdStatusDraining
	case ShipFromStoreThresholdStatusDraining:
		return next == ShipFromStoreThresholdStatusStopped
	}
	return false
}

func (s *ShipFromStoreThreshold) MoveTo(next ShipFromStoreThresholdStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store threshold %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreThreshold) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *ShipFromStoreThreshold) EffectiveVolume() float64 {
	return math.Round((s.Cost+s.Ratio)*100) / 100
}

func (s *ShipFromStoreThreshold) Copy() *ShipFromStoreThreshold {
	return &ShipFromStoreThreshold{
		Code:        s.Code,
		Label:       s.Label,
		Cost:        s.Cost,
		Description: s.Description,
		Ratio:       s.Ratio,
		Aisle:       s.Aisle,
		Retries:     s.Retries,
		SKU:         s.SKU,
		Status:      s.Status,
	}
}

func (s *ShipFromStoreThreshold) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewShipFromStoreThreshold starts a ship from store threshold in status idle.
func NewShipFromStoreThreshold(code string, label string) *ShipFromStoreThreshold {
	return &ShipFromStoreThreshold{
		Code:        code,
		Label:       label,
		Cost:        0.0,
		Description: "",
		Ratio:       0.0,
		Aisle:       "",
		Retries:     0,
		SKU:         "",
		Status:      ShipFromStoreThresholdStatusIdle,
	}
}

// ShipFromStoreThresholdRule is a rule a ship from store threshold must pass. Check returns its problems, or
// none.
type ShipFromStoreThresholdRule interface {
	Check(item *ShipFromStoreThreshold) []string
}

type ShipFromStoreThresholdRatioRangeRule struct {
	Min float64
	Max float64
}

var _ ShipFromStoreThresholdRule = (*ShipFromStoreThresholdRatioRangeRule)(nil)

func (s *ShipFromStoreThresholdRatioRangeRule) Check(item *ShipFromStoreThreshold) []string {
	value := item.Ratio
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, s.Max))
	}
	return problems
}

type ShipFromStoreThresholdRequiredDescriptionRule struct {
	Message string
}

var _ ShipFromStoreThresholdRule = (*ShipFromStoreThresholdRequiredDescriptionRule)(nil)

func (s *ShipFromStoreThresholdRequiredDescriptionRule) Check(item *ShipFromStoreThreshold) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreThresholdDescriptionLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreThresholdRule = (*ShipFromStoreThresholdDescriptionLengthRule)(nil)

func (s *ShipFromStoreThresholdDescriptionLengthRule) Check(item *ShipFromStoreThreshold) []string {
	size := len(item.Description)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreThresholdLabelLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreThresholdRule = (*ShipFromStoreThresholdLabelLengthRule)(nil)

func (s *ShipFromStoreThresholdLabelLengthRule) Check(item *ShipFromStoreThreshold) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreThresholdCodeLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreThresholdRule = (*ShipFromStoreThresholdCodeLengthRule)(nil)

func (s *ShipFromStoreThresholdCodeLengthRule) Check(item *ShipFromStoreThreshold) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreThresholdCodePrefixRule struct {
	Prefix string
}

var _ ShipFromStoreThresholdRule = (*ShipFromStoreThresholdCodePrefixRule)(nil)

func (s *ShipFromStoreThresholdCodePrefixRule) Check(item *ShipFromStoreThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// ShipFromStoreThresholdValidator runs every rule of a ship from store threshold.
type ShipFromStoreThresholdValidator struct {
	Rules []ShipFromStoreThresholdRule
}

func (s *ShipFromStoreThresholdValidator) Validate(item *ShipFromStoreThreshold) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *ShipFromStoreThresholdValidator) RequireValid(item *ShipFromStoreThreshold) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreThresholdValidator) ValidateAll(items []*ShipFromStoreThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreThresholdValidator() *ShipFromStoreThresholdValidator {
	return &ShipFromStoreThresholdValidator{
		Rules: []ShipFromStoreThresholdRule{
			&ShipFromStoreThresholdRatioRangeRule{Min: 2.5, Max: 3829.3},
			&ShipFromStoreThresholdRequiredDescriptionRule{
				Message: "ship from store threshold needs this field",
			},
			&ShipFromStoreThresholdDescriptionLengthRule{MaxLength: 64},
			&ShipFromStoreThresholdLabelLengthRule{MaxLength: 120},
			&ShipFromStoreThresholdCodeLengthRule{MaxLength: 86400},
			&ShipFromStoreThresholdCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// ShipFromStoreThresholdStore keeps ship from store thresholds by code.
type ShipFromStoreThresholdStore interface {
	Find(code string) (*ShipFromStoreThreshold, bool)
	Save(item *ShipFromStoreThreshold)
	Remove(code string) bool
	List() []*ShipFromStoreThreshold
}

// MemoryShipFromStoreThresholdStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStoreThresholdStore struct {
	Items map[string]*ShipFromStoreThreshold
	Order []string
}

var _ ShipFromStoreThresholdStore = (*MemoryShipFromStoreThresholdStore)(nil)

func (m *MemoryShipFromStoreThresholdStore) Find(code string) (*ShipFromStoreThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStoreThresholdStore) Save(item *ShipFromStoreThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStoreThresholdStore) Remove(code string) bool {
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

func (m *MemoryShipFromStoreThresholdStore) List() []*ShipFromStoreThreshold {
	out := []*ShipFromStoreThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStoreThresholdStore() ShipFromStoreThresholdStore {
	return &MemoryShipFromStoreThresholdStore{Items: map[string]*ShipFromStoreThreshold{}, Order: []string{}}
}

// CachedShipFromStoreThresholdStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStoreThresholdStore struct {
	Inner  ShipFromStoreThresholdStore
	Cache  *cache.TTLCache[*ShipFromStoreThreshold]
	Hits   int
	Misses int
}

var _ ShipFromStoreThresholdStore = (*CachedShipFromStoreThresholdStore)(nil)

func (c *CachedShipFromStoreThresholdStore) Find(code string) (*ShipFromStoreThreshold, bool) {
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

func (c *CachedShipFromStoreThresholdStore) Save(item *ShipFromStoreThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStoreThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStoreThresholdStore) List() []*ShipFromStoreThreshold {
	return c.Inner.List()
}

func NewCachedShipFromStoreThresholdStore(inner ShipFromStoreThresholdStore, ttl int, clockValue clock.Clock) ShipFromStoreThresholdStore {
	return &CachedShipFromStoreThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStoreThreshold](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStoreThresholdQuery selects ship from store thresholds. Empty fields match all.
type ShipFromStoreThresholdQuery struct {
	Label    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (s *ShipFromStoreThresholdQuery) Matches(item *ShipFromStoreThreshold) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Cost < s.MinCost {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShipFromStoreThresholdQuery) Apply(items []*ShipFromStoreThreshold) []*ShipFromStoreThreshold {
	matched := collections.Filter(items, func(candidate *ShipFromStoreThreshold) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStoreThresholds(store ShipFromStoreThresholdStore, query *ShipFromStoreThresholdQuery) []*ShipFromStoreThreshold {
	return query.Apply(store.List())
}

// ShipFromStoreThresholdAdjuster is one step of the ship from store threshold calculation.
type ShipFromStoreThresholdAdjuster interface {
	Describe() string
	Adjust(item *ShipFromStoreThreshold, value float64) float64
}

type RoundingShipFromStoreThresholdAdjuster struct {
	Step float64
}

var _ ShipFromStoreThresholdAdjuster = (*RoundingShipFromStoreThresholdAdjuster)(nil)

func (r *RoundingShipFromStoreThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShipFromStoreThresholdAdjuster) Adjust(item *ShipFromStoreThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumShipFromStoreThresholdAdjuster struct {
	Minimum float64
}

var _ ShipFromStoreThresholdAdjuster = (*MinimumShipFromStoreThresholdAdjuster)(nil)

func (m *MinimumShipFromStoreThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShipFromStoreThresholdAdjuster) Adjust(item *ShipFromStoreThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapShipFromStoreThresholdAdjuster struct {
	Cap float64
}

var _ ShipFromStoreThresholdAdjuster = (*CapShipFromStoreThresholdAdjuster)(nil)

func (c *CapShipFromStoreThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShipFromStoreThresholdAdjuster) Adjust(item *ShipFromStoreThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type PercentShipFromStoreThresholdAdjuster struct {
	Percent float64
}

var _ ShipFromStoreThresholdAdjuster = (*PercentShipFromStoreThresholdAdjuster)(nil)

func (p *PercentShipFromStoreThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShipFromStoreThresholdAdjuster) Adjust(item *ShipFromStoreThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ShipFromStoreThresholdRatioOffsetAdjuster struct {
	Weight float64
}

var _ ShipFromStoreThresholdAdjuster = (*ShipFromStoreThresholdRatioOffsetAdjuster)(nil)

func (s *ShipFromStoreThresholdRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", s.Weight)
}

func (s *ShipFromStoreThresholdRatioOffsetAdjuster) Adjust(item *ShipFromStoreThreshold, value float64) float64 {
	return value + item.Ratio*s.Weight
}

// ShipFromStoreThresholdEngine runs the ship from store threshold steps in order and keeps a trace of each.
type ShipFromStoreThresholdEngine struct {
	Steps   []ShipFromStoreThresholdAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShipFromStoreThresholdEngine) Price(item *ShipFromStoreThreshold) float64 {
	current := item.EffectiveVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShipFromStoreThresholdEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShipFromStoreThresholdEngine) EvaluateAll(items []*ShipFromStoreThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShipFromStoreThresholdEngine() *ShipFromStoreThresholdEngine {
	return &ShipFromStoreThresholdEngine{
		Steps: []ShipFromStoreThresholdAdjuster{
			&RoundingShipFromStoreThresholdAdjuster{Step: 5.0},
			&MinimumShipFromStoreThresholdAdjuster{Minimum: 7.3},
			&CapShipFromStoreThresholdAdjuster{Cap: 16743.0},
			&PercentShipFromStoreThresholdAdjuster{Percent: -18.2},
			&ShipFromStoreThresholdRatioOffsetAdjuster{Weight: 0.91},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 14181.8,
	}
}

// ShipFromStoreThresholdView how screens and exports show a ship from store threshold.
type ShipFromStoreThresholdView struct {
	CodeText    string
	Label       string
	CostText    string
	Description string
	RatioText   string
	AisleText   string
	Retries     string
	SKUText     string
	StatusLabel string
}

func ToShipFromStoreThresholdView(item *ShipFromStoreThreshold) *ShipFromStoreThresholdView {
	return &ShipFromStoreThresholdView{
		CodeText:    item.Code,
		Label:       item.Label,
		CostText:    strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Description: item.Description,
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		AisleText:   item.Aisle,
		Retries:     strconv.Itoa(item.Retries),
		SKUText:     item.SKU,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStoreThresholdViews(items []*ShipFromStoreThreshold) []*ShipFromStoreThresholdView {
	views := []*ShipFromStoreThresholdView{}
	for _, item := range items {
		views = append(views, ToShipFromStoreThresholdView(item))
	}
	return views
}

func SumShipFromStoreThresholdView(view *ShipFromStoreThresholdView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return parsedCost + parsedRatio + float64(parsedRetries), nil
}

func ShipFromStoreThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.13
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeShipFromStoreThresholdCode puts a ship from store threshold code in its canonical SFST- form.
func NormalizeShipFromStoreThresholdCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SFST-") {
		return clean
	}
	return fmt.Sprintf("SFST-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ShipFromStoreThresholdBudgetFit counts how many amounts fit in a budget of 15261.0, in order.
func ShipFromStoreThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 15261.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
