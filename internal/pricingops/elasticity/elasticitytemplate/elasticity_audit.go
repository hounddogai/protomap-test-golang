package elasticitytemplate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityAuditStatus where a elasticity audit is in its life cycle.
type ElasticityAuditStatus string

const (
	ElasticityAuditStatusNew     ElasticityAuditStatus = "new"
	ElasticityAuditStatusQueued  ElasticityAuditStatus = "queued"
	ElasticityAuditStatusRunning ElasticityAuditStatus = "running"
	ElasticityAuditStatusDone    ElasticityAuditStatus = "done"
	ElasticityAuditStatusFailed  ElasticityAuditStatus = "failed"
)

// ElasticityAudit is the record of a elasticity audit and its current status.
type ElasticityAudit struct {
	Code        string
	Name        string
	FloorValue  float64
	Pinned      bool
	TaxCode     string
	Unit        string
	Description string
	Status      ElasticityAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityAudit) IsTerminal() bool {
	switch e.Status {
	case ElasticityAuditStatusFailed:
		return true
	}
	return false
}

func (e *ElasticityAudit) CanMoveTo(next ElasticityAuditStatus) bool {
	switch e.Status {
	case ElasticityAuditStatusNew:
		switch next {
		case ElasticityAuditStatusQueued, ElasticityAuditStatusDone:
			return true
		}
		return false
	case ElasticityAuditStatusQueued:
		return next == ElasticityAuditStatusRunning || next == ElasticityAuditStatusFailed
	case ElasticityAuditStatusRunning:
		return next == ElasticityAuditStatusDone
	case ElasticityAuditStatusDone:
		return next == ElasticityAuditStatusFailed
	}
	return false
}

func (e *ElasticityAudit) MoveTo(next ElasticityAuditStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity audit %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticityAudit) Label() string {
	return fmt.Sprintf("%v: %v", e.Code, e.Name)
}

func (e *ElasticityAudit) MeasuredValue() float64 {
	return e.FloorValue
}

func (e *ElasticityAudit) Copy() *ElasticityAudit {
	return &ElasticityAudit{
		Code:        e.Code,
		Name:        e.Name,
		FloorValue:  e.FloorValue,
		Pinned:      e.Pinned,
		TaxCode:     e.TaxCode,
		Unit:        e.Unit,
		Description: e.Description,
		Status:      e.Status,
	}
}

func (e *ElasticityAudit) GroupKey() string {
	return text.Normalize(e.Unit)
}

// NewElasticityAudit starts a elasticity audit in status new.
func NewElasticityAudit(code string, name string) *ElasticityAudit {
	return &ElasticityAudit{
		Code:        code,
		Name:        name,
		FloorValue:  0.0,
		Pinned:      false,
		TaxCode:     "",
		Unit:        "",
		Description: "",
		Status:      ElasticityAuditStatusNew,
	}
}

// ElasticityAuditRule is a rule a elasticity audit must pass. Check returns its problems, or none.
type ElasticityAuditRule interface {
	Check(item *ElasticityAudit) []string
}

type ElasticityAuditRequiredCodeRule struct {
	Message string
}

var _ ElasticityAuditRule = (*ElasticityAuditRequiredCodeRule)(nil)

func (e *ElasticityAuditRequiredCodeRule) Check(item *ElasticityAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityAuditPinnedGuardRule struct {
	Limit float64
}

var _ ElasticityAuditRule = (*ElasticityAuditPinnedGuardRule)(nil)

func (e *ElasticityAuditPinnedGuardRule) Check(item *ElasticityAudit) []string {
	if item.Pinned && item.FloorValue > e.Limit {
		return []string{fmt.Sprintf("floor value %v exceeds %v while pinned", item.FloorValue, e.Limit)}
	}
	return []string{}
}

type ElasticityAuditFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ ElasticityAuditRule = (*ElasticityAuditFloorValueRangeRule)(nil)

func (e *ElasticityAuditFloorValueRangeRule) Check(item *ElasticityAudit) []string {
	value := item.FloorValue
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type ElasticityAuditRequiredUnitRule struct {
	Message string
}

var _ ElasticityAuditRule = (*ElasticityAuditRequiredUnitRule)(nil)

func (e *ElasticityAuditRequiredUnitRule) Check(item *ElasticityAudit) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{e.Message}
	}
	return []string{}
}

// ElasticityAuditValidator runs every rule of a elasticity audit.
type ElasticityAuditValidator struct {
	Rules []ElasticityAuditRule
}

