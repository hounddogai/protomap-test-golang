// Package metric holds the curbside metric records of omnichannel's curbside work, and the rules, stores, and
// calculations around them.
package metric

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CurbsideMetricStatus where a curbside metric is in its life cycle.
type CurbsideMetricStatus string

const (
	CurbsideMetricStatusCreated   CurbsideMetricStatus = "created"
	CurbsideMetricStatusValidated CurbsideMetricStatus = "validated"
	CurbsideMetricStatusPublished CurbsideMetricStatus = "published"
	CurbsideMetricStatusRetired   CurbsideMetricStatus = "retired"
)

// CurbsideMetric is a curbside metric as the curbside team keeps it.
type CurbsideMetric struct {
	Code     string
	Title    string
	Amount   float64
	Region   string
	Notes    string
	Name     string
	Aisle    string
	Reviewer string
	Cost     float64
	Country  string
	Status   CurbsideMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideMetric) IsTerminal() bool {
	switch c.Status {
	case CurbsideMetricStatusRetired:
		return true
	}
	return false
}

func (c *CurbsideMetric) CanMoveTo(next CurbsideMetricStatus) bool {
	switch c.Status {
	case CurbsideMetricStatusCreated:
		return next == CurbsideMetricStatusValidated || next == CurbsideMetricStatusRetired
	case CurbsideMetricStatusValidated:
		switch next {
		case CurbsideMetricStatusPublished, CurbsideMetricStatusRetired:
			return true
		}
		return false
	case CurbsideMetricStatusPublished:
		return next == CurbsideMetricStatusRetired
	}
	return false
}

func (c *CurbsideMetric) MoveTo(next CurbsideMetricStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside metric %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CurbsideMetric) Label() string {
	return fmt.Sprintf("%v %v", "curbside metric", c.Code)
}

func (c *CurbsideMetric) EffectiveExposure() float64 {
	return math.Round((c.Amount+c.Cost)*100) / 100
}

func (c *CurbsideMetric) Copy() *CurbsideMetric {
	return &CurbsideMetric{
		Code:     c.Code,
		Title:    c.Title,
		Amount:   c.Amount,
		Region:   c.Region,
		Notes:    c.Notes,
		Name:     c.Name,
		Aisle:    c.Aisle,
		Reviewer: c.Reviewer,
		Cost:     c.Cost,
		Country:  c.Country,
		Status:   c.Status,
	}
}

func (c *CurbsideMetric) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewCurbsideMetric starts a curbside metric in status created.
func NewCurbsideMetric(code string, title string) *CurbsideMetric {
	return &CurbsideMetric{
		Code:     code,
		Title:    title,
		Amount:   0.0,
		Region:   "",
		Notes:    "",
		Name:     "",
		Aisle:    "",
		Reviewer: "",
		Cost:     0.0,
		Country:  "",
		Status:   CurbsideMetricStatusCreated,
	}
}

// CurbsideMetricRule is a rule a curbside metric must pass. Check returns its problems, or none.
type CurbsideMetricRule interface {
	Check(item *CurbsideMetric) []string
}

type CurbsideMetricNotesLengthRule struct {
	MaxLength int
}

var _ CurbsideMetricRule = (*CurbsideMetricNotesLengthRule)(nil)

