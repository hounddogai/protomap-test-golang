package overrideitem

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CashDrawerThresholdStatus where a cash drawer threshold is in its life cycle.
type CashDrawerThresholdStatus string

const (
	CashDrawerThresholdStatusNew     CashDrawerThresholdStatus = "new"
	CashDrawerThresholdStatusQueued  CashDrawerThresholdStatus = "queued"
	CashDrawerThresholdStatusRunning CashDrawerThresholdStatus = "running"
	CashDrawerThresholdStatusDone    CashDrawerThresholdStatus = "done"
	CashDrawerThresholdStatusFailed  CashDrawerThresholdStatus = "failed"
)

// CashDrawerThreshold is the record of a cash drawer threshold and its current status.
type CashDrawerThreshold struct {
	Code      string
	Label     string
	Tags      []string
	EndsAt    int
	Revision  int
	OwnerID   string
	Segment   string
	Threshold float64
	Status    CashDrawerThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerThreshold) IsTerminal() bool {
	switch c.Status {
	case CashDrawerThresholdStatusFailed:
		return true
	}
	return false
}

func (c *CashDrawerThreshold) CanMoveTo(next CashDrawerThresholdStatus) bool {
	switch c.Status {
	case CashDrawerThresholdStatusNew:
		switch next {
		case CashDrawerThresholdStatusDone, CashDrawerThresholdStatusFailed:
			return true
		}
		return false
	case CashDrawerThresholdStatusQueued:
		switch next {
		case CashDrawerThresholdStatusRunning, CashDrawerThresholdStatusDone:
			return true
		}
		return false
	case CashDrawerThresholdStatusRunning:
		return next == CashDrawerThresholdStatusDone || next == CashDrawerThresholdStatusFailed
	case CashDrawerThresholdStatusDone:
		return next == CashDrawerThresholdStatusFailed
	}
	return false
}

func (c *CashDrawerThreshold) MoveTo(next CashDrawerThresholdStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer threshold %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	c.Revision += 1
	return nil
}

func (c *CashDrawerThreshold) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "cash drawer threshold", c.Code)
}

func (c *CashDrawerThreshold) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CashDrawerThreshold) EffectiveTotal() float64 {
	return math.Round(float64(c.Revision)*float64(c.EndsAt)*100) / 100
}

func (c *CashDrawerThreshold) Copy() *CashDrawerThreshold {
	return &CashDrawerThreshold{
		Code:      c.Code,
		Label:     c.Label,
		Tags:      c.Tags,
		EndsAt:    c.EndsAt,
		Revision:  c.Revision,
		OwnerID:   c.OwnerID,
		Segment:   c.Segment,
		Threshold: c.Threshold,
		Status:    c.Status,
	}
}

func (c *CashDrawerThreshold) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewCashDrawerThreshold starts a cash drawer threshold in status new.
func NewCashDrawerThreshold(code string, label string) *CashDrawerThreshold {
	return &CashDrawerThreshold{
		Code:      code,
		Label:     label,
		Tags:      []string{},
		EndsAt:    0,
		Revision:  0,
		OwnerID:   "",
		Segment:   "",
		Threshold: 0.0,
		Status:    CashDrawerThresholdStatusNew,
	}
}

// CashDrawerThresholdRule is a rule a cash drawer threshold must pass. Check returns its problems, or none.
type CashDrawerThresholdRule interface {
	Check(item *CashDrawerThreshold) []string
}

type CashDrawerThresholdRevisionRangeRule struct {
	Min int
	Max int
}

var _ CashDrawerThresholdRule = (*CashDrawerThresholdRevisionRangeRule)(nil)

func (c *CashDrawerThresholdRevisionRangeRule) Check(item *CashDrawerThreshold) []string {
	value := item.Revision
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CashDrawerThresholdTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ CashDrawerThresholdRule = (*CashDrawerThresholdTagsLimitRule)(nil)

func (c *CashDrawerThresholdTagsLimitRule) Check(item *CashDrawerThreshold) []string {
	problems := []string{}
	if len(item.Tags) > c.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), c.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(c.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type CashDrawerThresholdThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerThresholdRule = (*CashDrawerThresholdThresholdRangeRule)(nil)

func (c *CashDrawerThresholdThresholdRangeRule) Check(item *CashDrawerThreshold) []string {
	value := item.Threshold
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, c.Max))
	}
	return problems
}

