package request

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CommissionPlanStatus where a commission plan is in its life cycle.
type CommissionPlanStatus string

const (
	CommissionPlanStatusIdle     CommissionPlanStatus = "idle"
	CommissionPlanStatusWarming  CommissionPlanStatus = "warming"
	CommissionPlanStatusReady    CommissionPlanStatus = "ready"
	CommissionPlanStatusDraining CommissionPlanStatus = "draining"
	CommissionPlanStatusStopped  CommissionPlanStatus = "stopped"
)

// CommissionPlan is a commission plan as the commission team keeps it.
type CommissionPlan struct {
	Code         string
	Name         string
	Visible      bool
	ReorderPoint int
	BasketSize   int
	MarginRate   float64
	Status       CommissionPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionPlan) IsTerminal() bool {
	switch c.Status {
	case CommissionPlanStatusStopped:
		return true
	}
	return false
}

func (c *CommissionPlan) CanMoveTo(next CommissionPlanStatus) bool {
	switch c.Status {
	case CommissionPlanStatusIdle:
		return next == CommissionPlanStatusDraining
	case CommissionPlanStatusWarming:
		switch next {
		case CommissionPlanStatusDraining, CommissionPlanStatusStopped:
			return true
		}
		return false
	case CommissionPlanStatusReady:
		return next == CommissionPlanStatusDraining || next == CommissionPlanStatusStopped
	case CommissionPlanStatusDraining:
		return next == CommissionPlanStatusStopped
	}
	return false
}

func (c *CommissionPlan) MoveTo(next CommissionPlanStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission plan %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionPlan) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Name)
}

func (c *CommissionPlan) NetTotal() float64 {
	return math.Round((float64(c.BasketSize)-float64(c.ReorderPoint))*100) / 100
}

func (c *CommissionPlan) Copy() *CommissionPlan {
	return &CommissionPlan{
		Code:         c.Code,
		Name:         c.Name,
		Visible:      c.Visible,
		ReorderPoint: c.ReorderPoint,
		BasketSize:   c.BasketSize,
		MarginRate:   c.MarginRate,
		Status:       c.Status,
	}
}

func (c *CommissionPlan) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCommissionPlan starts a commission plan in status idle.
func NewCommissionPlan(code string, name string) *CommissionPlan {
	return &CommissionPlan{
		Code:         code,
		Name:         name,
		Visible:      false,
		ReorderPoint: 0,
		BasketSize:   0,
		MarginRate:   0.0,
		Status:       CommissionPlanStatusIdle,
	}
}

// CommissionPlanRule is a rule a commission plan must pass. Check returns its problems, or none.
type CommissionPlanRule interface {
	Check(item *CommissionPlan) []string
}

type CommissionPlanReorderPointRangeRule struct {
	Min int
	Max int
}

var _ CommissionPlanRule = (*CommissionPlanReorderPointRangeRule)(nil)

func (c *CommissionPlanReorderPointRangeRule) Check(item *CommissionPlan) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionPlanCodeLengthRule struct {
	MaxLength int
}

var _ CommissionPlanRule = (*CommissionPlanCodeLengthRule)(nil)

func (c *CommissionPlanCodeLengthRule) Check(item *CommissionPlan) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionPlanMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ CommissionPlanRule = (*CommissionPlanMarginRateRangeRule)(nil)

