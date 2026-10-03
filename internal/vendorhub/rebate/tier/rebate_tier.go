// Package tier holds the rebate tier records of vendorhub's rebate work, and the rules, stores, and
// calculations around them.
package tier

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RebateTierStatus where a rebate tier is in its life cycle.
type RebateTierStatus string

const (
	RebateTierStatusPlanned    RebateTierStatus = "planned"
	RebateTierStatusScheduled  RebateTierStatus = "scheduled"
	RebateTierStatusInProgress RebateTierStatus = "in_progress"
	RebateTierStatusCompleted  RebateTierStatus = "completed"
	RebateTierStatusCancelled  RebateTierStatus = "cancelled"
)

// RebateTier is the record of a rebate tier and its current status.
type RebateTier struct {
	Code       string
	Label      string
	Checksum   string
	Retries    int
	Category   string
	Capacity   int
	Locale     string
	Threshold  float64
	Attributes map[string]string
	Status     RebateTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateTier) IsTerminal() bool {
	switch r.Status {
	case RebateTierStatusCancelled:
		return true
	}
	return false
}

func (r *RebateTier) CanMoveTo(next RebateTierStatus) bool {
	switch r.Status {
	case RebateTierStatusPlanned:
		return next == RebateTierStatusInProgress
	case RebateTierStatusScheduled:
		return next == RebateTierStatusCompleted || next == RebateTierStatusCancelled
	case RebateTierStatusInProgress:
		switch next {
		case RebateTierStatusCompleted:
			return true
		}
		return false
	case RebateTierStatusCompleted:
		switch next {
		case RebateTierStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *RebateTier) MoveTo(next RebateTierStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate tier %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateTier) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "rebate tier", r.Code)
}

func (r *RebateTier) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RebateTier) NetExposure() float64 {
	return math.Round((r.Threshold-float64(r.Retries))*100) / 100
}

func (r *RebateTier) Copy() *RebateTier {
	return &RebateTier{
		Code:       r.Code,
		Label:      r.Label,
		Checksum:   r.Checksum,
		Retries:    r.Retries,
		Category:   r.Category,
		Capacity:   r.Capacity,
		Locale:     r.Locale,
		Threshold:  r.Threshold,
		Attributes: r.Attributes,
		Status:     r.Status,
	}
}

func (r *RebateTier) GroupKey() string {
	return text.Normalize(r.Category)
}

// NewRebateTier starts a rebate tier in status planned.
func NewRebateTier(code string, label string) *RebateTier {
	return &RebateTier{
		Code:       code,
		Label:      label,
		Checksum:   "",
		Retries:    0,
		Category:   "",
		Capacity:   0,
		Locale:     "",
		Threshold:  0.0,
		Attributes: map[string]string{},
		Status:     RebateTierStatusPlanned,
	}
}

// RebateTierRule is a rule a rebate tier must pass. Check returns its problems, or none.
type RebateTierRule interface {
	Check(item *RebateTier) []string
}

type RebateTierAllowedLocaleRule struct {
	Allowed []string
}

var _ RebateTierRule = (*RebateTierAllowedLocaleRule)(nil)

func (r *RebateTierAllowedLocaleRule) Check(item *RebateTier) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Locale)) {
		return []string{fmt.Sprintf("locale %v is unknown", item.Locale)}
	}
	return []string{}
}

type RebateTierRequiredCategoryRule struct {
	Message string
}

var _ RebateTierRule = (*RebateTierRequiredCategoryRule)(nil)

func (r *RebateTierRequiredCategoryRule) Check(item *RebateTier) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateTierChecksumLengthRule struct {
	MaxLength int
}

var _ RebateTierRule = (*RebateTierChecksumLengthRule)(nil)

