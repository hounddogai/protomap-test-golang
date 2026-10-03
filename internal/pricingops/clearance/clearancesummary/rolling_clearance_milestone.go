package clearancesummary

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingClearanceMilestoneStatus where a rolling clearance milestone is in its life cycle.
type RollingClearanceMilestoneStatus string

const (
	RollingClearanceMilestoneStatusOpen     RollingClearanceMilestoneStatus = "open"
	RollingClearanceMilestoneStatusInReview RollingClearanceMilestoneStatus = "in_review"
	RollingClearanceMilestoneStatusResolved RollingClearanceMilestoneStatus = "resolved"
	RollingClearanceMilestoneStatusReopened RollingClearanceMilestoneStatus = "reopened"
	RollingClearanceMilestoneStatusArchived RollingClearanceMilestoneStatus = "archived"
)

// RollingClearanceMilestone is a rolling clearance milestone. Its code is unique within a tenant.
type RollingClearanceMilestone struct {
	Code         string
	Name         string
	Threshold    float64
	Source       string
	Weight       float64
	Budget       float64
	SKU          string
	Summary      string
	GraceDays    int
	ContactEmail string
	LeadTimeDays int
	Status       RollingClearanceMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingClearanceMilestone) IsTerminal() bool {
	switch r.Status {
	case RollingClearanceMilestoneStatusArchived:
		return true
	}
	return false
}

func (r *RollingClearanceMilestone) CanMoveTo(next RollingClearanceMilestoneStatus) bool {
	switch r.Status {
	case RollingClearanceMilestoneStatusOpen:
		return next == RollingClearanceMilestoneStatusInReview
	case RollingClearanceMilestoneStatusInReview:
		return next == RollingClearanceMilestoneStatusReopened
	case RollingClearanceMilestoneStatusResolved:
		return next == RollingClearanceMilestoneStatusReopened
	case RollingClearanceMilestoneStatusReopened:
		return next == RollingClearanceMilestoneStatusArchived
	}
	return false
}

func (r *RollingClearanceMilestone) MoveTo(next RollingClearanceMilestoneStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling clearance milestone %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingClearanceMilestone) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RollingClearanceMilestone) WeightedExposure() float64 {
	return math.Round((r.Threshold-float64(r.GraceDays))*100) / 100
}

func (r *RollingClearanceMilestone) Copy() *RollingClearanceMilestone {
	return &RollingClearanceMilestone{
		Code:         r.Code,
		Name:         r.Name,
		Threshold:    r.Threshold,
		Source:       r.Source,
		Weight:       r.Weight,
		Budget:       r.Budget,
		SKU:          r.SKU,
		Summary:      r.Summary,
		GraceDays:    r.GraceDays,
		ContactEmail: r.ContactEmail,
		LeadTimeDays: r.LeadTimeDays,
		Status:       r.Status,
	}
}

func (r *RollingClearanceMilestone) GroupKey() string {
	return text.Normalize(r.Source)
}

// NewRollingClearanceMilestone starts a rolling clearance milestone in status open.
func NewRollingClearanceMilestone(code string, name string) *RollingClearanceMilestone {
	return &RollingClearanceMilestone{
		Code:         code,
		Name:         name,
		Threshold:    0.0,
		Source:       "",
		Weight:       0.0,
		Budget:       0.0,
		SKU:          "",
		Summary:      "",
		GraceDays:    0,
		ContactEmail: "",
		LeadTimeDays: 0,
		Status:       RollingClearanceMilestoneStatusOpen,
	}
}

// RollingClearanceMilestoneRule is a rule a rolling clearance milestone must pass. Check returns its
// problems, or none.
type RollingClearanceMilestoneRule interface {
	Check(item *RollingClearanceMilestone) []string
}

type RollingClearanceMilestoneSourceLengthRule struct {
	MaxLength int
}

var _ RollingClearanceMilestoneRule = (*RollingClearanceMilestoneSourceLengthRule)(nil)

func (r *RollingClearanceMilestoneSourceLengthRule) Check(item *RollingClearanceMilestone) []string {
	size := len(item.Source)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingClearanceMilestoneRequiredNameRule struct {
	Message string
}

var _ RollingClearanceMilestoneRule = (*RollingClearanceMilestoneRequiredNameRule)(nil)

func (r *RollingClearanceMilestoneRequiredNameRule) Check(item *RollingClearanceMilestone) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingClearanceMilestoneRequiredSourceRule struct {
	Message string
}

var _ RollingClearanceMilestoneRule = (*RollingClearanceMilestoneRequiredSourceRule)(nil)

func (r *RollingClearanceMilestoneRequiredSourceRule) Check(item *RollingClearanceMilestone) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingClearanceMilestoneGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ RollingClearanceMilestoneRule = (*RollingClearanceMilestoneGraceDaysRangeRule)(nil)

func (r *RollingClearanceMilestoneGraceDaysRangeRule) Check(item *RollingClearanceMilestone) []string {
	value := item.GraceDays
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, r.Max))
	}
	return problems
}

