package overrideitem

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

// CashDrawerDigestStatus where a cash drawer digest is in its life cycle.
type CashDrawerDigestStatus string

const (
	CashDrawerDigestStatusPlanned    CashDrawerDigestStatus = "planned"
	CashDrawerDigestStatusScheduled  CashDrawerDigestStatus = "scheduled"
	CashDrawerDigestStatusInProgress CashDrawerDigestStatus = "in_progress"
	CashDrawerDigestStatusCompleted  CashDrawerDigestStatus = "completed"
	CashDrawerDigestStatusCancelled  CashDrawerDigestStatus = "cancelled"
)

// CashDrawerDigest is one cash drawer digest, with what the planners need to act on it.
type CashDrawerDigest struct {
	Code            string
	Title           string
	FloorValue      float64
	OwnerID         string
	Score           float64
	GraceDays       int
	Description     string
	DurationMinutes int
	Status          CashDrawerDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerDigest) IsTerminal() bool {
	switch c.Status {
	case CashDrawerDigestStatusCancelled:
		return true
	}
	return false
}

func (c *CashDrawerDigest) CanMoveTo(next CashDrawerDigestStatus) bool {
	switch c.Status {
	case CashDrawerDigestStatusPlanned:
		return next == CashDrawerDigestStatusInProgress || next == CashDrawerDigestStatusCompleted
	case CashDrawerDigestStatusScheduled:
		switch next {
		case CashDrawerDigestStatusInProgress:
			return true
		}
		return false
	case CashDrawerDigestStatusInProgress:
		switch next {
		case CashDrawerDigestStatusCancelled:
			return true
		}
		return false
	case CashDrawerDigestStatusCompleted:
		return next == CashDrawerDigestStatusCancelled
	}
	return false
}

func (c *CashDrawerDigest) MoveTo(next CashDrawerDigestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer digest %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerDigest) Label() string {
	return fmt.Sprintf("%v %v", "cash drawer digest", c.Code)
}

func (c *CashDrawerDigest) NetValue() float64 {
	return math.Round(float64(c.GraceDays)*float64(c.DurationMinutes)*100) / 100
}

func (c *CashDrawerDigest) Copy() *CashDrawerDigest {
	return &CashDrawerDigest{
		Code:            c.Code,
		Title:           c.Title,
		FloorValue:      c.FloorValue,
		OwnerID:         c.OwnerID,
		Score:           c.Score,
		GraceDays:       c.GraceDays,
		Description:     c.Description,
		DurationMinutes: c.DurationMinutes,
		Status:          c.Status,
	}
}

func (c *CashDrawerDigest) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCashDrawerDigest starts a cash drawer digest in status planned.
func NewCashDrawerDigest(code string, title string) *CashDrawerDigest {
	return &CashDrawerDigest{
		Code:            code,
		Title:           title,
		FloorValue:      0.0,
		OwnerID:         "",
		Score:           0.0,
		GraceDays:       0,
		Description:     "",
		DurationMinutes: 0,
		Status:          CashDrawerDigestStatusPlanned,
	}
}

// CashDrawerDigestRule is a rule a cash drawer digest must pass. Check returns its problems, or none.
type CashDrawerDigestRule interface {
	Check(item *CashDrawerDigest) []string
}

type CashDrawerDigestRequiredOwnerIDRule struct {
	Message string
}

var _ CashDrawerDigestRule = (*CashDrawerDigestRequiredOwnerIDRule)(nil)

func (c *CashDrawerDigestRequiredOwnerIDRule) Check(item *CashDrawerDigest) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerDigestCodePrefixRule struct {
	Prefix string
}

var _ CashDrawerDigestRule = (*CashDrawerDigestCodePrefixRule)(nil)

