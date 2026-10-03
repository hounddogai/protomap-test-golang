package claim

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CommissionMetricStatus where a commission metric is in its life cycle.
type CommissionMetricStatus string

const (
	CommissionMetricStatusNew     CommissionMetricStatus = "new"
	CommissionMetricStatusQueued  CommissionMetricStatus = "queued"
	CommissionMetricStatusRunning CommissionMetricStatus = "running"
	CommissionMetricStatusDone    CommissionMetricStatus = "done"
	CommissionMetricStatusFailed  CommissionMetricStatus = "failed"
)

// CommissionMetric is the record of a commission metric and its current status.
type CommissionMetric struct {
	Code      string
	Name      string
	Margin    float64
	Summary   string
	StartsAt  int
	ShelfCode string
	Status    CommissionMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionMetric) IsTerminal() bool {
	switch c.Status {
	case CommissionMetricStatusFailed:
		return true
	}
	return false
}

func (c *CommissionMetric) CanMoveTo(next CommissionMetricStatus) bool {
	switch c.Status {
	case CommissionMetricStatusNew:
		switch next {
		case CommissionMetricStatusQueued, CommissionMetricStatusDone:
			return true
		}
		return false
	case CommissionMetricStatusQueued:
		switch next {
		case CommissionMetricStatusDone, CommissionMetricStatusFailed:
			return true
		}
		return false
	case CommissionMetricStatusRunning:
		switch next {
		case CommissionMetricStatusDone, CommissionMetricStatusFailed:
			return true
		}
		return false
	case CommissionMetricStatusDone:
		switch next {
		case CommissionMetricStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionMetric) MoveTo(next CommissionMetricStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission metric %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *CommissionMetric) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *CommissionMetric) AdjustedVolume() float64 {
	return math.Round(float64(c.StartsAt)*c.Margin*100) / 100
}

func (c *CommissionMetric) Copy() *CommissionMetric {
	return &CommissionMetric{
		Code:      c.Code,
		Name:      c.Name,
		Margin:    c.Margin,
		Summary:   c.Summary,
		StartsAt:  c.StartsAt,
		ShelfCode: c.ShelfCode,
		Status:    c.Status,
	}
}

func (c *CommissionMetric) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCommissionMetric starts a commission metric in status new.
func NewCommissionMetric(code string, name string) *CommissionMetric {
	return &CommissionMetric{
		Code:      code,
		Name:      name,
		Margin:    0.0,
		Summary:   "",
		StartsAt:  0,
		ShelfCode: "",
		Status:    CommissionMetricStatusNew,
	}
}

// CommissionMetricRule is a rule a commission metric must pass. Check returns its problems, or none.
type CommissionMetricRule interface {
	Check(item *CommissionMetric) []string
}

type CommissionMetricRequiredCodeRule struct {
	Message string
}

var _ CommissionMetricRule = (*CommissionMetricRequiredCodeRule)(nil)

func (c *CommissionMetricRequiredCodeRule) Check(item *CommissionMetric) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionMetricNameLengthRule struct {
	MaxLength int
}

var _ CommissionMetricRule = (*CommissionMetricNameLengthRule)(nil)

func (c *CommissionMetricNameLengthRule) Check(item *CommissionMetric) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionMetricStartsAtRangeRule struct {
	Min int
	Max int
}

var _ CommissionMetricRule = (*CommissionMetricStartsAtRangeRule)(nil)

func (c *CommissionMetricStartsAtRangeRule) Check(item *CommissionMetric) []string {
	value := item.StartsAt
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionMetricRequiredNameRule struct {
	Message string
}

var _ CommissionMetricRule = (*CommissionMetricRequiredNameRule)(nil)

func (c *CommissionMetricRequiredNameRule) Check(item *CommissionMetric) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionMetricShelfCodeLengthRule struct {
	MaxLength int
}

var _ CommissionMetricRule = (*CommissionMetricShelfCodeLengthRule)(nil)

func (c *CommissionMetricShelfCodeLengthRule) Check(item *CommissionMetric) []string {
	size := len(item.ShelfCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionMetricMarginRangeRule struct {
	Min float64
	Max float64
}

var _ CommissionMetricRule = (*CommissionMetricMarginRangeRule)(nil)

func (c *CommissionMetricMarginRangeRule) Check(item *CommissionMetric) []string {
	value := item.Margin
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, c.Max))
	}
	return problems
}

// CommissionMetricValidator runs every rule of a commission metric.
type CommissionMetricValidator struct {
	Rules []CommissionMetricRule
}

func (c *CommissionMetricValidator) Validate(item *CommissionMetric) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CommissionMetricValidator) RequireValid(item *CommissionMetric) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionMetricValidator) ValidateAll(items []*CommissionMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionMetricValidator() *CommissionMetricValidator {
	return &CommissionMetricValidator{
		Rules: []CommissionMetricRule{
			&CommissionMetricRequiredCodeRule{Message: "commission metric needs an entry"},
			&CommissionMetricNameLengthRule{MaxLength: 120},
			&CommissionMetricStartsAtRangeRule{Min: 32, Max: 1000},
			&CommissionMetricRequiredNameRule{Message: "commission metric needs a value"},
			&CommissionMetricShelfCodeLengthRule{MaxLength: 255},
			&CommissionMetricMarginRangeRule{Min: 2.3, Max: 2123.6},
		},
	}
}

// CommissionMetricStore keeps commission metrics by code.
type CommissionMetricStore interface {
	Find(code string) (*CommissionMetric, bool)
	Save(item *CommissionMetric)
	Remove(code string) bool
	List() []*CommissionMetric
}

// MemoryCommissionMetricStore keeps records in memory, in the order they were first saved.
type MemoryCommissionMetricStore struct {
	Items map[string]*CommissionMetric
	Order []string
}

var _ CommissionMetricStore = (*MemoryCommissionMetricStore)(nil)

func (m *MemoryCommissionMetricStore) Find(code string) (*CommissionMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionMetricStore) Save(item *CommissionMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionMetricStore) Remove(code string) bool {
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

func (m *MemoryCommissionMetricStore) List() []*CommissionMetric {
	out := []*CommissionMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionMetricStore() CommissionMetricStore {
	return &MemoryCommissionMetricStore{Items: map[string]*CommissionMetric{}, Order: []string{}}
}

// CachedCommissionMetricStore serves reads from a short-lived cache in front of another store.
type CachedCommissionMetricStore struct {
	Inner  CommissionMetricStore
	Cache  *cache.TTLCache[*CommissionMetric]
	Hits   int
	Misses int
}

var _ CommissionMetricStore = (*CachedCommissionMetricStore)(nil)

func (c *CachedCommissionMetricStore) Find(code string) (*CommissionMetric, bool) {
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

func (c *CachedCommissionMetricStore) Save(item *CommissionMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionMetricStore) List() []*CommissionMetric {
	return c.Inner.List()
}

func NewCachedCommissionMetricStore(inner CommissionMetricStore, ttl int, clockValue clock.Clock) CommissionMetricStore {
	return &CachedCommissionMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionMetric](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionMetricQuery selects commission metrics. Empty fields match all.
type CommissionMetricQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (c *CommissionMetricQuery) Matches(item *CommissionMetric) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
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

func (c *CommissionMetricQuery) Apply(items []*CommissionMetric) []*CommissionMetric {
	matched := collections.Filter(items, func(candidate *CommissionMetric) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionMetrics(store CommissionMetricStore, query *CommissionMetricQuery) []*CommissionMetric {
	return query.Apply(store.List())
}

// CommissionMetricStep is one step of the commission metric calculation.
type CommissionMetricStep interface {
	Describe() string
	Adjust(item *CommissionMetric, value float64) float64
}

type RoundingCommissionMetricAdjuster struct {
	Step float64
}

var _ CommissionMetricStep = (*RoundingCommissionMetricAdjuster)(nil)

func (r *RoundingCommissionMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCommissionMetricAdjuster) Adjust(item *CommissionMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumCommissionMetricAdjuster struct {
	Minimum float64
}

var _ CommissionMetricStep = (*MinimumCommissionMetricAdjuster)(nil)

func (m *MinimumCommissionMetricAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCommissionMetricAdjuster) Adjust(item *CommissionMetric, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CommissionMetricStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ CommissionMetricStep = (*CommissionMetricStartsAtOffsetAdjuster)(nil)

func (c *CommissionMetricStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", c.Weight)
}

func (c *CommissionMetricStartsAtOffsetAdjuster) Adjust(item *CommissionMetric, value float64) float64 {
	return value + float64(item.StartsAt)*c.Weight
}

type NameCommissionMetricAdjuster struct {
	Factors map[string]float64
}

var _ CommissionMetricStep = (*NameCommissionMetricAdjuster)(nil)

func (n *NameCommissionMetricAdjuster) Describe() string {
	return "by name"
}

func (n *NameCommissionMetricAdjuster) Adjust(item *CommissionMetric, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CommissionMetricEngine runs the commission metric steps in order and keeps a trace of each.
type CommissionMetricEngine struct {
	Steps   []CommissionMetricStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionMetricEngine) Evaluate(item *CommissionMetric) float64 {
	current := item.AdjustedVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CommissionMetricEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionMetricEngine) EvaluateAll(items []*CommissionMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCommissionMetricEngine() *CommissionMetricEngine {
	return &CommissionMetricEngine{
		Steps: []CommissionMetricStep{
			&RoundingCommissionMetricAdjuster{Step: 0.25},
			&MinimumCommissionMetricAdjuster{Minimum: 28.7},
			&CommissionMetricStartsAtOffsetAdjuster{Weight: 0.5},
			&NameCommissionMetricAdjuster{Factors: map[string]float64{"retail": 0.79}},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 94582.1,
	}
}

// CommissionMetricView how screens and exports show a commission metric.
type CommissionMetricView struct {
	Code        string
	NameText    string
	Margin      string
	SummaryText string
	StartsAt    string
	ShelfCode   string
	StatusLabel string
}

func ToCommissionMetricView(item *CommissionMetric) *CommissionMetricView {
	return &CommissionMetricView{
		Code:        text.Truncate(item.Code, 120),
		NameText:    item.Name,
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		SummaryText: item.Summary,
		StartsAt:    strconv.Itoa(item.StartsAt),
		ShelfCode:   item.ShelfCode,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionMetricViews(items []*CommissionMetric) []*CommissionMetricView {
	views := []*CommissionMetricView{}
	for _, item := range items {
		views = append(views, ToCommissionMetricView(item))
	}
	return views
}

func SumCommissionMetricView(view *CommissionMetricView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedMargin + float64(parsedStartsAt), nil
}

// CommissionMetricDesk moves commission metrics through their life cycle and keeps a journal of what it did.
type CommissionMetricDesk struct {
	Store     CommissionMetricStore
	Validator *CommissionMetricValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CommissionMetricEngine
}

func (c *CommissionMetricDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CommissionMetricDesk) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission metric %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CommissionMetricStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CommissionMetricDesk) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission metric %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CommissionMetricStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CommissionMetricDesk) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("commission metric %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CommissionMetricDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewCommissionMetricDesk(store CommissionMetricStore, clockValue clock.Clock) *CommissionMetricDesk {
	return &CommissionMetricDesk{
		Store:     store,
		Validator: DefaultCommissionMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCommissionMetricEngine(),
	}
}

// NormalizeCommissionMetricCode puts a commission metric code in its canonical CM- form.
func NormalizeCommissionMetricCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CM-") {
		return clean
	}
	return fmt.Sprintf("CM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CommissionMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func CommissionMetricWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.04
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
