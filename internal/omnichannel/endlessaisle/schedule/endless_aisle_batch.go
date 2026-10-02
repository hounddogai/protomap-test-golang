package schedule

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

// EndlessAisleBatchStatus where a endless aisle batch is in its life cycle.
type EndlessAisleBatchStatus string

const (
	EndlessAisleBatchStatusRequested EndlessAisleBatchStatus = "requested"
	EndlessAisleBatchStatusGranted   EndlessAisleBatchStatus = "granted"
	EndlessAisleBatchStatusRevoked   EndlessAisleBatchStatus = "revoked"
	EndlessAisleBatchStatusExpired   EndlessAisleBatchStatus = "expired"
)

// EndlessAisleBatch is a endless aisle batch. Its code is unique within a tenant.
type EndlessAisleBatch struct {
	Code         string
	Title        string
	ReorderPoint int
	CreatedAt    int
	WindowDays   int
	Status       EndlessAisleBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleBatch) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleBatchStatusExpired:
		return true
	}
	return false
}

func (e *EndlessAisleBatch) CanMoveTo(next EndlessAisleBatchStatus) bool {
	switch e.Status {
	case EndlessAisleBatchStatusRequested:
		return next == EndlessAisleBatchStatusGranted
	case EndlessAisleBatchStatusGranted:
		return next == EndlessAisleBatchStatusRevoked || next == EndlessAisleBatchStatusExpired
	case EndlessAisleBatchStatusRevoked:
		switch next {
		case EndlessAisleBatchStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleBatch) MoveTo(next EndlessAisleBatchStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle batch %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.CreatedAt = int(time.Now().Unix())
	return nil
}

func (e *EndlessAisleBatch) Label() string {
	return fmt.Sprintf("%v (%v)", e.Code, e.Title)
}

func (e *EndlessAisleBatch) NetLoad() float64 {
	return math.Round((float64(e.CreatedAt)-float64(e.WindowDays))*100) / 100
}

func (e *EndlessAisleBatch) Copy() *EndlessAisleBatch {
	return &EndlessAisleBatch{
		Code:         e.Code,
		Title:        e.Title,
		ReorderPoint: e.ReorderPoint,
		CreatedAt:    e.CreatedAt,
		WindowDays:   e.WindowDays,
		Status:       e.Status,
	}
}

func (e *EndlessAisleBatch) GroupKey() string {
	return text.Normalize(e.Title)
}

// NewEndlessAisleBatch starts a endless aisle batch in status requested.
func NewEndlessAisleBatch(code string, title string) *EndlessAisleBatch {
	return &EndlessAisleBatch{
		Code:         code,
		Title:        title,
		ReorderPoint: 0,
		CreatedAt:    0,
		WindowDays:   0,
		Status:       EndlessAisleBatchStatusRequested,
	}
}

// EndlessAisleBatchRule is a rule a endless aisle batch must pass. Check returns its problems, or none.
type EndlessAisleBatchRule interface {
	Check(item *EndlessAisleBatch) []string
}

type EndlessAisleBatchCodePrefixRule struct {
	Prefix string
}

var _ EndlessAisleBatchRule = (*EndlessAisleBatchCodePrefixRule)(nil)

func (e *EndlessAisleBatchCodePrefixRule) Check(item *EndlessAisleBatch) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

type EndlessAisleBatchCodeLengthRule struct {
	MaxLength int
}

var _ EndlessAisleBatchRule = (*EndlessAisleBatchCodeLengthRule)(nil)

func (e *EndlessAisleBatchCodeLengthRule) Check(item *EndlessAisleBatch) []string {
	size := len(item.Code)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleBatchWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleBatchRule = (*EndlessAisleBatchWindowDaysRangeRule)(nil)

func (e *EndlessAisleBatchWindowDaysRangeRule) Check(item *EndlessAisleBatch) []string {
	value := item.WindowDays
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

// EndlessAisleBatchValidator runs every rule of a endless aisle batch.
type EndlessAisleBatchValidator struct {
	Rules []EndlessAisleBatchRule
}

func (e *EndlessAisleBatchValidator) Validate(item *EndlessAisleBatch) []string {
	problems := []string{}
	for _, rule := range e.Rules {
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

func (e *EndlessAisleBatchValidator) RequireValid(item *EndlessAisleBatch) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleBatchValidator) ValidateAll(items []*EndlessAisleBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleBatchValidator() *EndlessAisleBatchValidator {
	return &EndlessAisleBatchValidator{
		Rules: []EndlessAisleBatchRule{
			&EndlessAisleBatchCodePrefixRule{Prefix: "OPS"},
			&EndlessAisleBatchCodeLengthRule{MaxLength: 1000},
			&EndlessAisleBatchWindowDaysRangeRule{Min: 80, Max: 120},
		},
	}
}

// EndlessAisleBatchStore keeps endless aisle batches by code.
type EndlessAisleBatchStore interface {
	Find(code string) (*EndlessAisleBatch, bool)
	Save(item *EndlessAisleBatch)
	Remove(code string) bool
	List() []*EndlessAisleBatch
}

// MemoryEndlessAisleBatchStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleBatchStore struct {
	Items map[string]*EndlessAisleBatch
	Order []string
}

var _ EndlessAisleBatchStore = (*MemoryEndlessAisleBatchStore)(nil)

func (m *MemoryEndlessAisleBatchStore) Find(code string) (*EndlessAisleBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleBatchStore) Save(item *EndlessAisleBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleBatchStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleBatchStore) List() []*EndlessAisleBatch {
	out := []*EndlessAisleBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleBatchStore() EndlessAisleBatchStore {
	return &MemoryEndlessAisleBatchStore{Items: map[string]*EndlessAisleBatch{}, Order: []string{}}
}

// CachedEndlessAisleBatchStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleBatchStore struct {
	Inner  EndlessAisleBatchStore
	Cache  *cache.TTLCache[*EndlessAisleBatch]
	Hits   int
	Misses int
}

var _ EndlessAisleBatchStore = (*CachedEndlessAisleBatchStore)(nil)

func (c *CachedEndlessAisleBatchStore) Find(code string) (*EndlessAisleBatch, bool) {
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

func (c *CachedEndlessAisleBatchStore) Save(item *EndlessAisleBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleBatchStore) List() []*EndlessAisleBatch {
	return c.Inner.List()
}

func NewCachedEndlessAisleBatchStore(inner EndlessAisleBatchStore, ttl int, clockValue clock.Clock) EndlessAisleBatchStore {
	return &CachedEndlessAisleBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleBatch](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleBatchQuery selects endless aisle batches. Empty fields match all.
type EndlessAisleBatchQuery struct {
	Title           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (e *EndlessAisleBatchQuery) Matches(item *EndlessAisleBatch) bool {
	if e.Title != "" && text.Normalize(item.Title) != text.Normalize(e.Title) {
		return false
	}
	if item.ReorderPoint < e.MinReorderPoint {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleBatchQuery) Apply(items []*EndlessAisleBatch) []*EndlessAisleBatch {
	matched := collections.Filter(items, func(candidate *EndlessAisleBatch) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleBatches(store EndlessAisleBatchStore, query *EndlessAisleBatchQuery) []*EndlessAisleBatch {
	return query.Apply(store.List())
}

// EndlessAisleBatchAdjuster is one step of the endless aisle batch calculation.
type EndlessAisleBatchAdjuster interface {
	Describe() string
	Adjust(item *EndlessAisleBatch, value float64) float64
}

type TieredEndlessAisleBatchAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ EndlessAisleBatchAdjuster = (*TieredEndlessAisleBatchAdjuster)(nil)

func (teaba *TieredEndlessAisleBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(teaba.Bounds))
}

func (teaba *TieredEndlessAisleBatchAdjuster) Adjust(item *EndlessAisleBatch, value float64) float64 {
	for index := range len(teaba.Bounds) {
		if value <= teaba.Bounds[index] && index < len(teaba.Rates) {
			return value * teaba.Rates[index]
		}
	}
	return value
}

type MinimumEndlessAisleBatchAdjuster struct {
	Minimum float64
}

var _ EndlessAisleBatchAdjuster = (*MinimumEndlessAisleBatchAdjuster)(nil)

func (m *MinimumEndlessAisleBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumEndlessAisleBatchAdjuster) Adjust(item *EndlessAisleBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentEndlessAisleBatchAdjuster struct {
	Percent float64
}

var _ EndlessAisleBatchAdjuster = (*PercentEndlessAisleBatchAdjuster)(nil)

func (p *PercentEndlessAisleBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentEndlessAisleBatchAdjuster) Adjust(item *EndlessAisleBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingEndlessAisleBatchAdjuster struct {
	Step float64
}

var _ EndlessAisleBatchAdjuster = (*RoundingEndlessAisleBatchAdjuster)(nil)

func (r *RoundingEndlessAisleBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAisleBatchAdjuster) Adjust(item *EndlessAisleBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type EndlessAisleBatchReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ EndlessAisleBatchAdjuster = (*EndlessAisleBatchReorderPointOffsetAdjuster)(nil)

func (e *EndlessAisleBatchReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", e.Weight)
}

func (e *EndlessAisleBatchReorderPointOffsetAdjuster) Adjust(item *EndlessAisleBatch, value float64) float64 {
	return value + float64(item.ReorderPoint)*e.Weight
}

// EndlessAisleBatchEngine runs the endless aisle batch steps in order and keeps a trace of each.
type EndlessAisleBatchEngine struct {
	Steps   []EndlessAisleBatchAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleBatchEngine) Evaluate(item *EndlessAisleBatch) float64 {
	current := item.NetLoad()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *EndlessAisleBatchEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleBatchEngine) EvaluateAll(items []*EndlessAisleBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Evaluate(item)
	}
	return results
}

func DefaultEndlessAisleBatchEngine() *EndlessAisleBatchEngine {
	return &EndlessAisleBatchEngine{
		Steps: []EndlessAisleBatchAdjuster{
			&TieredEndlessAisleBatchAdjuster{Bounds: []float64{6988.0, 8804.0}, Rates: []float64{1.09, 1.13}},
			&MinimumEndlessAisleBatchAdjuster{Minimum: 17.8},
			&PercentEndlessAisleBatchAdjuster{Percent: -21.5},
			&RoundingEndlessAisleBatchAdjuster{Step: 5.0},
			&EndlessAisleBatchReorderPointOffsetAdjuster{Weight: 1.99},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 22245.0,
	}
}

// EndlessAisleBatchView how screens and exports show a endless aisle batch.
type EndlessAisleBatchView struct {
	Code         string
	Title        string
	ReorderPoint string
	CreatedAt    string
	WindowDays   string
	StatusLabel  string
}

func ToEndlessAisleBatchView(item *EndlessAisleBatch) *EndlessAisleBatchView {
	return &EndlessAisleBatchView{
		Code:         item.Code,
		Title:        text.Truncate(item.Title, 120),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		WindowDays:   strconv.Itoa(item.WindowDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleBatchViews(items []*EndlessAisleBatch) []*EndlessAisleBatchView {
	views := []*EndlessAisleBatchView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleBatchView(item))
	}
	return views
}

func SumEndlessAisleBatchView(view *EndlessAisleBatchView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedReorderPoint) + float64(parsedCreatedAt) + float64(parsedWindowDays), nil
}

func EndlessAisleBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func EndlessAisleBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
