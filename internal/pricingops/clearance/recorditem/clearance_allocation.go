package recorditem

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

// ClearanceAllocationStatus where a clearance allocation is in its life cycle.
type ClearanceAllocationStatus string

const (
	ClearanceAllocationStatusProposed  ClearanceAllocationStatus = "proposed"
	ClearanceAllocationStatusApproved  ClearanceAllocationStatus = "approved"
	ClearanceAllocationStatusRejected  ClearanceAllocationStatus = "rejected"
	ClearanceAllocationStatusWithdrawn ClearanceAllocationStatus = "withdrawn"
)

// ClearanceAllocation is a clearance allocation as the clearance team keeps it.
type ClearanceAllocation struct {
	Code         string
	Title        string
	Margin       float64
	Archived     bool
	Country      string
	Ratio        float64
	Priority     int
	Summary      string
	Category     string
	Reviewer     string
	ReorderPoint int
	Status       ClearanceAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceAllocation) IsTerminal() bool {
	switch c.Status {
	case ClearanceAllocationStatusWithdrawn:
		return true
	}
	return false
}

func (c *ClearanceAllocation) CanMoveTo(next ClearanceAllocationStatus) bool {
	switch c.Status {
	case ClearanceAllocationStatusProposed:
		switch next {
		case ClearanceAllocationStatusWithdrawn:
			return true
		}
		return false
	case ClearanceAllocationStatusApproved:
		return next == ClearanceAllocationStatusRejected || next == ClearanceAllocationStatusWithdrawn
	case ClearanceAllocationStatusRejected:
		return next == ClearanceAllocationStatusWithdrawn
	}
	return false
}

func (c *ClearanceAllocation) MoveTo(next ClearanceAllocationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance allocation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceAllocation) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *ClearanceAllocation) AdjustedVolume() float64 {
	return math.Round(c.Ratio*c.Margin*100) / 100
}

func (c *ClearanceAllocation) Copy() *ClearanceAllocation {
	return &ClearanceAllocation{
		Code:         c.Code,
		Title:        c.Title,
		Margin:       c.Margin,
		Archived:     c.Archived,
		Country:      c.Country,
		Ratio:        c.Ratio,
		Priority:     c.Priority,
		Summary:      c.Summary,
		Category:     c.Category,
		Reviewer:     c.Reviewer,
		ReorderPoint: c.ReorderPoint,
		Status:       c.Status,
	}
}

func (c *ClearanceAllocation) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewClearanceAllocation starts a clearance allocation in status proposed.
func NewClearanceAllocation(code string, title string) *ClearanceAllocation {
	return &ClearanceAllocation{
		Code:         code,
		Title:        title,
		Margin:       0.0,
		Archived:     false,
		Country:      "",
		Ratio:        0.0,
		Priority:     0,
		Summary:      "",
		Category:     "",
		Reviewer:     "",
		ReorderPoint: 0,
		Status:       ClearanceAllocationStatusProposed,
	}
}

// ClearanceAllocationRule is a rule a clearance allocation must pass. Check returns its problems, or none.
type ClearanceAllocationRule interface {
	Check(item *ClearanceAllocation) []string
}

type ClearanceAllocationSummaryLengthRule struct {
	MaxLength int
}

var _ ClearanceAllocationRule = (*ClearanceAllocationSummaryLengthRule)(nil)