type RollingClearanceMilestoneSKULengthRule struct {
	MaxLength int
}

var _ RollingClearanceMilestoneRule = (*RollingClearanceMilestoneSKULengthRule)(nil)

func (r *RollingClearanceMilestoneSKULengthRule) Check(item *RollingClearanceMilestone) []string {
	size := len(item.SKU)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingClearanceMilestoneNameLengthRule struct {
	MaxLength int
}

var _ RollingClearanceMilestoneRule = (*RollingClearanceMilestoneNameLengthRule)(nil)

func (r *RollingClearanceMilestoneNameLengthRule) Check(item *RollingClearanceMilestone) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RollingClearanceMilestoneValidator runs every rule of a rolling clearance milestone.
type RollingClearanceMilestoneValidator struct {
	Rules []RollingClearanceMilestoneRule
}

func (r *RollingClearanceMilestoneValidator) Validate(item *RollingClearanceMilestone) []string {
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

func (r *RollingClearanceMilestoneValidator) RequireValid(item *RollingClearanceMilestone) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingClearanceMilestoneValidator) ValidateAll(items []*RollingClearanceMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingClearanceMilestoneValidator() *RollingClearanceMilestoneValidator {
	return &RollingClearanceMilestoneValidator{
		Rules: []RollingClearanceMilestoneRule{
			&RollingClearanceMilestoneSourceLengthRule{MaxLength: 1000},
			&RollingClearanceMilestoneRequiredNameRule{Message: "rolling clearance milestone needs an entry"},
			&RollingClearanceMilestoneRequiredSourceRule{
				Message: "rolling clearance milestone needs this field",
			},
			&RollingClearanceMilestoneGraceDaysRangeRule{Min: 80, Max: 3600},
			&RollingClearanceMilestoneSKULengthRule{MaxLength: 86400},
			&RollingClearanceMilestoneNameLengthRule{MaxLength: 80},
		},
	}
}

// RollingClearanceMilestoneStore keeps rolling clearance milestones by code.
type RollingClearanceMilestoneStore interface {
	Find(code string) (*RollingClearanceMilestone, bool)
	Save(item *RollingClearanceMilestone)
	Remove(code string) bool
	List() []*RollingClearanceMilestone
}

// MemoryRollingClearanceMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryRollingClearanceMilestoneStore struct {
	Items map[string]*RollingClearanceMilestone
	Order []string
}

var _ RollingClearanceMilestoneStore = (*MemoryRollingClearanceMilestoneStore)(nil)

func (m *MemoryRollingClearanceMilestoneStore) Find(code string) (*RollingClearanceMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingClearanceMilestoneStore) Save(item *RollingClearanceMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingClearanceMilestoneStore) Remove(code string) bool {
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

func (m *MemoryRollingClearanceMilestoneStore) List() []*RollingClearanceMilestone {
	out := []*RollingClearanceMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingClearanceMilestoneStore() RollingClearanceMilestoneStore {
	return &MemoryRollingClearanceMilestoneStore{
		Items: map[string]*RollingClearanceMilestone{},
		Order: []string{},
	}
}

// CachedRollingClearanceMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedRollingClearanceMilestoneStore struct {
	Inner  RollingClearanceMilestoneStore
	Cache  *cache.TTLCache[*RollingClearanceMilestone]
	Hits   int
	Misses int
}

var _ RollingClearanceMilestoneStore = (*CachedRollingClearanceMilestoneStore)(nil)

func (c *CachedRollingClearanceMilestoneStore) Find(code string) (*RollingClearanceMilestone, bool) {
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

func (c *CachedRollingClearanceMilestoneStore) Save(item *RollingClearanceMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingClearanceMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingClearanceMilestoneStore) List() []*RollingClearanceMilestone {
	return c.Inner.List()
}

func NewCachedRollingClearanceMilestoneStore(inner RollingClearanceMilestoneStore, ttl int, clockValue clock.Clock) RollingClearanceMilestoneStore {
	return &CachedRollingClearanceMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingClearanceMilestone](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingClearanceMilestoneQuery selects rolling clearance milestones. Empty fields match all.
type RollingClearanceMilestoneQuery struct {
	Source          string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (r *RollingClearanceMilestoneQuery) Matches(item *RollingClearanceMilestone) bool {
	if r.Source != "" && text.Normalize(item.Source) != text.Normalize(r.Source) {
		return false
	}
	if item.LeadTimeDays < r.MinLeadTimeDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingClearanceMilestoneQuery) Apply(items []*RollingClearanceMilestone) []*RollingClearanceMilestone {
	matched := collections.Filter(items, func(candidate *RollingClearanceMilestone) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingClearanceMilestones(store RollingClearanceMilestoneStore, query *RollingClearanceMilestoneQuery) []*RollingClearanceMilestone {
	return query.Apply(store.List())
}

// RollingClearanceMilestoneAdjuster is one step of the rolling clearance milestone calculation.
type RollingClearanceMilestoneAdjuster interface {
	Describe() string
	Adjust(item *RollingClearanceMilestone, value float64) float64
}

type MinimumRollingClearanceMilestoneAdjuster struct {
	Minimum float64
}

var _ RollingClearanceMilestoneAdjuster = (*MinimumRollingClearanceMilestoneAdjuster)(nil)

func (m *MinimumRollingClearanceMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRollingClearanceMilestoneAdjuster) Adjust(item *RollingClearanceMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredRollingClearanceMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingClearanceMilestoneAdjuster = (*TieredRollingClearanceMilestoneAdjuster)(nil)

func (trcma *TieredRollingClearanceMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trcma.Bounds))
}

func (trcma *TieredRollingClearanceMilestoneAdjuster) Adjust(item *RollingClearanceMilestone, value float64) float64 {
	for index := range len(trcma.Bounds) {
		if value <= trcma.Bounds[index] && index < len(trcma.Rates) {
			return value * trcma.Rates[index]
		}
	}
	return value
}

type CapRollingClearanceMilestoneAdjuster struct {
	Cap float64
}

var _ RollingClearanceMilestoneAdjuster = (*CapRollingClearanceMilestoneAdjuster)(nil)

func (c *CapRollingClearanceMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingClearanceMilestoneAdjuster) Adjust(item *RollingClearanceMilestone, value float64) float64 {
	return min(value, c.Cap)
}

// RollingClearanceMilestoneEngine runs the rolling clearance milestone steps in order and keeps a trace of
// each.
type RollingClearanceMilestoneEngine struct {
	Steps   []RollingClearanceMilestoneAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingClearanceMilestoneEngine) Run(item *RollingClearanceMilestone) float64 {
	current := item.WeightedExposure()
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

func (r *RollingClearanceMilestoneEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingClearanceMilestoneEngine) EvaluateAll(items []*RollingClearanceMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRollingClearanceMilestoneEngine() *RollingClearanceMilestoneEngine {
	return &RollingClearanceMilestoneEngine{
		Steps: []RollingClearanceMilestoneAdjuster{
			&MinimumRollingClearanceMilestoneAdjuster{Minimum: 25.3},
			&TieredRollingClearanceMilestoneAdjuster{
				Bounds: []float64{16.0, 5162.0},
				Rates:  []float64{0.88, 1.16},
			},
			&CapRollingClearanceMilestoneAdjuster{Cap: 12758.0},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 27003.1,
	}
}

// RollingClearanceMilestoneView how screens and exports show a rolling clearance milestone.
type RollingClearanceMilestoneView struct {
	Code          string
	Name          string
	Threshold     string
	Source        string
	Weight        string
	Budget        string
	SKU           string
	Summary       string
	GraceDaysText string
	ContactEmail  string
	LeadTimeDays  string
	StatusLabel   string
}

func ToRollingClearanceMilestoneView(item *RollingClearanceMilestone) *RollingClearanceMilestoneView {
	return &RollingClearanceMilestoneView{
		Code:          item.Code,
		Name:          item.Name,
		Threshold:     strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Source:        item.Source,
		Weight:        strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		SKU:           item.SKU,
		Summary:       text.Truncate(item.Summary, 64),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		ContactEmail:  item.ContactEmail,
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRollingClearanceMilestoneViews(items []*RollingClearanceMilestone) []*RollingClearanceMilestoneView {
	views := []*RollingClearanceMilestoneView{}
	for _, item := range items {
		views = append(views, ToRollingClearanceMilestoneView(item))
	}
	return views
}

func SumRollingClearanceMilestoneView(view *RollingClearanceMilestoneView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedThreshold + parsedWeight + parsedBudget, nil
}

// NormalizeRollingClearanceMilestoneCode puts a rolling clearance milestone code in its canonical RCM- form.
func NormalizeRollingClearanceMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RCM-") {
		return clean
	}
	return fmt.Sprintf("RCM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// RollingClearanceMilestoneBudgetFit counts how many amounts fit in a budget of 98890.0, in order.
func RollingClearanceMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 98890.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
