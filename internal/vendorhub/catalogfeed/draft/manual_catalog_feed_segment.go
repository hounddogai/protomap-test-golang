package draft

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

// ManualCatalogFeedSegmentStatus where a manual catalog feed segment is in its life cycle.
type ManualCatalogFeedSegmentStatus string

const (
	ManualCatalogFeedSegmentStatusProposed  ManualCatalogFeedSegmentStatus = "proposed"
	ManualCatalogFeedSegmentStatusApproved  ManualCatalogFeedSegmentStatus = "approved"
	ManualCatalogFeedSegmentStatusRejected  ManualCatalogFeedSegmentStatus = "rejected"
	ManualCatalogFeedSegmentStatusWithdrawn ManualCatalogFeedSegmentStatus = "withdrawn"
)

// ManualCatalogFeedSegment is one manual catalog feed segment, with what the planners need to act on it.
type ManualCatalogFeedSegment struct {
	Code         string
	Title        string
	Region       string
	Attempts     int
	DiscountRate float64
	Version      int
	Threshold    float64
	Minimum      float64
	Status       ManualCatalogFeedSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualCatalogFeedSegment) IsTerminal() bool {
	switch m.Status {
	case ManualCatalogFeedSegmentStatusWithdrawn:
		return true
	}
	return false
}