func (c *CashDrawerDigestCodePrefixRule) Check(item *CashDrawerDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CashDrawerDigestFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerDigestRule = (*CashDrawerDigestFloorValueRangeRule)(nil)

func (c *CashDrawerDigestFloorValueRangeRule) Check(item *CashDrawerDigest) []string {
	value := item.FloorValue
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CashDrawerDigestGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ CashDrawerDigestRule = (*CashDrawerDigestGraceDaysRangeRule)(nil)

func (c *CashDrawerDigestGraceDaysRangeRule) Check(item *CashDrawerDigest) []string {
	value := item.GraceDays
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CashDrawerDigestOwnerIDLengthRule struct {
	MaxLength int
}

var _ CashDrawerDigestRule = (*CashDrawerDigestOwnerIDLengthRule)(nil)

func (c *CashDrawerDigestOwnerIDLengthRule) Check(item *CashDrawerDigest) []string {
	size := len(item.OwnerID)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CashDrawerDigestValidator runs every rule of a cash drawer digest.
type CashDrawerDigestValidator struct {
	Rules []CashDrawerDigestRule
}

func (c *CashDrawerDigestValidator) Validate(item *CashDrawerDigest) []string {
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

func (c *CashDrawerDigestValidator) RequireValid(item *CashDrawerDigest) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerDigestValidator) ValidateAll(items []*CashDrawerDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerDigestValidator() *CashDrawerDigestValidator {
	return &CashDrawerDigestValidator{
		Rules: []CashDrawerDigestRule{
			&CashDrawerDigestRequiredOwnerIDRule{Message: "cash drawer digest needs a value"},
			&CashDrawerDigestCodePrefixRule{Prefix: "X"},
			&CashDrawerDigestFloorValueRangeRule{Min: 8.6, Max: 2833.3},
			&CashDrawerDigestGraceDaysRangeRule{Min: 32, Max: 3600},
			&CashDrawerDigestOwnerIDLengthRule{MaxLength: 3600},
		},
	}
}

// CashDrawerDigestStore keeps cash drawer digests by code.
type CashDrawerDigestStore interface {
	Find(code string) (*CashDrawerDigest, bool)
	Save(item *CashDrawerDigest)
	Remove(code string) bool
	List() []*CashDrawerDigest
}

// MemoryCashDrawerDigestStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerDigestStore struct {
	Items map[string]*CashDrawerDigest
	Order []string
}

var _ CashDrawerDigestStore = (*MemoryCashDrawerDigestStore)(nil)

func (m *MemoryCashDrawerDigestStore) Find(code string) (*CashDrawerDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerDigestStore) Save(item *CashDrawerDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerDigestStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerDigestStore) List() []*CashDrawerDigest {
	out := []*CashDrawerDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerDigestStore() CashDrawerDigestStore {
	return &MemoryCashDrawerDigestStore{Items: map[string]*CashDrawerDigest{}, Order: []string{}}
}

// CachedCashDrawerDigestStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerDigestStore struct {
	Inner  CashDrawerDigestStore
	Cache  *cache.TTLCache[*CashDrawerDigest]
	Hits   int
	Misses int
}

var _ CashDrawerDigestStore = (*CachedCashDrawerDigestStore)(nil)

func (c *CachedCashDrawerDigestStore) Find(code string) (*CashDrawerDigest, bool) {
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

func (c *CachedCashDrawerDigestStore) Save(item *CashDrawerDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerDigestStore) List() []*CashDrawerDigest {
	return c.Inner.List()
}

func NewCachedCashDrawerDigestStore(inner CashDrawerDigestStore, ttl int, clockValue clock.Clock) CashDrawerDigestStore {
	return &CachedCashDrawerDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerDigest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerDigestQuery selects cash drawer digests. Empty fields match all.
type CashDrawerDigestQuery struct {
	Title         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (c *CashDrawerDigestQuery) Matches(item *CashDrawerDigest) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.FloorValue < c.MinFloorValue {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerDigestQuery) Apply(items []*CashDrawerDigest) []*CashDrawerDigest {
	matched := collections.Filter(items, func(candidate *CashDrawerDigest) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerDigests(store CashDrawerDigestStore, query *CashDrawerDigestQuery) []*CashDrawerDigest {
	return query.Apply(store.List())
}

// CashDrawerDigestAdjuster is one step of the cash drawer digest calculation.
type CashDrawerDigestAdjuster interface {
	Describe() string
	Adjust(item *CashDrawerDigest, value float64) float64
}

type CashDrawerDigestDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ CashDrawerDigestAdjuster = (*CashDrawerDigestDurationMinutesOffsetAdjuster)(nil)

func (c *CashDrawerDigestDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", c.Weight)
}

func (c *CashDrawerDigestDurationMinutesOffsetAdjuster) Adjust(item *CashDrawerDigest, value float64) float64 {
	return value + float64(item.DurationMinutes)*c.Weight
}

type FlaggedCashDrawerDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CashDrawerDigestAdjuster = (*FlaggedCashDrawerDigestAdjuster)(nil)

func (f *FlaggedCashDrawerDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCashDrawerDigestAdjuster) Adjust(item *CashDrawerDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingCashDrawerDigestAdjuster struct {
	Step float64
}

var _ CashDrawerDigestAdjuster = (*RoundingCashDrawerDigestAdjuster)(nil)

func (r *RoundingCashDrawerDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCashDrawerDigestAdjuster) Adjust(item *CashDrawerDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleCashDrawerDigestAdjuster struct {
	Factors map[string]float64
}

var _ CashDrawerDigestAdjuster = (*TitleCashDrawerDigestAdjuster)(nil)

func (tcdda *TitleCashDrawerDigestAdjuster) Describe() string {
	return "by title"
}

func (tcdda *TitleCashDrawerDigestAdjuster) Adjust(item *CashDrawerDigest, value float64) float64 {
	factor, ok := tcdda.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredCashDrawerDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CashDrawerDigestAdjuster = (*TieredCashDrawerDigestAdjuster)(nil)

func (tcdda *TieredCashDrawerDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcdda.Bounds))
}

func (tcdda *TieredCashDrawerDigestAdjuster) Adjust(item *CashDrawerDigest, value float64) float64 {
	for index := range len(tcdda.Bounds) {
		if value <= tcdda.Bounds[index] && index < len(tcdda.Rates) {
			return value * tcdda.Rates[index]
		}
	}
	return value
}

type MinimumCashDrawerDigestAdjuster struct {
	Minimum float64
}

var _ CashDrawerDigestAdjuster = (*MinimumCashDrawerDigestAdjuster)(nil)

func (m *MinimumCashDrawerDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCashDrawerDigestAdjuster) Adjust(item *CashDrawerDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CashDrawerDigestEngine runs the cash drawer digest steps in order and keeps a trace of each.
type CashDrawerDigestEngine struct {
	Steps   []CashDrawerDigestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerDigestEngine) Evaluate(item *CashDrawerDigest) float64 {
	current := item.NetValue()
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

func (c *CashDrawerDigestEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerDigestEngine) EvaluateAll(items []*CashDrawerDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCashDrawerDigestEngine(flagsValue *flags.Registry) *CashDrawerDigestEngine {
	return &CashDrawerDigestEngine{
		Steps: []CashDrawerDigestAdjuster{
			&CashDrawerDigestDurationMinutesOffsetAdjuster{Weight: 0.31},
			&FlaggedCashDrawerDigestAdjuster{
				Flags:   flagsValue,
				Flag:    "cash-drawer-digest-weighted",
				Percent: 8.5,
			},
			&RoundingCashDrawerDigestAdjuster{Step: 5.0},
			&TitleCashDrawerDigestAdjuster{Factors: map[string]float64{"online": 0.72, "west": 1.15}},
			&TieredCashDrawerDigestAdjuster{
				Bounds: []float64{6266.0, 8234.0, 9968.0},
				Rates:  []float64{1.06, 1.11, 1.08},
			},
			&MinimumCashDrawerDigestAdjuster{Minimum: 21.8},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 50060.5,
	}
}

// CashDrawerDigestReport totals of cash drawer digests by title.
type CashDrawerDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CashDrawerDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CashDrawerDigestReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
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

func BuildCashDrawerDigestReport(title string, items []*CashDrawerDigest, clockValue clock.Clock) *CashDrawerDigestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetValue()
		counts[key] += 1
	}
	return &CashDrawerDigestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CashDrawerDigestService moves cash drawer digests through their life cycle and keeps a journal of what it
// did.
type CashDrawerDigestService struct {
	Store     CashDrawerDigestStore
	Validator *CashDrawerDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CashDrawerDigestEngine
}

func (c *CashDrawerDigestService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CashDrawerDigestService) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer digest %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CashDrawerDigestStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *CashDrawerDigestService) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer digest %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CashDrawerDigestStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *CashDrawerDigestService) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cash drawer digest %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CashDrawerDigestService) Sweep(cutoff int) int {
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

func NewCashDrawerDigestService(store CashDrawerDigestStore, clockValue clock.Clock, flagsValue *flags.Registry) *CashDrawerDigestService {
	return &CashDrawerDigestService{
		Store:     store,
		Validator: DefaultCashDrawerDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCashDrawerDigestEngine(flagsValue),
	}
}

// ClassifyCashDrawerDigest names the band a cash drawer digest score falls in.
func ClassifyCashDrawerDigest(score float64) string {
	if score < 5.5 {
		return "medium"
	}
	if score < 11.4 {
		return "low"
	}
	if score < 43.8 {
		return "elevated"
	}
	if score < 83.5 {
		return "critical"
	}
	return "minimal"
}

func MergeCashDrawerDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeCashDrawerDigest runs the default retry policy against a probe that succeeds late.
func ProbeCashDrawerDigest() int {
	policy := retry.DefaultPolicy("cash-drawer-digest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CashDrawerDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.67
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
