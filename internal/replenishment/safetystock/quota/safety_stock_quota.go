// Package quota holds the safety stock quota records of replenishment's safety stock work, and the rules,
// stores, and calculations around them.
package quota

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockQuotaStatus where a safety stock quota is in its life cycle.
type SafetyStockQuotaStatus string

const (
	SafetyStockQuotaStatusCreated   SafetyStockQuotaStatus = "created"
	SafetyStockQuotaStatusValidated SafetyStockQuotaStatus = "validated"
	SafetyStockQuotaStatusPublished SafetyStockQuotaStatus = "published"
	SafetyStockQuotaStatusRetired   SafetyStockQuotaStatus = "retired"
)

// SafetyStockQuota is a safety stock quota as the safety stock team keeps it.
type SafetyStockQuota struct {
	Code     string
	Label    string
	Checksum string
	Currency string
	TaxCode  string
	Revision int
	Status   SafetyStockQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockQuota) IsTerminal() bool {
	switch s.Status {
	case SafetyStockQuotaStatusRetired:
		return true
	}
	return false
}

func (s *SafetyStockQuota) CanMoveTo(next SafetyStockQuotaStatus) bool {
	switch s.Status {
	case SafetyStockQuotaStatusCreated:
		return next == SafetyStockQuotaStatusRetired
	case SafetyStockQuotaStatusValidated:
		return next == SafetyStockQuotaStatusRetired
	case SafetyStockQuotaStatusPublished:
		switch next {
		case SafetyStockQuotaStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *SafetyStockQuota) MoveTo(next SafetyStockQuotaStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock quota %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *SafetyStockQuota) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *SafetyStockQuota) MeasuredValue() float64 {
	return float64(s.Revision)
}

func (s *SafetyStockQuota) Copy() *SafetyStockQuota {
	return &SafetyStockQuota{
		Code:     s.Code,
		Label:    s.Label,
		Checksum: s.Checksum,
		Currency: s.Currency,
		TaxCode:  s.TaxCode,
		Revision: s.Revision,
		Status:   s.Status,
	}
}

func (s *SafetyStockQuota) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSafetyStockQuota starts a safety stock quota in status created.
func NewSafetyStockQuota(code string, label string) *SafetyStockQuota {
	return &SafetyStockQuota{
		Code:     code,
		Label:    label,
		Checksum: "",
		Currency: "",
		TaxCode:  "",
		Revision: 0,
		Status:   SafetyStockQuotaStatusCreated,
	}
}

// SafetyStockQuotaRule is a rule a safety stock quota must pass. Check returns its problems, or none.
type SafetyStockQuotaRule interface {
	Check(item *SafetyStockQuota) []string
}

type SafetyStockQuotaRevisionRangeRule struct {
	Min int
	Max int
}

var _ SafetyStockQuotaRule = (*SafetyStockQuotaRevisionRangeRule)(nil)

func (s *SafetyStockQuotaRevisionRangeRule) Check(item *SafetyStockQuota) []string {
	value := item.Revision
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, s.Max))
	}
	return problems
}

type SafetyStockQuotaLabelLengthRule struct {
	MaxLength int
}

var _ SafetyStockQuotaRule = (*SafetyStockQuotaLabelLengthRule)(nil)

func (s *SafetyStockQuotaLabelLengthRule) Check(item *SafetyStockQuota) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockQuotaRequiredCodeRule struct {
	Message string
}

var _ SafetyStockQuotaRule = (*SafetyStockQuotaRequiredCodeRule)(nil)

func (s *SafetyStockQuotaRequiredCodeRule) Check(item *SafetyStockQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SafetyStockQuotaValidator runs every rule of a safety stock quota.
type SafetyStockQuotaValidator struct {
	Rules []SafetyStockQuotaRule
}

func (s *SafetyStockQuotaValidator) Validate(item *SafetyStockQuota) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SafetyStockQuotaValidator) RequireValid(item *SafetyStockQuota) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockQuotaValidator) ValidateAll(items []*SafetyStockQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockQuotaValidator() *SafetyStockQuotaValidator {
	return &SafetyStockQuotaValidator{
		Rules: []SafetyStockQuotaRule{
			&SafetyStockQuotaRevisionRangeRule{Min: 16, Max: 255},
			&SafetyStockQuotaLabelLengthRule{MaxLength: 255},
			&SafetyStockQuotaRequiredCodeRule{Message: "safety stock quota needs a value"},
		},
	}
}

// SafetyStockQuotaStore keeps safety stock quotas by code.
type SafetyStockQuotaStore interface {
	Find(code string) (*SafetyStockQuota, bool)
	Save(item *SafetyStockQuota)
	Remove(code string) bool
	List() []*SafetyStockQuota
}

// MemorySafetyStockQuotaStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockQuotaStore struct {
	Items map[string]*SafetyStockQuota
	Order []string
}

var _ SafetyStockQuotaStore = (*MemorySafetyStockQuotaStore)(nil)

