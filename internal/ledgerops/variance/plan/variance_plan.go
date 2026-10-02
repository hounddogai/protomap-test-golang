// Package plan holds the variance plan records of ledgerops's variance work, and the rules, stores, and
// calculations around them.
package plan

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

// VariancePlanStatus where a variance plan is in its life cycle.
type VariancePlanStatus string

const (
	VariancePlanStatusProposed  VariancePlanStatus = "proposed"
	VariancePlanStatusApproved  VariancePlanStatus = "approved"
	VariancePlanStatusRejected  VariancePlanStatus = "rejected"
	VariancePlanStatusWithdrawn VariancePlanStatus = "withdrawn"
)

// VariancePlan is a variance plan as the variance team keeps it.
type VariancePlan struct {
	Code         string
	Title        string
	Priority     int
	Budget       float64
	DiscountRate float64
	ExpiresAt    int
	Attributes   map[string]string
	Source       string
	Minimum      float64
	Status       VariancePlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VariancePlan) IsTerminal() bool {
	switch v.Status {
	case VariancePlanStatusWithdrawn:
		return true
	}
	return false
}

func (v *VariancePlan) CanMoveTo(next VariancePlanStatus) bool {
	switch v.Status {
	case VariancePlanStatusProposed:
		return next == VariancePlanStatusApproved
	case VariancePlanStatusApproved:
		return next == VariancePlanStatusRejected
	case VariancePlanStatusRejected:
		switch next {
		case VariancePlanStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (v *VariancePlan) MoveTo(next VariancePlanStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance plan %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	v.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (v *VariancePlan) Label() string {
	return fmt.Sprintf("%v %v", "variance plan", v.Code)
}

func (v *VariancePlan) Attribute(key string, fallback string) string {
	found, ok := v.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (v *VariancePlan) WeightedExposure() float64 {
	return math.Round(v.Budget*v.Minimum*100) / 100
}

func (v *VariancePlan) Copy() *VariancePlan {
	return &VariancePlan{
		Code:         v.Code,
		Title:        v.Title,
		Priority:     v.Priority,
		Budget:       v.Budget,
		DiscountRate: v.DiscountRate,
		ExpiresAt:    v.ExpiresAt,
		Attributes:   v.Attributes,
		Source:       v.Source,
		Minimum:      v.Minimum,
		Status:       v.Status,
	}
}

func (v *VariancePlan) GroupKey() string {
	return text.Normalize(v.Source)
}

// NewVariancePlan starts a variance plan in status proposed.
func NewVariancePlan(code string, title string) *VariancePlan {
	return &VariancePlan{
		Code:         code,
		Title:        title,
		Priority:     0,
		Budget:       0.0,
		DiscountRate: 0.0,
		ExpiresAt:    0,
		Attributes:   map[string]string{},
		Source:       "",
		Minimum:      0.0,
		Status:       VariancePlanStatusProposed,
	}
}

// VariancePlanStore keeps variance plans by code.
type VariancePlanStore interface {
	Find(code string) (*VariancePlan, bool)
	Save(item *VariancePlan)
	Remove(code string) bool
	List() []*VariancePlan
}

// MemoryVariancePlanStore keeps records in memory, in the order they were first saved.
type MemoryVariancePlanStore struct {
	Items map[string]*VariancePlan
	Order []string
}

var _ VariancePlanStore = (*MemoryVariancePlanStore)(nil)

func (m *MemoryVariancePlanStore) Find(code string) (*VariancePlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVariancePlanStore) Save(item *VariancePlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVariancePlanStore) Remove(code string) bool {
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

func (m *MemoryVariancePlanStore) List() []*VariancePlan {
	out := []*VariancePlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVariancePlanStore() VariancePlanStore {
	return &MemoryVariancePlanStore{Items: map[string]*VariancePlan{}, Order: []string{}}
}

// CachedVariancePlanStore serves reads from a short-lived cache in front of another store.
type CachedVariancePlanStore struct {
	Inner  VariancePlanStore
	Cache  *cache.TTLCache[*VariancePlan]
	Hits   int
	Misses int
}

var _ VariancePlanStore = (*CachedVariancePlanStore)(nil)

func (c *CachedVariancePlanStore) Find(code string) (*VariancePlan, bool) {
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

func (c *CachedVariancePlanStore) Save(item *VariancePlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVariancePlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVariancePlanStore) List() []*VariancePlan {
	return c.Inner.List()
}

func NewCachedVariancePlanStore(inner VariancePlanStore, ttl int, clockValue clock.Clock) VariancePlanStore {
	return &CachedVariancePlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VariancePlan](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VariancePlanQuery selects variance plans. Empty fields match all.
type VariancePlanQuery struct {
	Source    string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (v *VariancePlanQuery) Matches(item *VariancePlan) bool {
	if v.Source != "" && text.Normalize(item.Source) != text.Normalize(v.Source) {
		return false
	}
	if item.Budget < v.MinBudget {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VariancePlanQuery) Apply(items []*VariancePlan) []*VariancePlan {
	matched := collections.Filter(items, func(candidate *VariancePlan) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVariancePlans(store VariancePlanStore, query *VariancePlanQuery) []*VariancePlan {
	return query.Apply(store.List())
}

// VariancePlanFactor is one step of the variance plan calculation.
type VariancePlanFactor interface {
	Describe() string
	Adjust(item *VariancePlan, value float64) float64
}

type FlaggedVariancePlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ VariancePlanFactor = (*FlaggedVariancePlanAdjuster)(nil)

func (f *FlaggedVariancePlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedVariancePlanAdjuster) Adjust(item *VariancePlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SourceVariancePlanAdjuster struct {
	Factors map[string]float64
}

var _ VariancePlanFactor = (*SourceVariancePlanAdjuster)(nil)

func (s *SourceVariancePlanAdjuster) Describe() string {
	return "by source"
}

func (s *SourceVariancePlanAdjuster) Adjust(item *VariancePlan, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingVariancePlanAdjuster struct {
	Step float64
}

var _ VariancePlanFactor = (*RoundingVariancePlanAdjuster)(nil)

func (r *RoundingVariancePlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingVariancePlanAdjuster) Adjust(item *VariancePlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// VariancePlanEngine runs the variance plan steps in order and keeps a trace of each.
type VariancePlanEngine struct {
	Steps   []VariancePlanFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (v *VariancePlanEngine) Evaluate(item *VariancePlan) float64 {
	current := item.WeightedExposure()
	v.Trace = []string{}
	for _, step := range v.Steps {
		next := step.Adjust(item, current)
		v.Trace = append(v.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, v.Floor, v.Ceiling)
}

func (v *VariancePlanEngine) Explain() string {
	return strings.Join(v.Trace, "\n")
}

func (v *VariancePlanEngine) EvaluateAll(items []*VariancePlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = v.Evaluate(item)
	}
	return results
}

func DefaultVariancePlanEngine(flagsValue *flags.Registry) *VariancePlanEngine {
	return &VariancePlanEngine{
		Steps: []VariancePlanFactor{
			&FlaggedVariancePlanAdjuster{Flags: flagsValue, Flag: "variance-plan-lenient", Percent: 4.2},
			&SourceVariancePlanAdjuster{Factors: map[string]float64{"central": 0.86, "south": 1.32}},
			&RoundingVariancePlanAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 7816.0,
	}
}

// VariancePlanView how screens and exports show a variance plan.
type VariancePlanView struct {
	Code          string
	Title         string
	Priority      string
	BudgetText    string
	DiscountRate  string
	ExpiresAtText string
	Source        string
	MinimumText   string
	StatusLabel   string
}

func ToVariancePlanView(item *VariancePlan) *VariancePlanView {
	return &VariancePlanView{
		Code:          item.Code,
		Title:         item.Title,
		Priority:      strconv.Itoa(item.Priority),
		BudgetText:    strconv.FormatFloat(item.Budget, 'f', 2, 64),
		DiscountRate:  strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		Source:        item.Source,
		MinimumText:   strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToVariancePlanViews(items []*VariancePlan) []*VariancePlanView {
	views := []*VariancePlanView{}
	for _, item := range items {
		views = append(views, ToVariancePlanView(item))
	}
	return views
}

func SumVariancePlanView(view *VariancePlanView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedPriority) + parsedBudget + parsedDiscountRate, nil
}

func VariancePlanSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// VariancePlanBudgetFit counts how many amounts fit in a budget of 88639.0, in order.
func VariancePlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 88639.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeVariancePlanCode puts a variance plan code in its canonical VP- form.
func NormalizeVariancePlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "VP-") {
		return clean
	}
	return fmt.Sprintf("VP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyVariancePlan names the band a variance plan score falls in.
func ClassifyVariancePlan(score float64) string {
	if score < 50.0 {
		return "medium"
	}
	if score < 97.3 {
		return "high"
	}
	return "elevated"
}
