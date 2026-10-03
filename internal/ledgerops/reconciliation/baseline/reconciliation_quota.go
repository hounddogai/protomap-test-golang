package baseline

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

// ReconciliationQuotaStatus where a reconciliation quota is in its life cycle.
type ReconciliationQuotaStatus string

const (
	ReconciliationQuotaStatusProposed  ReconciliationQuotaStatus = "proposed"
	ReconciliationQuotaStatusApproved  ReconciliationQuotaStatus = "approved"
	ReconciliationQuotaStatusRejected  ReconciliationQuotaStatus = "rejected"
	ReconciliationQuotaStatusWithdrawn ReconciliationQuotaStatus = "withdrawn"
)

// ReconciliationQuota is a reconciliation quota. Its code is unique within a tenant.
type ReconciliationQuota struct {
	Code      string
	Name      string
	Priority  int
	Notes     string
	Brand     string
	Reviewer  string
	UpdatedAt int
	Ceiling   float64
	Status    ReconciliationQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationQuota) IsTerminal() bool {
	switch r.Status {
	case ReconciliationQuotaStatusWithdrawn:
		return true
	}
	return false
}

func (r *ReconciliationQuota) CanMoveTo(next ReconciliationQuotaStatus) bool {
	switch r.Status {
	case ReconciliationQuotaStatusProposed:
		switch next {
		case ReconciliationQuotaStatusApproved:
			return true
		}
		return false
	case ReconciliationQuotaStatusApproved:
		switch next {
		case ReconciliationQuotaStatusRejected, ReconciliationQuotaStatusWithdrawn:
			return true
		}
		return false
	case ReconciliationQuotaStatusRejected:
		switch next {
		case ReconciliationQuotaStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationQuota) MoveTo(next ReconciliationQuotaStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation quota %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *ReconciliationQuota) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Name)
}

func (r *ReconciliationQuota) ProjectedLoad() float64 {
	return math.Round(r.Ceiling*float64(r.Priority)*100) / 100
}

func (r *ReconciliationQuota) Copy() *ReconciliationQuota {
	return &ReconciliationQuota{
		Code:      r.Code,
		Name:      r.Name,
		Priority:  r.Priority,
		Notes:     r.Notes,
		Brand:     r.Brand,
		Reviewer:  r.Reviewer,
		UpdatedAt: r.UpdatedAt,
		Ceiling:   r.Ceiling,
		Status:    r.Status,
	}
}

func (r *ReconciliationQuota) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewReconciliationQuota starts a reconciliation quota in status proposed.
func NewReconciliationQuota(code string, name string) *ReconciliationQuota {
	return &ReconciliationQuota{
		Code:      code,
		Name:      name,
		Priority:  0,
		Notes:     "",
		Brand:     "",
		Reviewer:  "",
		UpdatedAt: 0,
		Ceiling:   0.0,
		Status:    ReconciliationQuotaStatusProposed,
	}
}

// ReconciliationQuotaRule is a rule a reconciliation quota must pass. Check returns its problems, or none.
type ReconciliationQuotaRule interface {
	Check(item *ReconciliationQuota) []string
}

type ReconciliationQuotaCodeLengthRule struct {
	MaxLength int
}

var _ ReconciliationQuotaRule = (*ReconciliationQuotaCodeLengthRule)(nil)

func (r *ReconciliationQuotaCodeLengthRule) Check(item *ReconciliationQuota) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationQuotaRequiredBrandRule struct {
	Message string
}

var _ ReconciliationQuotaRule = (*ReconciliationQuotaRequiredBrandRule)(nil)

func (r *ReconciliationQuotaRequiredBrandRule) Check(item *ReconciliationQuota) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationQuotaUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ ReconciliationQuotaRule = (*ReconciliationQuotaUpdatedAtRangeRule)(nil)

