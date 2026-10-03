package claim

import (
	"fmt"
	"maps"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CashDrawerAdjustmentStatus where a cash drawer adjustment is in its life cycle.
type CashDrawerAdjustmentStatus string

const (
	CashDrawerAdjustmentStatusCreated   CashDrawerAdjustmentStatus = "created"
	CashDrawerAdjustmentStatusValidated CashDrawerAdjustmentStatus = "validated"
	CashDrawerAdjustmentStatusPublished CashDrawerAdjustmentStatus = "published"
	CashDrawerAdjustmentStatusRetired   CashDrawerAdjustmentStatus = "retired"
)

// CashDrawerAdjustment is the record of a cash drawer adjustment and its current status.
type CashDrawerAdjustment struct {
	Code            string
	Label           string
	Score           float64
	DurationMinutes int
	CreatedAt       int
	Minimum         float64
	Phone           string
	Revision        int
	Budget          float64
	Name            string
	Attributes      map[string]string
	Status          CashDrawerAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerAdjustment) IsTerminal() bool {
	switch c.Status {
	case CashDrawerAdjustmentStatusRetired:
		return true
	}
	return false
}

func (c *CashDrawerAdjustment) CanMoveTo(next CashDrawerAdjustmentStatus) bool {
	switch c.Status {
	case CashDrawerAdjustmentStatusCreated:
		return next == CashDrawerAdjustmentStatusPublished
	case CashDrawerAdjustmentStatusValidated:
		return next == CashDrawerAdjustmentStatusPublished || next == CashDrawerAdjustmentStatusRetired
	case CashDrawerAdjustmentStatusPublished:
		switch next {
		case CashDrawerAdjustmentStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CashDrawerAdjustment) MoveTo(next CashDrawerAdjustmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer adjustment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	c.Revision += 1
	return nil
}

func (c *CashDrawerAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "cash drawer adjustment", c.Code)
}

func (c *CashDrawerAdjustment) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CashDrawerAdjustment) WeightedTotal() float64 {
	return math.Round(float64(c.DurationMinutes)*float64(c.Revision)*100) / 100
}

func (c *CashDrawerAdjustment) Copy() *CashDrawerAdjustment {
	return &CashDrawerAdjustment{
		Code:            c.Code,
		Label:           c.Label,
		Score:           c.Score,
		DurationMinutes: c.DurationMinutes,
		CreatedAt:       c.CreatedAt,
		Minimum:         c.Minimum,
		Phone:           c.Phone,
		Revision:        c.Revision,
		Budget:          c.Budget,
		Name:            c.Name,
		Attributes:      c.Attributes,
		Status:          c.Status,
	}
}

func (c *CashDrawerAdjustment) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCashDrawerAdjustment starts a cash drawer adjustment in status created.
func NewCashDrawerAdjustment(code string, label string) *CashDrawerAdjustment {
	return &CashDrawerAdjustment{
		Code:            code,
		Label:           label,
		Score:           0.0,
		DurationMinutes: 0,
		CreatedAt:       0,
		Minimum:         0.0,
		Phone:           "",
		Revision:        0,
		Budget:          0.0,
		Name:            "",
		Attributes:      map[string]string{},
		Status:          CashDrawerAdjustmentStatusCreated,
	}
}

// CashDrawerAdjustmentRule is a rule a cash drawer adjustment must pass. Check returns its problems, or none.
type CashDrawerAdjustmentRule interface {
	Check(item *CashDrawerAdjustment) []string
}

type CashDrawerAdjustmentScoreRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerAdjustmentRule = (*CashDrawerAdjustmentScoreRangeRule)(nil)

func (c *CashDrawerAdjustmentScoreRangeRule) Check(item *CashDrawerAdjustment) []string {
	value := item.Score
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CashDrawerAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ CashDrawerAdjustmentRule = (*CashDrawerAdjustmentCodePrefixRule)(nil)

func (c *CashDrawerAdjustmentCodePrefixRule) Check(item *CashDrawerAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CashDrawerAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ CashDrawerAdjustmentRule = (*CashDrawerAdjustmentCodeLengthRule)(nil)

func (c *CashDrawerAdjustmentCodeLengthRule) Check(item *CashDrawerAdjustment) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CashDrawerAdjustmentValidator runs every rule of a cash drawer adjustment.
type CashDrawerAdjustmentValidator struct {
	Rules []CashDrawerAdjustmentRule
}

func (c *CashDrawerAdjustmentValidator) Validate(item *CashDrawerAdjustment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CashDrawerAdjustmentValidator) RequireValid(item *CashDrawerAdjustment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerAdjustmentValidator) ValidateAll(items []*CashDrawerAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerAdjustmentValidator() *CashDrawerAdjustmentValidator {
	return &CashDrawerAdjustmentValidator{
		Rules: []CashDrawerAdjustmentRule{
			&CashDrawerAdjustmentScoreRangeRule{Min: 9.0, Max: 4500.1},
			&CashDrawerAdjustmentCodePrefixRule{Prefix: "Q"},
			&CashDrawerAdjustmentCodeLengthRule{MaxLength: 86400},
		},
	}
}

// CashDrawerAdjustmentStore keeps cash drawer adjustments by code.
type CashDrawerAdjustmentStore interface {
	Find(code string) (*CashDrawerAdjustment, bool)
	Save(item *CashDrawerAdjustment)
	Remove(code string) bool
	List() []*CashDrawerAdjustment
}

// MemoryCashDrawerAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerAdjustmentStore struct {
	Items map[string]*CashDrawerAdjustment
	Order []string
}

var _ CashDrawerAdjustmentStore = (*MemoryCashDrawerAdjustmentStore)(nil)

func (m *MemoryCashDrawerAdjustmentStore) Find(code string) (*CashDrawerAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerAdjustmentStore) Save(item *CashDrawerAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerAdjustmentStore) List() []*CashDrawerAdjustment {
	out := []*CashDrawerAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerAdjustmentStore() CashDrawerAdjustmentStore {
	return &MemoryCashDrawerAdjustmentStore{Items: map[string]*CashDrawerAdjustment{}, Order: []string{}}
}

// CachedCashDrawerAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerAdjustmentStore struct {
	Inner  CashDrawerAdjustmentStore
	Cache  *cache.TTLCache[*CashDrawerAdjustment]
	Hits   int
	Misses int
}

var _ CashDrawerAdjustmentStore = (*CachedCashDrawerAdjustmentStore)(nil)

func (c *CachedCashDrawerAdjustmentStore) Find(code string) (*CashDrawerAdjustment, bool) {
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

func (c *CachedCashDrawerAdjustmentStore) Save(item *CashDrawerAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerAdjustmentStore) List() []*CashDrawerAdjustment {
	return c.Inner.List()
}

func NewCachedCashDrawerAdjustmentStore(inner CashDrawerAdjustmentStore, ttl int, clockValue clock.Clock) CashDrawerAdjustmentStore {
	return &CachedCashDrawerAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerAdjustment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerAdjustmentQuery selects cash drawer adjustments. Empty fields match all.
type CashDrawerAdjustmentQuery struct {
	Label       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (c *CashDrawerAdjustmentQuery) Matches(item *CashDrawerAdjustment) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Revision < c.MinRevision {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerAdjustmentQuery) Apply(items []*CashDrawerAdjustment) []*CashDrawerAdjustment {
	matched := collections.Filter(items, func(candidate *CashDrawerAdjustment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerAdjustments(store CashDrawerAdjustmentStore, query *CashDrawerAdjustmentQuery) []*CashDrawerAdjustment {
	return query.Apply(store.List())
}

// CashDrawerAdjustmentAdjuster is one step of the cash drawer adjustment calculation.
type CashDrawerAdjustmentAdjuster interface {
	Describe() string
	Adjust(item *CashDrawerAdjustment, value float64) float64
}

type TieredCashDrawerAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CashDrawerAdjustmentAdjuster = (*TieredCashDrawerAdjustmentAdjuster)(nil)

func (tcdaa *TieredCashDrawerAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcdaa.Bounds))
}

func (tcdaa *TieredCashDrawerAdjustmentAdjuster) Adjust(item *CashDrawerAdjustment, value float64) float64 {
	for index := range len(tcdaa.Bounds) {
		if value <= tcdaa.Bounds[index] && index < len(tcdaa.Rates) {
			return value * tcdaa.Rates[index]
		}
	}
	return value
}

type CashDrawerAdjustmentMinimumOffsetAdjuster struct {
	Weight float64
}

var _ CashDrawerAdjustmentAdjuster = (*CashDrawerAdjustmentMinimumOffsetAdjuster)(nil)

func (c *CashDrawerAdjustmentMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", c.Weight)
}

func (c *CashDrawerAdjustmentMinimumOffsetAdjuster) Adjust(item *CashDrawerAdjustment, value float64) float64 {
	return value + item.Minimum*c.Weight
}

type MinimumCashDrawerAdjustmentAdjuster struct {
	Minimum float64
}

var _ CashDrawerAdjustmentAdjuster = (*MinimumCashDrawerAdjustmentAdjuster)(nil)

func (m *MinimumCashDrawerAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCashDrawerAdjustmentAdjuster) Adjust(item *CashDrawerAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CashDrawerAdjustmentEngine runs the cash drawer adjustment steps in order and keeps a trace of each.
type CashDrawerAdjustmentEngine struct {
	Steps   []CashDrawerAdjustmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerAdjustmentEngine) Run(item *CashDrawerAdjustment) float64 {
	current := item.WeightedTotal()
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

func (c *CashDrawerAdjustmentEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerAdjustmentEngine) EvaluateAll(items []*CashDrawerAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCashDrawerAdjustmentEngine() *CashDrawerAdjustmentEngine {
	return &CashDrawerAdjustmentEngine{
		Steps: []CashDrawerAdjustmentAdjuster{
			&TieredCashDrawerAdjustmentAdjuster{Bounds: []float64{2336.0, 2994.0}, Rates: []float64{1.13, 0.93}},
			&CashDrawerAdjustmentMinimumOffsetAdjuster{Weight: 0.14},
			&MinimumCashDrawerAdjustmentAdjuster{Minimum: 44.9},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 46286.0,
	}
}

// CashDrawerAdjustmentReport totals of cash drawer adjustments by label.
type CashDrawerAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CashDrawerAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CashDrawerAdjustmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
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

func BuildCashDrawerAdjustmentReport(title string, items []*CashDrawerAdjustment, clockValue clock.Clock) *CashDrawerAdjustmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &CashDrawerAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CashDrawerAdjustmentWorkflow moves cash drawer adjustments through their life cycle and keeps a journal of
// what it did.
type CashDrawerAdjustmentWorkflow struct {
	Store     CashDrawerAdjustmentStore
	Validator *CashDrawerAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CashDrawerAdjustmentEngine
}

func (c *CashDrawerAdjustmentWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CashDrawerAdjustmentWorkflow) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer adjustment %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CashDrawerAdjustmentStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *CashDrawerAdjustmentWorkflow) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer adjustment %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CashDrawerAdjustmentStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *CashDrawerAdjustmentWorkflow) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cash drawer adjustment %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CashDrawerAdjustmentWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewCashDrawerAdjustmentWorkflow(store CashDrawerAdjustmentStore, clockValue clock.Clock) *CashDrawerAdjustmentWorkflow {
	return &CashDrawerAdjustmentWorkflow{
		Store:     store,
		Validator: DefaultCashDrawerAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCashDrawerAdjustmentEngine(),
	}
}

// NormalizeCashDrawerAdjustmentCode puts a cash drawer adjustment code in its canonical CDA- form.
func NormalizeCashDrawerAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CDA-") {
		return clean
	}
	return fmt.Sprintf("CDA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CashDrawerAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ProbeCashDrawerAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeCashDrawerAdjustment() int {
	policy := retry.DefaultPolicy("cash-drawer-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CashDrawerAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