func (c *CommissionPlanMarginRateRangeRule) Check(item *CommissionPlan) []string {
	value := item.MarginRate
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionPlanNameLengthRule struct {
	MaxLength int
}

var _ CommissionPlanRule = (*CommissionPlanNameLengthRule)(nil)

func (c *CommissionPlanNameLengthRule) Check(item *CommissionPlan) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionPlanCodePrefixRule struct {
	Prefix string
}

var _ CommissionPlanRule = (*CommissionPlanCodePrefixRule)(nil)

func (c *CommissionPlanCodePrefixRule) Check(item *CommissionPlan) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CommissionPlanRequiredCodeRule struct {
	Message string
}

var _ CommissionPlanRule = (*CommissionPlanRequiredCodeRule)(nil)

func (c *CommissionPlanRequiredCodeRule) Check(item *CommissionPlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CommissionPlanValidator runs every rule of a commission plan.
type CommissionPlanValidator struct {
	Rules []CommissionPlanRule
}

func (c *CommissionPlanValidator) Validate(item *CommissionPlan) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CommissionPlanValidator) RequireValid(item *CommissionPlan) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionPlanValidator) ValidateAll(items []*CommissionPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionPlanValidator() *CommissionPlanValidator {
	return &CommissionPlanValidator{
		Rules: []CommissionPlanRule{
			&CommissionPlanReorderPointRangeRule{Min: 255, Max: 86400},
			&CommissionPlanCodeLengthRule{MaxLength: 255},
			&CommissionPlanMarginRateRangeRule{Min: 2.4, Max: 1899.6},
			&CommissionPlanNameLengthRule{MaxLength: 32},
			&CommissionPlanCodePrefixRule{Prefix: "Q"},
			&CommissionPlanRequiredCodeRule{Message: "commission plan needs this field"},
		},
	}
}

// CommissionPlanStore keeps commission plans by code.
type CommissionPlanStore interface {
	Find(code string) (*CommissionPlan, bool)
	Save(item *CommissionPlan)
	Remove(code string) bool
	List() []*CommissionPlan
}

// MemoryCommissionPlanStore keeps records in memory, in the order they were first saved.
type MemoryCommissionPlanStore struct {
	Items map[string]*CommissionPlan
	Order []string
}

var _ CommissionPlanStore = (*MemoryCommissionPlanStore)(nil)

func (m *MemoryCommissionPlanStore) Find(code string) (*CommissionPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionPlanStore) Save(item *CommissionPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionPlanStore) Remove(code string) bool {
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

func (m *MemoryCommissionPlanStore) List() []*CommissionPlan {
	out := []*CommissionPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionPlanStore() CommissionPlanStore {
	return &MemoryCommissionPlanStore{Items: map[string]*CommissionPlan{}, Order: []string{}}
}

// CachedCommissionPlanStore serves reads from a short-lived cache in front of another store.
type CachedCommissionPlanStore struct {
	Inner  CommissionPlanStore
	Cache  *cache.TTLCache[*CommissionPlan]
	Hits   int
	Misses int
}

var _ CommissionPlanStore = (*CachedCommissionPlanStore)(nil)

func (c *CachedCommissionPlanStore) Find(code string) (*CommissionPlan, bool) {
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

func (c *CachedCommissionPlanStore) Save(item *CommissionPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionPlanStore) List() []*CommissionPlan {
	return c.Inner.List()
}

func NewCachedCommissionPlanStore(inner CommissionPlanStore, ttl int, clockValue clock.Clock) CommissionPlanStore {
	return &CachedCommissionPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionPlan](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionPlanQuery selects commission plans. Empty fields match all.
type CommissionPlanQuery struct {
	Name            string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (c *CommissionPlanQuery) Matches(item *CommissionPlan) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.ReorderPoint < c.MinReorderPoint {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionPlanQuery) Apply(items []*CommissionPlan) []*CommissionPlan {
	matched := collections.Filter(items, func(candidate *CommissionPlan) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionPlans(store CommissionPlanStore, query *CommissionPlanQuery) []*CommissionPlan {
	return query.Apply(store.List())
}

// CommissionPlanFactor is one step of the commission plan calculation.
type CommissionPlanFactor interface {
	Describe() string
	Adjust(item *CommissionPlan, value float64) float64
}

type FlaggedCommissionPlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CommissionPlanFactor = (*FlaggedCommissionPlanAdjuster)(nil)

func (f *FlaggedCommissionPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCommissionPlanAdjuster) Adjust(item *CommissionPlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NameCommissionPlanAdjuster struct {
	Factors map[string]float64
}

var _ CommissionPlanFactor = (*NameCommissionPlanAdjuster)(nil)

func (n *NameCommissionPlanAdjuster) Describe() string {
	return "by name"
}

func (n *NameCommissionPlanAdjuster) Adjust(item *CommissionPlan, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapCommissionPlanAdjuster struct {
	Cap float64
}

var _ CommissionPlanFactor = (*CapCommissionPlanAdjuster)(nil)

func (c *CapCommissionPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCommissionPlanAdjuster) Adjust(item *CommissionPlan, value float64) float64 {
	return min(value, c.Cap)
}

// CommissionPlanEngine runs the commission plan steps in order and keeps a trace of each.
type CommissionPlanEngine struct {
	Steps   []CommissionPlanFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionPlanEngine) Compute(item *CommissionPlan) float64 {
	current := item.NetTotal()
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

func (c *CommissionPlanEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionPlanEngine) EvaluateAll(items []*CommissionPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCommissionPlanEngine(flagsValue *flags.Registry) *CommissionPlanEngine {
	return &CommissionPlanEngine{
		Steps: []CommissionPlanFactor{
			&FlaggedCommissionPlanAdjuster{Flags: flagsValue, Flag: "commission-plan-legacy", Percent: -7.8},
			&NameCommissionPlanAdjuster{Factors: map[string]float64{"north": 1.23, "east": 1.28}},
			&CapCommissionPlanAdjuster{Cap: 43265.0},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 35254.6,
	}
}

// CommissionPlanView how screens and exports show a commission plan.
type CommissionPlanView struct {
	CodeText     string
	NameText     string
	VisibleText  string
	ReorderPoint string
	BasketSize   string
	MarginRate   string
	StatusLabel  string
}

func ToCommissionPlanView(item *CommissionPlan) *CommissionPlanView {
	return &CommissionPlanView{
		CodeText:     item.Code,
		NameText:     item.Name,
		VisibleText:  fmt.Sprintf("%v", item.Visible),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		BasketSize:   strconv.Itoa(item.BasketSize),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionPlanViews(items []*CommissionPlan) []*CommissionPlanView {
	views := []*CommissionPlanView{}
	for _, item := range items {
		views = append(views, ToCommissionPlanView(item))
	}
	return views
}

func SumCommissionPlanView(view *CommissionPlanView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedReorderPoint) + float64(parsedBasketSize) + parsedMarginRate, nil
}

// CommissionPlanReport totals of commission plans by name.
type CommissionPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CommissionPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CommissionPlanReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCommissionPlanReport(title string, items []*CommissionPlan, clockValue clock.Clock) *CommissionPlanReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &CommissionPlanReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CommissionPlanWorkflow moves commission plans through their life cycle and keeps a journal of what it did.
type CommissionPlanWorkflow struct {
	Store     CommissionPlanStore
	Validator *CommissionPlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CommissionPlanEngine
}

func (c *CommissionPlanWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CommissionPlanWorkflow) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission plan %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CommissionPlanStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (c *CommissionPlanWorkflow) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission plan %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CommissionPlanStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (c *CommissionPlanWorkflow) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("commission plan %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CommissionPlanWorkflow) Audit(cutoff int) int {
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

func NewCommissionPlanWorkflow(store CommissionPlanStore, clockValue clock.Clock, flagsValue *flags.Registry) *CommissionPlanWorkflow {
	return &CommissionPlanWorkflow{
		Store:     store,
		Validator: DefaultCommissionPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCommissionPlanEngine(flagsValue),
	}
}

func MergeCommissionPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeCommissionPlanCode puts a commission plan code in its canonical CP- form.
func NormalizeCommissionPlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CP-") {
		return clean
	}
	return fmt.Sprintf("CP-%v", strings.ReplaceAll(clean, " ", "-"))
}