func (c *CurbsideMetricNotesLengthRule) Check(item *CurbsideMetric) []string {
	size := len(item.Notes)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideMetricRequiredNotesRule struct {
	Message string
}

var _ CurbsideMetricRule = (*CurbsideMetricRequiredNotesRule)(nil)

func (c *CurbsideMetricRequiredNotesRule) Check(item *CurbsideMetric) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideMetricCodePrefixRule struct {
	Prefix string
}

var _ CurbsideMetricRule = (*CurbsideMetricCodePrefixRule)(nil)

func (c *CurbsideMetricCodePrefixRule) Check(item *CurbsideMetric) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CurbsideMetricRegionLengthRule struct {
	MaxLength int
}

var _ CurbsideMetricRule = (*CurbsideMetricRegionLengthRule)(nil)

func (c *CurbsideMetricRegionLengthRule) Check(item *CurbsideMetric) []string {
	size := len(item.Region)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideMetricCodeLengthRule struct {
	MaxLength int
}

var _ CurbsideMetricRule = (*CurbsideMetricCodeLengthRule)(nil)

func (c *CurbsideMetricCodeLengthRule) Check(item *CurbsideMetric) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CurbsideMetricValidator runs every rule of a curbside metric.
type CurbsideMetricValidator struct {
	Rules []CurbsideMetricRule
}

func (c *CurbsideMetricValidator) Validate(item *CurbsideMetric) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CurbsideMetricValidator) RequireValid(item *CurbsideMetric) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideMetricValidator) ValidateAll(items []*CurbsideMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideMetricValidator() *CurbsideMetricValidator {
	return &CurbsideMetricValidator{
		Rules: []CurbsideMetricRule{
			&CurbsideMetricNotesLengthRule{MaxLength: 64},
			&CurbsideMetricRequiredNotesRule{Message: "curbside metric needs an entry"},
			&CurbsideMetricCodePrefixRule{Prefix: "X"},
			&CurbsideMetricRegionLengthRule{MaxLength: 64},
			&CurbsideMetricCodeLengthRule{MaxLength: 1000},
		},
	}
}

// CurbsideMetricStore keeps curbside metrics by code.
type CurbsideMetricStore interface {
	Find(code string) (*CurbsideMetric, bool)
	Save(item *CurbsideMetric)
	Remove(code string) bool
	List() []*CurbsideMetric
}

// MemoryCurbsideMetricStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideMetricStore struct {
	Items map[string]*CurbsideMetric
	Order []string
}

var _ CurbsideMetricStore = (*MemoryCurbsideMetricStore)(nil)

