// Package preferenceestimate holds the rolling preference estimate records of clienteling's preference work,
// and the rules, stores, and calculations around them.
package preferenceestimate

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

// RollingPreferenceEstimateStatus where a rolling preference estimate is in its life cycle.
type RollingPreferenceEstimateStatus string

const (
	RollingPreferenceEstimateStatusProposed  RollingPreferenceEstimateStatus = "proposed"
	RollingPreferenceEstimateStatusApproved  RollingPreferenceEstimateStatus = "approved"
	RollingPreferenceEstimateStatusRejected  RollingPreferenceEstimateStatus = "rejected"
	RollingPreferenceEstimateStatusWithdrawn RollingPreferenceEstimateStatus = "withdrawn"
)

// RollingPreferenceEstimate is the record of a rolling preference estimate and its current status.
type RollingPreferenceEstimate struct {
	Code      string
	Name      string
	BatchSize int
	Phone     string
	Brand     string
	Status    RollingPreferenceEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingPreferenceEstimate) IsTerminal() bool {
	switch r.Status {
	case RollingPreferenceEstimateStatusWithdrawn:
		return true
	}
	return false
}

func (r *RollingPreferenceEstimate) CanMoveTo(next RollingPreferenceEstimateStatus) bool {
	switch r.Status {
	case RollingPreferenceEstimateStatusProposed:
		switch next {
		case RollingPreferenceEstimateStatusApproved, RollingPreferenceEstimateStatusWithdrawn:
			return true
		}
		return false
	case RollingPreferenceEstimateStatusApproved:
		return next == RollingPreferenceEstimateStatusRejected || next == RollingPreferenceEstimateStatusWithdrawn
	case RollingPreferenceEstimateStatusRejected:
		switch next {
		case RollingPreferenceEstimateStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RollingPreferenceEstimate) MoveTo(next RollingPreferenceEstimateStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling preference estimate %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingPreferenceEstimate) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Name)
}

func (r *RollingPreferenceEstimate) MeasuredValue() float64 {
	return float64(r.BatchSize)
}

func (r *RollingPreferenceEstimate) Copy() *RollingPreferenceEstimate {
	return &RollingPreferenceEstimate{
		Code:      r.Code,
		Name:      r.Name,
		BatchSize: r.BatchSize,
		Phone:     r.Phone,
		Brand:     r.Brand,
		Status:    r.Status,
	}
}

func (r *RollingPreferenceEstimate) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRollingPreferenceEstimate starts a rolling preference estimate in status proposed.
func NewRollingPreferenceEstimate(code string, name string) *RollingPreferenceEstimate {
	return &RollingPreferenceEstimate{
		Code:      code,
		Name:      name,
		BatchSize: 0,
		Phone:     "",
		Brand:     "",
		Status:    RollingPreferenceEstimateStatusProposed,
	}
}

// RollingPreferenceEstimateRule is a rule a rolling preference estimate must pass. Check returns its
// problems, or none.
type RollingPreferenceEstimateRule interface {
	Check(item *RollingPreferenceEstimate) []string
}

type RollingPreferenceEstimateRequiredCodeRule struct {
	Message string
}

var _ RollingPreferenceEstimateRule = (*RollingPreferenceEstimateRequiredCodeRule)(nil)

func (r *RollingPreferenceEstimateRequiredCodeRule) Check(item *RollingPreferenceEstimate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingPreferenceEstimateAllowedNameRule struct {
	Allowed []string
}

var _ RollingPreferenceEstimateRule = (*RollingPreferenceEstimateAllowedNameRule)(nil)

func (r *RollingPreferenceEstimateAllowedNameRule) Check(item *RollingPreferenceEstimate) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is stale", item.Name)}
	}
	return []string{}
}

type RollingPreferenceEstimateRequiredBrandRule struct {
	Message string
}

var _ RollingPreferenceEstimateRule = (*RollingPreferenceEstimateRequiredBrandRule)(nil)

func (r *RollingPreferenceEstimateRequiredBrandRule) Check(item *RollingPreferenceEstimate) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingPreferenceEstimateRequiredPhoneRule struct {
	Message string
}

var _ RollingPreferenceEstimateRule = (*RollingPreferenceEstimateRequiredPhoneRule)(nil)

func (r *RollingPreferenceEstimateRequiredPhoneRule) Check(item *RollingPreferenceEstimate) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingPreferenceEstimateBrandLengthRule struct {
	MaxLength int
}

var _ RollingPreferenceEstimateRule = (*RollingPreferenceEstimateBrandLengthRule)(nil)