type CashDrawerThresholdRequiredLabelRule struct {
	Message string
}

var _ CashDrawerThresholdRule = (*CashDrawerThresholdRequiredLabelRule)(nil)

func (c *CashDrawerThresholdRequiredLabelRule) Check(item *CashDrawerThreshold) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CashDrawerThresholdValidator runs every rule of a cash drawer threshold.
type CashDrawerThresholdValidator struct {
	Rules []CashDrawerThresholdRule
}

func (c *CashDrawerThresholdValidator) Validate(item *CashDrawerThreshold) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CashDrawerThresholdValidator) RequireValid(item *CashDrawerThreshold) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerThresholdValidator) ValidateAll(items []*CashDrawerThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerThresholdValidator() *CashDrawerThresholdValidator {
	return &CashDrawerThresholdValidator{
		Rules: []CashDrawerThresholdRule{
			&CashDrawerThresholdRevisionRangeRule{Min: 120, Max: 255},
			&CashDrawerThresholdTagsLimitRule{MaxCount: 16, Banned: []string{"seasonal", "strict", "global"}},
			&CashDrawerThresholdThresholdRangeRule{Min: 5.5, Max: 2526.8},
			&CashDrawerThresholdRequiredLabelRule{Message: "cash drawer threshold needs a value"},
		},
	}
}

// CashDrawerThresholdStore keeps cash drawer thresholds by code.
type CashDrawerThresholdStore interface {
	Find(code string) (*CashDrawerThreshold, bool)
	Save(item *CashDrawerThreshold)
	Remove(code string) bool
	List() []*CashDrawerThreshold
}

// MemoryCashDrawerThresholdStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerThresholdStore struct {
	Items map[string]*CashDrawerThreshold
	Order []string
}

var _ CashDrawerThresholdStore = (*MemoryCashDrawerThresholdStore)(nil)

func (m *MemoryCashDrawerThresholdStore) Find(code string) (*CashDrawerThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerThresholdStore) Save(item *CashDrawerThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerThresholdStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerThresholdStore) List() []*CashDrawerThreshold {
	out := []*CashDrawerThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerThresholdStore() CashDrawerThresholdStore {
	return &MemoryCashDrawerThresholdStore{Items: map[string]*CashDrawerThreshold{}, Order: []string{}}
}

// CachedCashDrawerThresholdStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerThresholdStore struct {
	Inner  CashDrawerThresholdStore
	Cache  *cache.TTLCache[*CashDrawerThreshold]
	Hits   int
	Misses int
}

var _ CashDrawerThresholdStore = (*CachedCashDrawerThresholdStore)(nil)