func (m *MemoryCurbsideMetricStore) Find(code string) (*CurbsideMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideMetricStore) Save(item *CurbsideMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideMetricStore) Remove(code string) bool {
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

func (m *MemoryCurbsideMetricStore) List() []*CurbsideMetric {
	out := []*CurbsideMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideMetricStore() CurbsideMetricStore {
	return &MemoryCurbsideMetricStore{Items: map[string]*CurbsideMetric{}, Order: []string{}}
}

// CachedCurbsideMetricStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideMetricStore struct {
	Inner  CurbsideMetricStore
	Cache  *cache.TTLCache[*CurbsideMetric]
	Hits   int
	Misses int
}

var _ CurbsideMetricStore = (*CachedCurbsideMetricStore)(nil)

func (c *CachedCurbsideMetricStore) Find(code string) (*CurbsideMetric, bool) {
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

func (c *CachedCurbsideMetricStore) Save(item *CurbsideMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideMetricStore) List() []*CurbsideMetric {
	return c.Inner.List()
}

func NewCachedCurbsideMetricStore(inner CurbsideMetricStore, ttl int, clockValue clock.Clock) CurbsideMetricStore {
	return &CachedCurbsideMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideMetric](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideMetricQuery selects curbside metrics. Empty fields match all.
type CurbsideMetricQuery struct {
	Region    string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (c *CurbsideMetricQuery) Matches(item *CurbsideMetric) bool {
	if c.Region != "" && text.Normalize(item.Region) != text.Normalize(c.Region) {
		return false
	}
	if item.Amount < c.MinAmount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideMetricQuery) Apply(items []*CurbsideMetric) []*CurbsideMetric {
	matched := collections.Filter(items, func(candidate *CurbsideMetric) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideMetrics(store CurbsideMetricStore, query *CurbsideMetricQuery) []*CurbsideMetric {
	return query.Apply(store.List())
}

// CurbsideMetricModifier is one step of the curbside metric calculation.
type CurbsideMetricModifier interface {
	Describe() string
	Adjust(item *CurbsideMetric, value float64) float64
}

type CapCurbsideMetricAdjuster struct {
	Cap float64
}

var _ CurbsideMetricModifier = (*CapCurbsideMetricAdjuster)(nil)

func (c *CapCurbsideMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCurbsideMetricAdjuster) Adjust(item *CurbsideMetric, value float64) float64 {
	return min(value, c.Cap)
}

type RegionCurbsideMetricAdjuster struct {
	Factors map[string]float64
}

var _ CurbsideMetricModifier = (*RegionCurbsideMetricAdjuster)(nil)

func (r *RegionCurbsideMetricAdjuster) Describe() string {
	return "by region"
}

func (r *RegionCurbsideMetricAdjuster) Adjust(item *CurbsideMetric, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentCurbsideMetricAdjuster struct {
	Percent float64
}

var _ CurbsideMetricModifier = (*PercentCurbsideMetricAdjuster)(nil)

func (p *PercentCurbsideMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCurbsideMetricAdjuster) Adjust(item *CurbsideMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedCurbsideMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CurbsideMetricModifier = (*FlaggedCurbsideMetricAdjuster)(nil)

func (f *FlaggedCurbsideMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCurbsideMetricAdjuster) Adjust(item *CurbsideMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingCurbsideMetricAdjuster struct {
	Step float64
}

var _ CurbsideMetricModifier = (*RoundingCurbsideMetricAdjuster)(nil)

func (r *RoundingCurbsideMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCurbsideMetricAdjuster) Adjust(item *CurbsideMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredCurbsideMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CurbsideMetricModifier = (*TieredCurbsideMetricAdjuster)(nil)

func (tcma *TieredCurbsideMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcma.Bounds))
}

func (tcma *TieredCurbsideMetricAdjuster) Adjust(item *CurbsideMetric, value float64) float64 {
	for index := range len(tcma.Bounds) {
		if value <= tcma.Bounds[index] && index < len(tcma.Rates) {
			return value * tcma.Rates[index]
		}
	}
	return value
}

// CurbsideMetricEngine runs the curbside metric steps in order and keeps a trace of each.
type CurbsideMetricEngine struct {
	Steps   []CurbsideMetricModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CurbsideMetricEngine) Run(item *CurbsideMetric) float64 {
	current := item.EffectiveExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CurbsideMetricEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CurbsideMetricEngine) EvaluateAll(items []*CurbsideMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCurbsideMetricEngine(flagsValue *flags.Registry) *CurbsideMetricEngine {
	return &CurbsideMetricEngine{
		Steps: []CurbsideMetricModifier{
			&CapCurbsideMetricAdjuster{Cap: 45054.0},
			&RegionCurbsideMetricAdjuster{Factors: map[string]float64{"north": 1.28}},
			&PercentCurbsideMetricAdjuster{Percent: -17.8},
			&FlaggedCurbsideMetricAdjuster{Flags: flagsValue, Flag: "curbside-metric-capped", Percent: -5.2},
			&RoundingCurbsideMetricAdjuster{Step: 5.0},
			&TieredCurbsideMetricAdjuster{Bounds: []float64{710.0, 3225.0}, Rates: []float64{1.18, 1.1}},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 45905.8,
	}
}

// CurbsideMetricView how screens and exports show a curbside metric.
type CurbsideMetricView struct {
	Code        string
	Title       string
	Amount      string
	RegionText  string
	Notes       string
	NameText    string
	Aisle       string
	Reviewer    string
	Cost        string
	Country     string
	StatusLabel string
}

func ToCurbsideMetricView(item *CurbsideMetric) *CurbsideMetricView {
	return &CurbsideMetricView{
		Code:        text.Truncate(item.Code, 120),
		Title:       item.Title,
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		RegionText:  item.Region,
		Notes:       item.Notes,
		NameText:    item.Name,
		Aisle:       item.Aisle,
		Reviewer:    item.Reviewer,
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Country:     text.Truncate(item.Country, 80),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideMetricViews(items []*CurbsideMetric) []*CurbsideMetricView {
	views := []*CurbsideMetricView{}
	for _, item := range items {
		views = append(views, ToCurbsideMetricView(item))
	}
	return views
}

func SumCurbsideMetricView(view *CurbsideMetricView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedAmount + parsedCost, nil
}

// CurbsideMetricManager moves curbside metrics through their life cycle and keeps a journal of what it did.
type CurbsideMetricManager struct {
	Store     CurbsideMetricStore
	Validator *CurbsideMetricValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CurbsideMetricEngine
}

func (c *CurbsideMetricManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CurbsideMetricManager) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside metric %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CurbsideMetricStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *CurbsideMetricManager) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside metric %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CurbsideMetricStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *CurbsideMetricManager) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("curbside metric %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CurbsideMetricManager) Scan(cutoff int) int {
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

func NewCurbsideMetricManager(store CurbsideMetricStore, clockValue clock.Clock, flagsValue *flags.Registry) *CurbsideMetricManager {
	return &CurbsideMetricManager{
		Store:     store,
		Validator: DefaultCurbsideMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCurbsideMetricEngine(flagsValue),
	}
}

// ProbeCurbsideMetric runs the default retry policy against a probe that succeeds late.
func ProbeCurbsideMetric() int {
	policy := retry.DefaultPolicy("curbside-metric")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CurbsideMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