func (r *RebateTierChecksumLengthRule) Check(item *RebateTier) []string {
	size := len(item.Checksum)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateTierRequiredCodeRule struct {
	Message string
}

var _ RebateTierRule = (*RebateTierRequiredCodeRule)(nil)

func (r *RebateTierRequiredCodeRule) Check(item *RebateTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateTierCodePrefixRule struct {
	Prefix string
}

var _ RebateTierRule = (*RebateTierCodePrefixRule)(nil)

func (r *RebateTierCodePrefixRule) Check(item *RebateTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RebateTierCategoryLengthRule struct {
	MaxLength int
}

var _ RebateTierRule = (*RebateTierCategoryLengthRule)(nil)

func (r *RebateTierCategoryLengthRule) Check(item *RebateTier) []string {
	size := len(item.Category)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RebateTierValidator runs every rule of a rebate tier.
type RebateTierValidator struct {
	Rules []RebateTierRule
}

func (r *RebateTierValidator) Validate(item *RebateTier) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RebateTierValidator) RequireValid(item *RebateTier) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateTierValidator) ValidateAll(items []*RebateTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateTierValidator() *RebateTierValidator {
	return &RebateTierValidator{
		Rules: []RebateTierRule{
			&RebateTierAllowedLocaleRule{Allowed: []string{"strict", "legacy"}},
			&RebateTierRequiredCategoryRule{Message: "rebate tier needs an entry"},
			&RebateTierChecksumLengthRule{MaxLength: 120},
			&RebateTierRequiredCodeRule{Message: "rebate tier needs this field"},
			&RebateTierCodePrefixRule{Prefix: "ACM"},
			&RebateTierCategoryLengthRule{MaxLength: 120},
		},
	}
}

// RebateTierStore keeps rebate tiers by code.
type RebateTierStore interface {
	Find(code string) (*RebateTier, bool)
	Save(item *RebateTier)
	Remove(code string) bool
	List() []*RebateTier
}

// MemoryRebateTierStore keeps records in memory, in the order they were first saved.
type MemoryRebateTierStore struct {
	Items map[string]*RebateTier
	Order []string
}

var _ RebateTierStore = (*MemoryRebateTierStore)(nil)

func (m *MemoryRebateTierStore) Find(code string) (*RebateTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateTierStore) Save(item *RebateTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateTierStore) Remove(code string) bool {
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

func (m *MemoryRebateTierStore) List() []*RebateTier {
	out := []*RebateTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateTierStore() RebateTierStore {
	return &MemoryRebateTierStore{Items: map[string]*RebateTier{}, Order: []string{}}
}

// CachedRebateTierStore serves reads from a short-lived cache in front of another store.
type CachedRebateTierStore struct {
	Inner  RebateTierStore
	Cache  *cache.TTLCache[*RebateTier]
	Hits   int
	Misses int
}

var _ RebateTierStore = (*CachedRebateTierStore)(nil)

func (c *CachedRebateTierStore) Find(code string) (*RebateTier, bool) {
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

func (c *CachedRebateTierStore) Save(item *RebateTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateTierStore) List() []*RebateTier {
	return c.Inner.List()
}

func NewCachedRebateTierStore(inner RebateTierStore, ttl int, clockValue clock.Clock) RebateTierStore {
	return &CachedRebateTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateTier](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateTierQuery selects rebate tiers. Empty fields match all.
type RebateTierQuery struct {
	Category    string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (r *RebateTierQuery) Matches(item *RebateTier) bool {
	if r.Category != "" && text.Normalize(item.Category) != text.Normalize(r.Category) {
		return false
	}
	if item.Capacity < r.MinCapacity {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateTierQuery) Apply(items []*RebateTier) []*RebateTier {
	matched := collections.Filter(items, func(candidate *RebateTier) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateTiers(store RebateTierStore, query *RebateTierQuery) []*RebateTier {
	return query.Apply(store.List())
}

// RebateTierModifier is one step of the rebate tier calculation.
type RebateTierModifier interface {
	Describe() string
	Adjust(item *RebateTier, value float64) float64
}

type RebateTierRetriesOffsetAdjuster struct {
	Weight float64
}

var _ RebateTierModifier = (*RebateTierRetriesOffsetAdjuster)(nil)

func (r *RebateTierRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", r.Weight)
}

func (r *RebateTierRetriesOffsetAdjuster) Adjust(item *RebateTier, value float64) float64 {
	return value + float64(item.Retries)*r.Weight
}

type CategoryRebateTierAdjuster struct {
	Factors map[string]float64
}

var _ RebateTierModifier = (*CategoryRebateTierAdjuster)(nil)

func (c *CategoryRebateTierAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryRebateTierAdjuster) Adjust(item *RebateTier, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentRebateTierAdjuster struct {
	Percent float64
}

var _ RebateTierModifier = (*PercentRebateTierAdjuster)(nil)

func (p *PercentRebateTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebateTierAdjuster) Adjust(item *RebateTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// RebateTierEngine runs the rebate tier steps in order and keeps a trace of each.
type RebateTierEngine struct {
	Steps   []RebateTierModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateTierEngine) Price(item *RebateTier) float64 {
	current := item.NetExposure()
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

func (r *RebateTierEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateTierEngine) EvaluateAll(items []*RebateTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRebateTierEngine() *RebateTierEngine {
	return &RebateTierEngine{
		Steps: []RebateTierModifier{
			&RebateTierRetriesOffsetAdjuster{Weight: 0.67},
			&CategoryRebateTierAdjuster{
				Factors: map[string]float64{"central": 0.97, "east": 1.24, "retail": 0.83},
			},
			&PercentRebateTierAdjuster{Percent: -24.9},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 23218.5,
	}
}

// RebateTierReport totals of rebate tiers by category.
type RebateTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateTierReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"category", "count", "total", "share"})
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

func BuildRebateTierReport(title string, items []*RebateTier, clockValue clock.Clock) *RebateTierReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetExposure()
		counts[key] += 1
	}
	return &RebateTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RebateTierDesk moves rebate tiers through their life cycle and keeps a journal of what it did.
type RebateTierDesk struct {
	Store     RebateTierStore
	Validator *RebateTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RebateTierEngine
}

func (r *RebateTierDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateTierDesk) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate tier %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateTierStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (r *RebateTierDesk) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate tier %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateTierStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (r *RebateTierDesk) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rebate tier %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RebateTierDesk) Scan(cutoff int) int {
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

func NewRebateTierDesk(store RebateTierStore, clockValue clock.Clock) *RebateTierDesk {
	return &RebateTierDesk{
		Store:     store,
		Validator: DefaultRebateTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRebateTierEngine(),
	}
}

// NormalizeRebateTierCode puts a rebate tier code in its canonical RT- form.
func NormalizeRebateTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RT-") {
		return clean
	}
	return fmt.Sprintf("RT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RebateTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// ProbeRebateTier runs the default retry policy against a probe that succeeds late.
func ProbeRebateTier() int {
	policy := retry.DefaultPolicy("rebate-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// RebateTierBudgetFit counts how many amounts fit in a budget of 77906.0, in order.
func RebateTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 77906.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