func (m *ManualCatalogFeedSegment) CanMoveTo(next ManualCatalogFeedSegmentStatus) bool {
	switch m.Status {
	case ManualCatalogFeedSegmentStatusProposed:
		switch next {
		case ManualCatalogFeedSegmentStatusRejected:
			return true
		}
		return false
	case ManualCatalogFeedSegmentStatusApproved:
		switch next {
		case ManualCatalogFeedSegmentStatusRejected, ManualCatalogFeedSegmentStatusWithdrawn:
			return true
		}
		return false
	case ManualCatalogFeedSegmentStatusRejected:
		switch next {
		case ManualCatalogFeedSegmentStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (m *ManualCatalogFeedSegment) MoveTo(next ManualCatalogFeedSegmentStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual catalog feed segment %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.Version += 1
	return nil
}

func (m *ManualCatalogFeedSegment) Label() string {
	return fmt.Sprintf("%v / %v", m.Code, m.Title)
}

func (m *ManualCatalogFeedSegment) WeightedLoad() float64 {
	return math.Round((float64(m.Version)+float64(m.Attempts))*100) / 100
}

func (m *ManualCatalogFeedSegment) Copy() *ManualCatalogFeedSegment {
	return &ManualCatalogFeedSegment{
		Code:         m.Code,
		Title:        m.Title,
		Region:       m.Region,
		Attempts:     m.Attempts,
		DiscountRate: m.DiscountRate,
		Version:      m.Version,
		Threshold:    m.Threshold,
		Minimum:      m.Minimum,
		Status:       m.Status,
	}
}

func (m *ManualCatalogFeedSegment) GroupKey() string {
	return text.Normalize(m.Region)
}

// NewManualCatalogFeedSegment starts a manual catalog feed segment in status proposed.
func NewManualCatalogFeedSegment(code string, title string) *ManualCatalogFeedSegment {
	return &ManualCatalogFeedSegment{
		Code:         code,
		Title:        title,
		Region:       "",
		Attempts:     0,
		DiscountRate: 0.0,
		Version:      0,
		Threshold:    0.0,
		Minimum:      0.0,
		Status:       ManualCatalogFeedSegmentStatusProposed,
	}
}

// ManualCatalogFeedSegmentRule is a rule a manual catalog feed segment must pass. Check returns its problems,
// or none.
type ManualCatalogFeedSegmentRule interface {
	Check(item *ManualCatalogFeedSegment) []string
}

type ManualCatalogFeedSegmentCodeLengthRule struct {
	MaxLength int
}

var _ ManualCatalogFeedSegmentRule = (*ManualCatalogFeedSegmentCodeLengthRule)(nil)

func (m *ManualCatalogFeedSegmentCodeLengthRule) Check(item *ManualCatalogFeedSegment) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualCatalogFeedSegmentDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ ManualCatalogFeedSegmentRule = (*ManualCatalogFeedSegmentDiscountRateRangeRule)(nil)

func (m *ManualCatalogFeedSegmentDiscountRateRangeRule) Check(item *ManualCatalogFeedSegment) []string {
	value := item.DiscountRate
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualCatalogFeedSegmentAllowedCodeRule struct {
	Allowed []string
}

var _ ManualCatalogFeedSegmentRule = (*ManualCatalogFeedSegmentAllowedCodeRule)(nil)

func (m *ManualCatalogFeedSegmentAllowedCodeRule) Check(item *ManualCatalogFeedSegment) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is duplicated", item.Code)}
	}
	return []string{}
}

type ManualCatalogFeedSegmentTitleLengthRule struct {
	MaxLength int
}

var _ ManualCatalogFeedSegmentRule = (*ManualCatalogFeedSegmentTitleLengthRule)(nil)

func (m *ManualCatalogFeedSegmentTitleLengthRule) Check(item *ManualCatalogFeedSegment) []string {
	size := len(item.Title)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualCatalogFeedSegmentRequiredRegionRule struct {
	Message string
}

var _ ManualCatalogFeedSegmentRule = (*ManualCatalogFeedSegmentRequiredRegionRule)(nil)

func (m *ManualCatalogFeedSegmentRequiredRegionRule) Check(item *ManualCatalogFeedSegment) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualCatalogFeedSegmentRequiredCodeRule struct {
	Message string
}

var _ ManualCatalogFeedSegmentRule = (*ManualCatalogFeedSegmentRequiredCodeRule)(nil)

func (m *ManualCatalogFeedSegmentRequiredCodeRule) Check(item *ManualCatalogFeedSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualCatalogFeedSegmentValidator runs every rule of a manual catalog feed segment.
type ManualCatalogFeedSegmentValidator struct {
	Rules []ManualCatalogFeedSegmentRule
}

func (m *ManualCatalogFeedSegmentValidator) Validate(item *ManualCatalogFeedSegment) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualCatalogFeedSegmentValidator) RequireValid(item *ManualCatalogFeedSegment) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualCatalogFeedSegmentValidator) ValidateAll(items []*ManualCatalogFeedSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualCatalogFeedSegmentValidator() *ManualCatalogFeedSegmentValidator {
	return &ManualCatalogFeedSegmentValidator{
		Rules: []ManualCatalogFeedSegmentRule{
			&ManualCatalogFeedSegmentCodeLengthRule{MaxLength: 80},
			&ManualCatalogFeedSegmentDiscountRateRangeRule{Min: 0.3, Max: 4595.7},
			&ManualCatalogFeedSegmentAllowedCodeRule{Allowed: []string{"primary", "default"}},
			&ManualCatalogFeedSegmentTitleLengthRule{MaxLength: 255},
			&ManualCatalogFeedSegmentRequiredRegionRule{Message: "manual catalog feed segment needs a value"},
			&ManualCatalogFeedSegmentRequiredCodeRule{Message: "manual catalog feed segment needs an entry"},
		},
	}
}

// ManualCatalogFeedSegmentStore keeps manual catalog feed segments by code.
type ManualCatalogFeedSegmentStore interface {
	Find(code string) (*ManualCatalogFeedSegment, bool)
	Save(item *ManualCatalogFeedSegment)
	Remove(code string) bool
	List() []*ManualCatalogFeedSegment
}

// MemoryManualCatalogFeedSegmentStore keeps records in memory, in the order they were first saved.
type MemoryManualCatalogFeedSegmentStore struct {
	Items map[string]*ManualCatalogFeedSegment
	Order []string
}

var _ ManualCatalogFeedSegmentStore = (*MemoryManualCatalogFeedSegmentStore)(nil)

func (m *MemoryManualCatalogFeedSegmentStore) Find(code string) (*ManualCatalogFeedSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualCatalogFeedSegmentStore) Save(item *ManualCatalogFeedSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualCatalogFeedSegmentStore) Remove(code string) bool {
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

func (m *MemoryManualCatalogFeedSegmentStore) List() []*ManualCatalogFeedSegment {
	out := []*ManualCatalogFeedSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualCatalogFeedSegmentStore() ManualCatalogFeedSegmentStore {
	return &MemoryManualCatalogFeedSegmentStore{
		Items: map[string]*ManualCatalogFeedSegment{},
		Order: []string{},
	}
}

// CachedManualCatalogFeedSegmentStore serves reads from a short-lived cache in front of another store.
type CachedManualCatalogFeedSegmentStore struct {
	Inner  ManualCatalogFeedSegmentStore
	Cache  *cache.TTLCache[*ManualCatalogFeedSegment]
	Hits   int
	Misses int
}

var _ ManualCatalogFeedSegmentStore = (*CachedManualCatalogFeedSegmentStore)(nil)

func (c *CachedManualCatalogFeedSegmentStore) Find(code string) (*ManualCatalogFeedSegment, bool) {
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

func (c *CachedManualCatalogFeedSegmentStore) Save(item *ManualCatalogFeedSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualCatalogFeedSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualCatalogFeedSegmentStore) List() []*ManualCatalogFeedSegment {
	return c.Inner.List()
}

func NewCachedManualCatalogFeedSegmentStore(inner ManualCatalogFeedSegmentStore, ttl int, clockValue clock.Clock) ManualCatalogFeedSegmentStore {
	return &CachedManualCatalogFeedSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualCatalogFeedSegment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualCatalogFeedSegmentQuery selects manual catalog feed segments. Empty fields match all.
type ManualCatalogFeedSegmentQuery struct {
	Region     string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (m *ManualCatalogFeedSegmentQuery) Matches(item *ManualCatalogFeedSegment) bool {
	if m.Region != "" && text.Normalize(item.Region) != text.Normalize(m.Region) {
		return false
	}
	if item.Minimum < m.MinMinimum {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualCatalogFeedSegmentQuery) Apply(items []*ManualCatalogFeedSegment) []*ManualCatalogFeedSegment {
	matched := collections.Filter(items, func(candidate *ManualCatalogFeedSegment) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualCatalogFeedSegments(store ManualCatalogFeedSegmentStore, query *ManualCatalogFeedSegmentQuery) []*ManualCatalogFeedSegment {
	return query.Apply(store.List())
}

// ManualCatalogFeedSegmentModifier is one step of the manual catalog feed segment calculation.
type ManualCatalogFeedSegmentModifier interface {
	Describe() string
	Adjust(item *ManualCatalogFeedSegment, value float64) float64
}

type FlaggedManualCatalogFeedSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualCatalogFeedSegmentModifier = (*FlaggedManualCatalogFeedSegmentAdjuster)(nil)

func (f *FlaggedManualCatalogFeedSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualCatalogFeedSegmentAdjuster) Adjust(item *ManualCatalogFeedSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapManualCatalogFeedSegmentAdjuster struct {
	Cap float64
}

var _ ManualCatalogFeedSegmentModifier = (*CapManualCatalogFeedSegmentAdjuster)(nil)

func (c *CapManualCatalogFeedSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualCatalogFeedSegmentAdjuster) Adjust(item *ManualCatalogFeedSegment, value float64) float64 {
	return min(value, c.Cap)
}

type TieredManualCatalogFeedSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualCatalogFeedSegmentModifier = (*TieredManualCatalogFeedSegmentAdjuster)(nil)

func (tmcfsa *TieredManualCatalogFeedSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmcfsa.Bounds))
}

func (tmcfsa *TieredManualCatalogFeedSegmentAdjuster) Adjust(item *ManualCatalogFeedSegment, value float64) float64 {
	for index := range len(tmcfsa.Bounds) {
		if value <= tmcfsa.Bounds[index] && index < len(tmcfsa.Rates) {
			return value * tmcfsa.Rates[index]
		}
	}
	return value
}

type RegionManualCatalogFeedSegmentAdjuster struct {
	Factors map[string]float64
}

var _ ManualCatalogFeedSegmentModifier = (*RegionManualCatalogFeedSegmentAdjuster)(nil)

func (r *RegionManualCatalogFeedSegmentAdjuster) Describe() string {
	return "by region"
}

func (r *RegionManualCatalogFeedSegmentAdjuster) Adjust(item *ManualCatalogFeedSegment, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ManualCatalogFeedSegmentEngine runs the manual catalog feed segment steps in order and keeps a trace of
// each.
type ManualCatalogFeedSegmentEngine struct {
	Steps   []ManualCatalogFeedSegmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualCatalogFeedSegmentEngine) Evaluate(item *ManualCatalogFeedSegment) float64 {
	current := item.WeightedLoad()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *ManualCatalogFeedSegmentEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualCatalogFeedSegmentEngine) EvaluateAll(items []*ManualCatalogFeedSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultManualCatalogFeedSegmentEngine(flagsValue *flags.Registry) *ManualCatalogFeedSegmentEngine {
	return &ManualCatalogFeedSegmentEngine{
		Steps: []ManualCatalogFeedSegmentModifier{
			&FlaggedManualCatalogFeedSegmentAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-catalog-feed-segment-primary",
				Percent: 0.5,
			},
			&CapManualCatalogFeedSegmentAdjuster{Cap: 46153.0},
			&TieredManualCatalogFeedSegmentAdjuster{
				Bounds: []float64{1853.0, 5556.0, 7267.0, 8632.0},
				Rates:  []float64{1.04, 1.05, 1.05, 0.83},
			},
			&RegionManualCatalogFeedSegmentAdjuster{
				Factors: map[string]float64{"south": 1.24, "north": 1.29, "retail": 0.97},
			},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 51838.6,
	}
}

// ManualCatalogFeedSegmentReport totals of manual catalog feed segments by region.
type ManualCatalogFeedSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualCatalogFeedSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualCatalogFeedSegmentReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualCatalogFeedSegmentReport(title string, items []*ManualCatalogFeedSegment, clockValue clock.Clock) *ManualCatalogFeedSegmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &ManualCatalogFeedSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ManualCatalogFeedSegmentManager moves manual catalog feed segments through their life cycle and keeps a
// journal of what it did.
type ManualCatalogFeedSegmentManager struct {
	Store     ManualCatalogFeedSegmentStore
	Validator *ManualCatalogFeedSegmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualCatalogFeedSegmentEngine
}

func (m *ManualCatalogFeedSegmentManager) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualCatalogFeedSegmentManager) Submit(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual catalog feed segment %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualCatalogFeedSegmentStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (m *ManualCatalogFeedSegmentManager) Complete(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual catalog feed segment %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualCatalogFeedSegmentStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (m *ManualCatalogFeedSegmentManager) Quote(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual catalog feed segment %v not found", code)
	}
	result := m.Engine.Evaluate(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualCatalogFeedSegmentManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualCatalogFeedSegmentManager(store ManualCatalogFeedSegmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *ManualCatalogFeedSegmentManager {
	return &ManualCatalogFeedSegmentManager{
		Store:     store,
		Validator: DefaultManualCatalogFeedSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualCatalogFeedSegmentEngine(flagsValue),
	}
}

// NormalizeManualCatalogFeedSegmentCode puts a manual catalog feed segment code in its canonical MCFS- form.
func NormalizeManualCatalogFeedSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MCFS-") {
		return clean
	}
	return fmt.Sprintf("MCFS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ManualCatalogFeedSegmentBudgetFit counts how many amounts fit in a budget of 63372.0, in order.
func ManualCatalogFeedSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 63372.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeManualCatalogFeedSegment runs the default retry policy against a probe that succeeds late.
func ProbeManualCatalogFeedSegment() int {
	policy := retry.DefaultPolicy("manual-catalog-feed-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