func (c *CachedCashDrawerThresholdStore) Find(code string) (*CashDrawerThreshold, bool) {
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

func (c *CachedCashDrawerThresholdStore) Save(item *CashDrawerThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerThresholdStore) List() []*CashDrawerThreshold {
	return c.Inner.List()
}

func NewCachedCashDrawerThresholdStore(inner CashDrawerThresholdStore, ttl int, clockValue clock.Clock) CashDrawerThresholdStore {
	return &CachedCashDrawerThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerThreshold](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerThresholdQuery selects cash drawer thresholds. Empty fields match all.
type CashDrawerThresholdQuery struct {
	Segment   string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (c *CashDrawerThresholdQuery) Matches(item *CashDrawerThreshold) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.EndsAt < c.MinEndsAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerThresholdQuery) Apply(items []*CashDrawerThreshold) []*CashDrawerThreshold {
	matched := collections.Filter(items, func(candidate *CashDrawerThreshold) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerThresholds(store CashDrawerThresholdStore, query *CashDrawerThresholdQuery) []*CashDrawerThreshold {
	return query.Apply(store.List())
}

// CashDrawerThresholdFactor is one step of the cash drawer threshold calculation.
type CashDrawerThresholdFactor interface {
	Describe() string
	Adjust(item *CashDrawerThreshold, value float64) float64
}

type CapCashDrawerThresholdAdjuster struct {
	Cap float64
}

var _ CashDrawerThresholdFactor = (*CapCashDrawerThresholdAdjuster)(nil)

func (c *CapCashDrawerThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCashDrawerThresholdAdjuster) Adjust(item *CashDrawerThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type TieredCashDrawerThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CashDrawerThresholdFactor = (*TieredCashDrawerThresholdAdjuster)(nil)

func (tcdta *TieredCashDrawerThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcdta.Bounds))
}

func (tcdta *TieredCashDrawerThresholdAdjuster) Adjust(item *CashDrawerThreshold, value float64) float64 {
	for index := range len(tcdta.Bounds) {
		if value <= tcdta.Bounds[index] && index < len(tcdta.Rates) {
			return value * tcdta.Rates[index]
		}
	}
	return value
}

type FlaggedCashDrawerThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CashDrawerThresholdFactor = (*FlaggedCashDrawerThresholdAdjuster)(nil)

func (f *FlaggedCashDrawerThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCashDrawerThresholdAdjuster) Adjust(item *CashDrawerThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumCashDrawerThresholdAdjuster struct {
	Minimum float64
}

var _ CashDrawerThresholdFactor = (*MinimumCashDrawerThresholdAdjuster)(nil)

func (m *MinimumCashDrawerThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCashDrawerThresholdAdjuster) Adjust(item *CashDrawerThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CashDrawerThresholdEngine runs the cash drawer threshold steps in order and keeps a trace of each.
type CashDrawerThresholdEngine struct {
	Steps   []CashDrawerThresholdFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerThresholdEngine) Compute(item *CashDrawerThreshold) float64 {
	current := item.EffectiveTotal()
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

func (c *CashDrawerThresholdEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerThresholdEngine) EvaluateAll(items []*CashDrawerThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCashDrawerThresholdEngine(flagsValue *flags.Registry) *CashDrawerThresholdEngine {
	return &CashDrawerThresholdEngine{
		Steps: []CashDrawerThresholdFactor{
			&CapCashDrawerThresholdAdjuster{Cap: 45407.0},
			&TieredCashDrawerThresholdAdjuster{Bounds: []float64{2076.0, 3820.0}, Rates: []float64{1.04, 1.19}},
			&FlaggedCashDrawerThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "cash-drawer-threshold-regional",
				Percent: 4.1,
			},
			&MinimumCashDrawerThresholdAdjuster{Minimum: 23.9},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 36434.8,
	}
}

// CashDrawerThresholdView how screens and exports show a cash drawer threshold.
type CashDrawerThresholdView struct {
	Code        string
	LabelText   string
	EndsAt      string
	Revision    string
	OwnerID     string
	Segment     string
	Threshold   string
	StatusLabel string
}

func ToCashDrawerThresholdView(item *CashDrawerThreshold) *CashDrawerThresholdView {
	return &CashDrawerThresholdView{
		Code:        text.Truncate(item.Code, 40),
		LabelText:   text.Truncate(item.Label, 120),
		EndsAt:      strconv.Itoa(item.EndsAt),
		Revision:    strconv.Itoa(item.Revision),
		OwnerID:     item.OwnerID,
		Segment:     text.Truncate(item.Segment, 40),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerThresholdViews(items []*CashDrawerThreshold) []*CashDrawerThresholdView {
	views := []*CashDrawerThresholdView{}
	for _, item := range items {
		views = append(views, ToCashDrawerThresholdView(item))
	}
	return views
}

func SumCashDrawerThresholdView(view *CashDrawerThresholdView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedEndsAt) + float64(parsedRevision) + parsedThreshold, nil
}

func CashDrawerThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.42
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CashDrawerThresholdBudgetFit counts how many amounts fit in a budget of 26030.0, in order.
func CashDrawerThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 26030.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CashDrawerThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ProbeCashDrawerThreshold runs the default retry policy against a probe that succeeds late.
func ProbeCashDrawerThreshold() int {
	policy := retry.DefaultPolicy("cash-drawer-threshold")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