func (m *MemorySafetyStockQuotaStore) Find(code string) (*SafetyStockQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockQuotaStore) Save(item *SafetyStockQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockQuotaStore) Remove(code string) bool {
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

func (m *MemorySafetyStockQuotaStore) List() []*SafetyStockQuota {
	out := []*SafetyStockQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockQuotaStore() SafetyStockQuotaStore {
	return &MemorySafetyStockQuotaStore{Items: map[string]*SafetyStockQuota{}, Order: []string{}}
}

// CachedSafetyStockQuotaStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockQuotaStore struct {
	Inner  SafetyStockQuotaStore
	Cache  *cache.TTLCache[*SafetyStockQuota]
	Hits   int
	Misses int
}

var _ SafetyStockQuotaStore = (*CachedSafetyStockQuotaStore)(nil)

func (c *CachedSafetyStockQuotaStore) Find(code string) (*SafetyStockQuota, bool) {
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

func (c *CachedSafetyStockQuotaStore) Save(item *SafetyStockQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockQuotaStore) List() []*SafetyStockQuota {
	return c.Inner.List()
}

func NewCachedSafetyStockQuotaStore(inner SafetyStockQuotaStore, ttl int, clockValue clock.Clock) SafetyStockQuotaStore {
	return &CachedSafetyStockQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockQuota](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockQuotaQuery selects safety stock quotas. Empty fields match all.
type SafetyStockQuotaQuery struct {
	Label       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (s *SafetyStockQuotaQuery) Matches(item *SafetyStockQuota) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Revision < s.MinRevision {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockQuotaQuery) Apply(items []*SafetyStockQuota) []*SafetyStockQuota {
	matched := collections.Filter(items, func(candidate *SafetyStockQuota) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockQuotas(store SafetyStockQuotaStore, query *SafetyStockQuotaQuery) []*SafetyStockQuota {
	return query.Apply(store.List())
}

// SafetyStockQuotaFactor is one step of the safety stock quota calculation.
type SafetyStockQuotaFactor interface {
	Describe() string
	Adjust(item *SafetyStockQuota, value float64) float64
}

type TieredSafetyStockQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SafetyStockQuotaFactor = (*TieredSafetyStockQuotaAdjuster)(nil)

func (tssqa *TieredSafetyStockQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssqa.Bounds))
}

func (tssqa *TieredSafetyStockQuotaAdjuster) Adjust(item *SafetyStockQuota, value float64) float64 {
	for index := range len(tssqa.Bounds) {
		if value <= tssqa.Bounds[index] && index < len(tssqa.Rates) {
			return value * tssqa.Rates[index]
		}
	}
	return value
}

type FlaggedSafetyStockQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SafetyStockQuotaFactor = (*FlaggedSafetyStockQuotaAdjuster)(nil)

func (f *FlaggedSafetyStockQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSafetyStockQuotaAdjuster) Adjust(item *SafetyStockQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapSafetyStockQuotaAdjuster struct {
	Cap float64
}

var _ SafetyStockQuotaFactor = (*CapSafetyStockQuotaAdjuster)(nil)

func (c *CapSafetyStockQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSafetyStockQuotaAdjuster) Adjust(item *SafetyStockQuota, value float64) float64 {
	return min(value, c.Cap)
}

type PercentSafetyStockQuotaAdjuster struct {
	Percent float64
}

var _ SafetyStockQuotaFactor = (*PercentSafetyStockQuotaAdjuster)(nil)

func (p *PercentSafetyStockQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSafetyStockQuotaAdjuster) Adjust(item *SafetyStockQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// SafetyStockQuotaEngine runs the safety stock quota steps in order and keeps a trace of each.
type SafetyStockQuotaEngine struct {
	Steps   []SafetyStockQuotaFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockQuotaEngine) Run(item *SafetyStockQuota) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SafetyStockQuotaEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockQuotaEngine) EvaluateAll(items []*SafetyStockQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSafetyStockQuotaEngine(flagsValue *flags.Registry) *SafetyStockQuotaEngine {
	return &SafetyStockQuotaEngine{
		Steps: []SafetyStockQuotaFactor{
			&TieredSafetyStockQuotaAdjuster{Bounds: []float64{1158.0, 2562.0}, Rates: []float64{1.06, 1.14}},
			&FlaggedSafetyStockQuotaAdjuster{
				Flags:   flagsValue,
				Flag:    "safety-stock-quota-weighted",
				Percent: -0.3,
			},
			&CapSafetyStockQuotaAdjuster{Cap: 33564.0},
			&PercentSafetyStockQuotaAdjuster{Percent: 9.1},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 98180.7,
	}
}

// SafetyStockQuotaReport totals of safety stock quotas by label.
type SafetyStockQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockQuotaReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSafetyStockQuotaReport(title string, items []*SafetyStockQuota, clockValue clock.Clock) *SafetyStockQuotaReport {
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
	return &SafetyStockQuotaReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeSafetyStockQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func SafetyStockQuotaWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.55
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeSafetyStockQuota runs the default retry policy against a probe that succeeds late.
func ProbeSafetyStockQuota() int {
	policy := retry.DefaultPolicy("safety-stock-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// SafetyStockQuotaBudgetFit counts how many amounts fit in a budget of 22271.0, in order.
func SafetyStockQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 22271.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