func (r *RollingPreferenceEstimateBrandLengthRule) Check(item *RollingPreferenceEstimate) []string {
	size := len(item.Brand)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RollingPreferenceEstimateValidator runs every rule of a rolling preference estimate.
type RollingPreferenceEstimateValidator struct {
	Rules []RollingPreferenceEstimateRule
}

func (r *RollingPreferenceEstimateValidator) Validate(item *RollingPreferenceEstimate) []string {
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

func (r *RollingPreferenceEstimateValidator) RequireValid(item *RollingPreferenceEstimate) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingPreferenceEstimateValidator) ValidateAll(items []*RollingPreferenceEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingPreferenceEstimateValidator() *RollingPreferenceEstimateValidator {
	return &RollingPreferenceEstimateValidator{
		Rules: []RollingPreferenceEstimateRule{
			&RollingPreferenceEstimateRequiredCodeRule{Message: "rolling preference estimate needs this field"},
			&RollingPreferenceEstimateAllowedNameRule{Allowed: []string{"fallback"}},
			&RollingPreferenceEstimateRequiredBrandRule{Message: "rolling preference estimate needs this field"},
			&RollingPreferenceEstimateRequiredPhoneRule{Message: "rolling preference estimate needs this field"},
			&RollingPreferenceEstimateBrandLengthRule{MaxLength: 255},
		},
	}
}

// RollingPreferenceEstimateStore keeps rolling preference estimates by code.
type RollingPreferenceEstimateStore interface {
	Find(code string) (*RollingPreferenceEstimate, bool)
	Save(item *RollingPreferenceEstimate)
	Remove(code string) bool
	List() []*RollingPreferenceEstimate
}

// MemoryRollingPreferenceEstimateStore keeps records in memory, in the order they were first saved.
type MemoryRollingPreferenceEstimateStore struct {
	Items map[string]*RollingPreferenceEstimate
	Order []string
}

var _ RollingPreferenceEstimateStore = (*MemoryRollingPreferenceEstimateStore)(nil)

func (m *MemoryRollingPreferenceEstimateStore) Find(code string) (*RollingPreferenceEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingPreferenceEstimateStore) Save(item *RollingPreferenceEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingPreferenceEstimateStore) Remove(code string) bool {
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

func (m *MemoryRollingPreferenceEstimateStore) List() []*RollingPreferenceEstimate {
	out := []*RollingPreferenceEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingPreferenceEstimateStore() RollingPreferenceEstimateStore {
	return &MemoryRollingPreferenceEstimateStore{
		Items: map[string]*RollingPreferenceEstimate{},
		Order: []string{},
	}
}

// CachedRollingPreferenceEstimateStore serves reads from a short-lived cache in front of another store.
type CachedRollingPreferenceEstimateStore struct {
	Inner  RollingPreferenceEstimateStore
	Cache  *cache.TTLCache[*RollingPreferenceEstimate]
	Hits   int
	Misses int
}

var _ RollingPreferenceEstimateStore = (*CachedRollingPreferenceEstimateStore)(nil)

func (c *CachedRollingPreferenceEstimateStore) Find(code string) (*RollingPreferenceEstimate, bool) {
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

func (c *CachedRollingPreferenceEstimateStore) Save(item *RollingPreferenceEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingPreferenceEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingPreferenceEstimateStore) List() []*RollingPreferenceEstimate {
	return c.Inner.List()
}

func NewCachedRollingPreferenceEstimateStore(inner RollingPreferenceEstimateStore, ttl int, clockValue clock.Clock) RollingPreferenceEstimateStore {
	return &CachedRollingPreferenceEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingPreferenceEstimate](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingPreferenceEstimateQuery selects rolling preference estimates. Empty fields match all.
type RollingPreferenceEstimateQuery struct {
	Name         string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (r *RollingPreferenceEstimateQuery) Matches(item *RollingPreferenceEstimate) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.BatchSize < r.MinBatchSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingPreferenceEstimateQuery) Apply(items []*RollingPreferenceEstimate) []*RollingPreferenceEstimate {
	matched := collections.Filter(items, func(candidate *RollingPreferenceEstimate) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingPreferenceEstimates(store RollingPreferenceEstimateStore, query *RollingPreferenceEstimateQuery) []*RollingPreferenceEstimate {
	return query.Apply(store.List())
}

// RollingPreferenceEstimateReport totals of rolling preference estimates by name.
type RollingPreferenceEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingPreferenceEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingPreferenceEstimateReport) Render() string {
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

func BuildRollingPreferenceEstimateReport(title string, items []*RollingPreferenceEstimate, clockValue clock.Clock) *RollingPreferenceEstimateReport {
	groups := collections.GroupBy(items, func(entry *RollingPreferenceEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RollingPreferenceEstimate) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &RollingPreferenceEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RollingPreferenceEstimateDesk moves rolling preference estimates through their life cycle and keeps a
// journal of what it did.
type RollingPreferenceEstimateDesk struct {
	Store     RollingPreferenceEstimateStore
	Validator *RollingPreferenceEstimateValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RollingPreferenceEstimateDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingPreferenceEstimateDesk) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling preference estimate %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingPreferenceEstimateStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *RollingPreferenceEstimateDesk) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling preference estimate %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingPreferenceEstimateStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *RollingPreferenceEstimateDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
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

func NewRollingPreferenceEstimateDesk(store RollingPreferenceEstimateStore, clockValue clock.Clock) *RollingPreferenceEstimateDesk {
	return &RollingPreferenceEstimateDesk{
		Store:     store,
		Validator: DefaultRollingPreferenceEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// RollingPreferenceEstimateBudgetFit counts how many amounts fit in a budget of 43411.0, in order.
func RollingPreferenceEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 43411.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RollingPreferenceEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeRollingPreferenceEstimateCode puts a rolling preference estimate code in its canonical RPE- form.
func NormalizeRollingPreferenceEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RPE-") {
		return clean
	}
	return fmt.Sprintf("RPE-%v", strings.ReplaceAll(clean, " ", "-"))
}