func (e *ElasticityAuditValidator) Validate(item *ElasticityAudit) []string {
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

func (e *ElasticityAuditValidator) RequireValid(item *ElasticityAudit) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityAuditValidator) ValidateAll(items []*ElasticityAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityAuditValidator() *ElasticityAuditValidator {
	return &ElasticityAuditValidator{
		Rules: []ElasticityAuditRule{
			&ElasticityAuditRequiredCodeRule{Message: "elasticity audit needs an entry"},
			&ElasticityAuditPinnedGuardRule{Limit: 3.9},
			&ElasticityAuditFloorValueRangeRule{Min: 4.5, Max: 909.5},
			&ElasticityAuditRequiredUnitRule{Message: "elasticity audit needs a value"},
		},
	}
}

// ElasticityAuditStore keeps elasticity audits by code.
type ElasticityAuditStore interface {
	Find(code string) (*ElasticityAudit, bool)
	Save(item *ElasticityAudit)
	Remove(code string) bool
	List() []*ElasticityAudit
}

// MemoryElasticityAuditStore keeps records in memory, in the order they were first saved.
type MemoryElasticityAuditStore struct {
	Items map[string]*ElasticityAudit
	Order []string
}

var _ ElasticityAuditStore = (*MemoryElasticityAuditStore)(nil)

func (m *MemoryElasticityAuditStore) Find(code string) (*ElasticityAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityAuditStore) Save(item *ElasticityAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityAuditStore) Remove(code string) bool {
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

func (m *MemoryElasticityAuditStore) List() []*ElasticityAudit {
	out := []*ElasticityAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityAuditStore() ElasticityAuditStore {
	return &MemoryElasticityAuditStore{Items: map[string]*ElasticityAudit{}, Order: []string{}}
}

// CachedElasticityAuditStore serves reads from a short-lived cache in front of another store.
type CachedElasticityAuditStore struct {
	Inner  ElasticityAuditStore
	Cache  *cache.TTLCache[*ElasticityAudit]
	Hits   int
	Misses int
}

var _ ElasticityAuditStore = (*CachedElasticityAuditStore)(nil)

func (c *CachedElasticityAuditStore) Find(code string) (*ElasticityAudit, bool) {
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

func (c *CachedElasticityAuditStore) Save(item *ElasticityAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityAuditStore) List() []*ElasticityAudit {
	return c.Inner.List()
}

func NewCachedElasticityAuditStore(inner ElasticityAuditStore, ttl int, clockValue clock.Clock) ElasticityAuditStore {
	return &CachedElasticityAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityAudit](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityAuditQuery selects elasticity audits. Empty fields match all.
type ElasticityAuditQuery struct {
	Unit          string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (e *ElasticityAuditQuery) Matches(item *ElasticityAudit) bool {
	if e.Unit != "" && text.Normalize(item.Unit) != text.Normalize(e.Unit) {
		return false
	}
	if item.FloorValue < e.MinFloorValue {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityAuditQuery) Apply(items []*ElasticityAudit) []*ElasticityAudit {
	matched := collections.Filter(items, func(candidate *ElasticityAudit) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityAudits(store ElasticityAuditStore, query *ElasticityAuditQuery) []*ElasticityAudit {
	return query.Apply(store.List())
}

// ElasticityAuditFactor is one step of the elasticity audit calculation.
type ElasticityAuditFactor interface {
	Describe() string
	Adjust(item *ElasticityAudit, value float64) float64
}

type MinimumElasticityAuditAdjuster struct {
	Minimum float64
}

var _ ElasticityAuditFactor = (*MinimumElasticityAuditAdjuster)(nil)

func (m *MinimumElasticityAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumElasticityAuditAdjuster) Adjust(item *ElasticityAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ElasticityAuditFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ ElasticityAuditFactor = (*ElasticityAuditFloorValueOffsetAdjuster)(nil)

func (e *ElasticityAuditFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", e.Weight)
}

func (e *ElasticityAuditFloorValueOffsetAdjuster) Adjust(item *ElasticityAudit, value float64) float64 {
	return value + item.FloorValue*e.Weight
}

type RoundingElasticityAuditAdjuster struct {
	Step float64
}

var _ ElasticityAuditFactor = (*RoundingElasticityAuditAdjuster)(nil)

func (r *RoundingElasticityAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingElasticityAuditAdjuster) Adjust(item *ElasticityAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapElasticityAuditAdjuster struct {
	Cap float64
}

var _ ElasticityAuditFactor = (*CapElasticityAuditAdjuster)(nil)

func (c *CapElasticityAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapElasticityAuditAdjuster) Adjust(item *ElasticityAudit, value float64) float64 {
	return min(value, c.Cap)
}

// ElasticityAuditEngine runs the elasticity audit steps in order and keeps a trace of each.
type ElasticityAuditEngine struct {
	Steps   []ElasticityAuditFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityAuditEngine) Price(item *ElasticityAudit) float64 {
	current := item.MeasuredValue()
	e.Trace = []string{}
	for _, step := range e.Steps {
		next := step.Adjust(item, current)
		e.Trace = append(e.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, e.Floor, e.Ceiling)
}

func (e *ElasticityAuditEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityAuditEngine) EvaluateAll(items []*ElasticityAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Price(item)
	}
	return results
}

func DefaultElasticityAuditEngine() *ElasticityAuditEngine {
	return &ElasticityAuditEngine{
		Steps: []ElasticityAuditFactor{
			&MinimumElasticityAuditAdjuster{Minimum: 39.6},
			&ElasticityAuditFloorValueOffsetAdjuster{Weight: 0.38},
			&RoundingElasticityAuditAdjuster{Step: 1.0},
			&CapElasticityAuditAdjuster{Cap: 28325.0},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 48056.2,
	}
}

// ElasticityAuditReport totals of elasticity audits by unit.
type ElasticityAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *ElasticityAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *ElasticityAuditReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildElasticityAuditReport(title string, items []*ElasticityAudit, clockValue clock.Clock) *ElasticityAuditReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ElasticityAuditReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ElasticityAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func ElasticityAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