func (r *ReconciliationQuotaUpdatedAtRangeRule) Check(item *ReconciliationQuota) []string {
	value := item.UpdatedAt
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type ReconciliationQuotaNotesLengthRule struct {
	MaxLength int
}

var _ ReconciliationQuotaRule = (*ReconciliationQuotaNotesLengthRule)(nil)

func (r *ReconciliationQuotaNotesLengthRule) Check(item *ReconciliationQuota) []string {
	size := len(item.Notes)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// ReconciliationQuotaValidator runs every rule of a reconciliation quota.
type ReconciliationQuotaValidator struct {
	Rules []ReconciliationQuotaRule
}

func (r *ReconciliationQuotaValidator) Validate(item *ReconciliationQuota) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *ReconciliationQuotaValidator) RequireValid(item *ReconciliationQuota) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationQuotaValidator) ValidateAll(items []*ReconciliationQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationQuotaValidator() *ReconciliationQuotaValidator {
	return &ReconciliationQuotaValidator{
		Rules: []ReconciliationQuotaRule{
			&ReconciliationQuotaCodeLengthRule{MaxLength: 120},
			&ReconciliationQuotaRequiredBrandRule{Message: "reconciliation quota needs an entry"},
			&ReconciliationQuotaUpdatedAtRangeRule{Min: 1000, Max: 86400},
			&ReconciliationQuotaNotesLengthRule{MaxLength: 120},
		},
	}
}

// ReconciliationQuotaStore keeps reconciliation quotas by code.
type ReconciliationQuotaStore interface {
	Find(code string) (*ReconciliationQuota, bool)
	Save(item *ReconciliationQuota)
	Remove(code string) bool
	List() []*ReconciliationQuota
}

// MemoryReconciliationQuotaStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationQuotaStore struct {
	Items map[string]*ReconciliationQuota
	Order []string
}

var _ ReconciliationQuotaStore = (*MemoryReconciliationQuotaStore)(nil)