func (c *ClearanceAllocationSummaryLengthRule) Check(item *ClearanceAllocation) []string {
	size := len(item.Summary)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceAllocationRequiredSummaryRule struct {
	Message string
}

var _ ClearanceAllocationRule = (*ClearanceAllocationRequiredSummaryRule)(nil)

func (c *ClearanceAllocationRequiredSummaryRule) Check(item *ClearanceAllocation) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceAllocationRequiredTitleRule struct {
	Message string
}

var _ ClearanceAllocationRule = (*ClearanceAllocationRequiredTitleRule)(nil)

func (c *ClearanceAllocationRequiredTitleRule) Check(item *ClearanceAllocation) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ClearanceAllocationValidator runs every rule of a clearance allocation.
type ClearanceAllocationValidator struct {
	Rules []ClearanceAllocationRule
}

func (c *ClearanceAllocationValidator) Validate(item *ClearanceAllocation) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClearanceAllocationValidator) RequireValid(item *ClearanceAllocation) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceAllocationValidator) ValidateAll(items []*ClearanceAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceAllocationValidator() *ClearanceAllocationValidator {
	return &ClearanceAllocationValidator{
		Rules: []ClearanceAllocationRule{
			&ClearanceAllocationSummaryLengthRule{MaxLength: 64},
			&ClearanceAllocationRequiredSummaryRule{Message: "clearance allocation needs a value"},
			&ClearanceAllocationRequiredTitleRule{Message: "clearance allocation needs a value"},
		},
	}
}

// ClearanceAllocationStore keeps clearance allocations by code.
type ClearanceAllocationStore interface {
	Find(code string) (*ClearanceAllocation, bool)
	Save(item *ClearanceAllocation)
	Remove(code string) bool
	List() []*ClearanceAllocation
}

// MemoryClearanceAllocationStore keeps records in memory, in the order they were first saved.
type MemoryClearanceAllocationStore struct {
	Items map[string]*ClearanceAllocation
	Order []string
}

var _ ClearanceAllocationStore = (*MemoryClearanceAllocationStore)(nil)

func (m *MemoryClearanceAllocationStore) Find(code string) (*ClearanceAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearanceAllocationStore) Save(item *ClearanceAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearanceAllocationStore) Remove(code string) bool {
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

func (m *MemoryClearanceAllocationStore) List() []*ClearanceAllocation {
	out := []*ClearanceAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearanceAllocationStore() ClearanceAllocationStore {
	return &MemoryClearanceAllocationStore{Items: map[string]*ClearanceAllocation{}, Order: []string{}}
}

// CachedClearanceAllocationStore serves reads from a short-lived cache in front of another store.
type CachedClearanceAllocationStore struct {
	Inner  ClearanceAllocationStore
	Cache  *cache.TTLCache[*ClearanceAllocation]
	Hits   int
	Misses int
}

var _ ClearanceAllocationStore = (*CachedClearanceAllocationStore)(nil)

func (c *CachedClearanceAllocationStore) Find(code string) (*ClearanceAllocation, bool) {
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

func (c *CachedClearanceAllocationStore) Save(item *ClearanceAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearanceAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearanceAllocationStore) List() []*ClearanceAllocation {
	return c.Inner.List()
}

func NewCachedClearanceAllocationStore(inner ClearanceAllocationStore, ttl int, clockValue clock.Clock) ClearanceAllocationStore {
	return &CachedClearanceAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearanceAllocation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearanceAllocationQuery selects clearance allocations. Empty fields match all.
type ClearanceAllocationQuery struct {
	Country   string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (c *ClearanceAllocationQuery) Matches(item *ClearanceAllocation) bool {
	if c.Country != "" && text.Normalize(item.Country) != text.Normalize(c.Country) {
		return false
	}
	if item.Margin < c.MinMargin {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClearanceAllocationQuery) Apply(items []*ClearanceAllocation) []*ClearanceAllocation {
	matched := collections.Filter(items, func(candidate *ClearanceAllocation) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearanceAllocations(store ClearanceAllocationStore, query *ClearanceAllocationQuery) []*ClearanceAllocation {
	return query.Apply(store.List())
}

// ClearanceAllocationAdjuster is one step of the clearance allocation calculation.
type ClearanceAllocationAdjuster interface {
	Describe() string
	Adjust(item *ClearanceAllocation, value float64) float64
}

type TieredClearanceAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClearanceAllocationAdjuster = (*TieredClearanceAllocationAdjuster)(nil)

func (tcaa *TieredClearanceAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcaa.Bounds))
}

func (tcaa *TieredClearanceAllocationAdjuster) Adjust(item *ClearanceAllocation, value float64) float64 {
	for index := range len(tcaa.Bounds) {
		if value <= tcaa.Bounds[index] && index < len(tcaa.Rates) {
			return value * tcaa.Rates[index]
		}
	}
	return value
}

type PercentClearanceAllocationAdjuster struct {
	Percent float64
}

var _ ClearanceAllocationAdjuster = (*PercentClearanceAllocationAdjuster)(nil)

func (p *PercentClearanceAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClearanceAllocationAdjuster) Adjust(item *ClearanceAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapClearanceAllocationAdjuster struct {
	Cap float64
}

var _ ClearanceAllocationAdjuster = (*CapClearanceAllocationAdjuster)(nil)

func (c *CapClearanceAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClearanceAllocationAdjuster) Adjust(item *ClearanceAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type ClearanceAllocationPriorityOffsetAdjuster struct {
	Weight float64
}

var _ ClearanceAllocationAdjuster = (*ClearanceAllocationPriorityOffsetAdjuster)(nil)

func (c *ClearanceAllocationPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", c.Weight)
}

func (c *ClearanceAllocationPriorityOffsetAdjuster) Adjust(item *ClearanceAllocation, value float64) float64 {
	return value + float64(item.Priority)*c.Weight
}

// ClearanceAllocationEngine runs the clearance allocation steps in order and keeps a trace of each.
type ClearanceAllocationEngine struct {
	Steps   []ClearanceAllocationAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceAllocationEngine) Run(item *ClearanceAllocation) float64 {
	current := item.AdjustedVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClearanceAllocationEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceAllocationEngine) EvaluateAll(items []*ClearanceAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultClearanceAllocationEngine() *ClearanceAllocationEngine {
	return &ClearanceAllocationEngine{
		Steps: []ClearanceAllocationAdjuster{
			&TieredClearanceAllocationAdjuster{
				Bounds: []float64{5255.0, 7561.0, 9821.0},
				Rates:  []float64{0.85, 1.13, 0.83},
			},
			&PercentClearanceAllocationAdjuster{Percent: 5.7},
			&CapClearanceAllocationAdjuster{Cap: 38552.0},
			&ClearanceAllocationPriorityOffsetAdjuster{Weight: 0.37},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 47460.7,
	}
}

// ClearanceAllocationView how screens and exports show a clearance allocation.
type ClearanceAllocationView struct {
	Code         string
	Title        string
	MarginText   string
	ArchivedText string
	Country      string
	Ratio        string
	Priority     string
	Summary      string
	Category     string
	ReviewerText string
	ReorderPoint string
	StatusLabel  string
}

func ToClearanceAllocationView(item *ClearanceAllocation) *ClearanceAllocationView {
	return &ClearanceAllocationView{
		Code:         text.Truncate(item.Code, 64),
		Title:        item.Title,
		MarginText:   strconv.FormatFloat(item.Margin, 'f', 2, 64),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		Country:      text.Truncate(item.Country, 120),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Priority:     strconv.Itoa(item.Priority),
		Summary:      text.Truncate(item.Summary, 80),
		Category:     item.Category,
		ReviewerText: text.Truncate(item.Reviewer, 64),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceAllocationViews(items []*ClearanceAllocation) []*ClearanceAllocationView {
	views := []*ClearanceAllocationView{}
	for _, item := range items {
		views = append(views, ToClearanceAllocationView(item))
	}
	return views
}

func SumClearanceAllocationView(view *ClearanceAllocationView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedMargin + parsedRatio + float64(parsedPriority), nil
}

func ClearanceAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func ClearanceAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.29
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