func (m *MemoryReconciliationQuotaStore) Find(code string) (*ReconciliationQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationQuotaStore) Save(item *ReconciliationQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationQuotaStore) Remove(code string) bool {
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

func (m *MemoryReconciliationQuotaStore) List() []*ReconciliationQuota {
	out := []*ReconciliationQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationQuotaStore() ReconciliationQuotaStore {
	return &MemoryReconciliationQuotaStore{Items: map[string]*ReconciliationQuota{}, Order: []string{}}
}

// CachedReconciliationQuotaStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationQuotaStore struct {
	Inner  ReconciliationQuotaStore
	Cache  *cache.TTLCache[*ReconciliationQuota]
	Hits   int
	Misses int
}

var _ ReconciliationQuotaStore = (*CachedReconciliationQuotaStore)(nil)

func (c *CachedReconciliationQuotaStore) Find(code string) (*ReconciliationQuota, bool) {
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

func (c *CachedReconciliationQuotaStore) Save(item *ReconciliationQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationQuotaStore) List() []*ReconciliationQuota {
	return c.Inner.List()
}

func NewCachedReconciliationQuotaStore(inner ReconciliationQuotaStore, ttl int, clockValue clock.Clock) ReconciliationQuotaStore {
	return &CachedReconciliationQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationQuota](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationQuotaQuery selects reconciliation quotas. Empty fields match all.
type ReconciliationQuotaQuery struct {
	Name        string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (r *ReconciliationQuotaQuery) Matches(item *ReconciliationQuota) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.Priority < r.MinPriority {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationQuotaQuery) Apply(items []*ReconciliationQuota) []*ReconciliationQuota {
	matched := collections.Filter(items, func(candidate *ReconciliationQuota) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationQuotas(store ReconciliationQuotaStore, query *ReconciliationQuotaQuery) []*ReconciliationQuota {
	return query.Apply(store.List())
}

// ReconciliationQuotaModifier is one step of the reconciliation quota calculation.
type ReconciliationQuotaModifier interface {
	Describe() string
	Adjust(item *ReconciliationQuota, value float64) float64
}

type RoundingReconciliationQuotaAdjuster struct {
	Step float64
}

var _ ReconciliationQuotaModifier = (*RoundingReconciliationQuotaAdjuster)(nil)

func (r *RoundingReconciliationQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingReconciliationQuotaAdjuster) Adjust(item *ReconciliationQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type NameReconciliationQuotaAdjuster struct {
	Factors map[string]float64
}

var _ ReconciliationQuotaModifier = (*NameReconciliationQuotaAdjuster)(nil)

func (n *NameReconciliationQuotaAdjuster) Describe() string {
	return "by name"
}

func (n *NameReconciliationQuotaAdjuster) Adjust(item *ReconciliationQuota, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredReconciliationQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ReconciliationQuotaModifier = (*TieredReconciliationQuotaAdjuster)(nil)

func (trqa *TieredReconciliationQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trqa.Bounds))
}

func (trqa *TieredReconciliationQuotaAdjuster) Adjust(item *ReconciliationQuota, value float64) float64 {
	for index := range len(trqa.Bounds) {
		if value <= trqa.Bounds[index] && index < len(trqa.Rates) {
			return value * trqa.Rates[index]
		}
	}
	return value
}

type ReconciliationQuotaPriorityOffsetAdjuster struct {
	Weight float64
}

var _ ReconciliationQuotaModifier = (*ReconciliationQuotaPriorityOffsetAdjuster)(nil)

func (r *ReconciliationQuotaPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", r.Weight)
}

func (r *ReconciliationQuotaPriorityOffsetAdjuster) Adjust(item *ReconciliationQuota, value float64) float64 {
	return value + float64(item.Priority)*r.Weight
}

// ReconciliationQuotaEngine runs the reconciliation quota steps in order and keeps a trace of each.
type ReconciliationQuotaEngine struct {
	Steps   []ReconciliationQuotaModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationQuotaEngine) Evaluate(item *ReconciliationQuota) float64 {
	current := item.ProjectedLoad()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *ReconciliationQuotaEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationQuotaEngine) EvaluateAll(items []*ReconciliationQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultReconciliationQuotaEngine() *ReconciliationQuotaEngine {
	return &ReconciliationQuotaEngine{
		Steps: []ReconciliationQuotaModifier{
			&RoundingReconciliationQuotaAdjuster{Step: 1.0},
			&NameReconciliationQuotaAdjuster{
				Factors: map[string]float64{"central": 1.29, "east": 1.01, "retail": 0.72},
			},
			&TieredReconciliationQuotaAdjuster{Bounds: []float64{7162.0, 9368.0}, Rates: []float64{1.1, 1.14}},
			&ReconciliationQuotaPriorityOffsetAdjuster{Weight: 0.25},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 13811.4,
	}
}

// ReconciliationQuotaReport totals of reconciliation quotas by name.
type ReconciliationQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *ReconciliationQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *ReconciliationQuotaReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildReconciliationQuotaReport(title string, items []*ReconciliationQuota, clockValue clock.Clock) *ReconciliationQuotaReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedLoad()
		counts[key] += 1
	}
	return &ReconciliationQuotaReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ReconciliationQuotaManager moves reconciliation quotas through their life cycle and keeps a journal of what
// it did.
type ReconciliationQuotaManager struct {
	Store     ReconciliationQuotaStore
	Validator *ReconciliationQuotaValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ReconciliationQuotaEngine
}

func (r *ReconciliationQuotaManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationQuotaManager) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation quota %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationQuotaStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *ReconciliationQuotaManager) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation quota %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationQuotaStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *ReconciliationQuotaManager) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("reconciliation quota %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *ReconciliationQuotaManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewReconciliationQuotaManager(store ReconciliationQuotaStore, clockValue clock.Clock) *ReconciliationQuotaManager {
	return &ReconciliationQuotaManager{
		Store:     store,
		Validator: DefaultReconciliationQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultReconciliationQuotaEngine(),
	}
}

func ReconciliationQuotaWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.84
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyReconciliationQuota names the band a reconciliation quota score falls in.
func ClassifyReconciliationQuota(score float64) string {
	if score < 43.9 {
		return "critical"
	}
	if score < 44.1 {
		return "elevated"
	}
	return "high"
}

// ProbeReconciliationQuota runs the default retry policy against a probe that succeeds late.
func ProbeReconciliationQuota() int {
	policy := retry.DefaultPolicy("reconciliation-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ReconciliationQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
