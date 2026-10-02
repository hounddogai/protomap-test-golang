package target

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

// DemandMetricStatus where a demand metric is in its life cycle.
type DemandMetricStatus string

const (
	DemandMetricStatusCreated   DemandMetricStatus = "created"
	DemandMetricStatusValidated DemandMetricStatus = "validated"
	DemandMetricStatusPublished DemandMetricStatus = "published"
	DemandMetricStatusRetired   DemandMetricStatus = "retired"
)

// DemandMetric is a demand metric as the demand team keeps it.
type DemandMetric struct {
	Code         string
	Name         string
	Version      int
	CreatedAt    int
	LeadTimeDays int
	Archived     bool
	Rate         float64
	MarginRate   float64
	Attributes   map[string]string
	Status       DemandMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandMetric) IsTerminal() bool {
	switch d.Status {
	case DemandMetricStatusRetired:
		return true
	}
	return false
}

func (d *DemandMetric) CanMoveTo(next DemandMetricStatus) bool {
	switch d.Status {
	case DemandMetricStatusCreated:
		return next == DemandMetricStatusPublished
	case DemandMetricStatusValidated:
		switch next {
		case DemandMetricStatusPublished, DemandMetricStatusRetired:
			return true
		}
		return false
	case DemandMetricStatusPublished:
		switch next {
		case DemandMetricStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (d *DemandMetric) MoveTo(next DemandMetricStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand metric %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.CreatedAt = int(time.Now().Unix())
	d.Version += 1
	return nil
}

func (d *DemandMetric) Label() string {
	return fmt.Sprintf("%v %v", "demand metric", d.Code)
}

func (d *DemandMetric) Attribute(key string, fallback string) string {
	found, ok := d.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (d *DemandMetric) NetValue() float64 {
	return math.Round((d.MarginRate+float64(d.CreatedAt))*100) / 100
}

func (d *DemandMetric) Copy() *DemandMetric {
	return &DemandMetric{
		Code:         d.Code,
		Name:         d.Name,
		Version:      d.Version,
		CreatedAt:    d.CreatedAt,
		LeadTimeDays: d.LeadTimeDays,
		Archived:     d.Archived,
		Rate:         d.Rate,
		MarginRate:   d.MarginRate,
		Attributes:   d.Attributes,
		Status:       d.Status,
	}
}

func (d *DemandMetric) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDemandMetric starts a demand metric in status created.
func NewDemandMetric(code string, name string) *DemandMetric {
	return &DemandMetric{
		Code:         code,
		Name:         name,
		Version:      0,
		CreatedAt:    0,
		LeadTimeDays: 0,
		Archived:     false,
		Rate:         0.0,
		MarginRate:   0.0,
		Attributes:   map[string]string{},
		Status:       DemandMetricStatusCreated,
	}
}

// DemandMetricRule is a rule a demand metric must pass. Check returns its problems, or none.
type DemandMetricRule interface {
	Check(item *DemandMetric) []string
}

type DemandMetricArchivedGuardRule struct {
	Limit int
}

var _ DemandMetricRule = (*DemandMetricArchivedGuardRule)(nil)

func (d *DemandMetricArchivedGuardRule) Check(item *DemandMetric) []string {
	if item.Archived && item.Version > d.Limit {
		return []string{fmt.Sprintf("version %v exceeds %v while archived", item.Version, d.Limit)}
	}
	return []string{}
}

type DemandMetricRequiredNameRule struct {
	Message string
}

var _ DemandMetricRule = (*DemandMetricRequiredNameRule)(nil)

func (d *DemandMetricRequiredNameRule) Check(item *DemandMetric) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandMetricRequiredCodeRule struct {
	Message string
}

var _ DemandMetricRule = (*DemandMetricRequiredCodeRule)(nil)

func (d *DemandMetricRequiredCodeRule) Check(item *DemandMetric) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DemandMetricValidator runs every rule of a demand metric.
type DemandMetricValidator struct {
	Rules []DemandMetricRule
}

func (d *DemandMetricValidator) Validate(item *DemandMetric) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandMetricValidator) RequireValid(item *DemandMetric) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandMetricValidator) ValidateAll(items []*DemandMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandMetricValidator() *DemandMetricValidator {
	return &DemandMetricValidator{
		Rules: []DemandMetricRule{
			&DemandMetricArchivedGuardRule{Limit: 1000},
			&DemandMetricRequiredNameRule{Message: "demand metric needs this field"},
			&DemandMetricRequiredCodeRule{Message: "demand metric needs a value"},
		},
	}
}

// DemandMetricStore keeps demand metrics by code.
type DemandMetricStore interface {
	Find(code string) (*DemandMetric, bool)
	Save(item *DemandMetric)
	Remove(code string) bool
	List() []*DemandMetric
}

// MemoryDemandMetricStore keeps records in memory, in the order they were first saved.
type MemoryDemandMetricStore struct {
	Items map[string]*DemandMetric
	Order []string
}

var _ DemandMetricStore = (*MemoryDemandMetricStore)(nil)

func (m *MemoryDemandMetricStore) Find(code string) (*DemandMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandMetricStore) Save(item *DemandMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandMetricStore) Remove(code string) bool {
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

func (m *MemoryDemandMetricStore) List() []*DemandMetric {
	out := []*DemandMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandMetricStore() DemandMetricStore {
	return &MemoryDemandMetricStore{Items: map[string]*DemandMetric{}, Order: []string{}}
}

// CachedDemandMetricStore serves reads from a short-lived cache in front of another store.
type CachedDemandMetricStore struct {
	Inner  DemandMetricStore
	Cache  *cache.TTLCache[*DemandMetric]
	Hits   int
	Misses int
}

var _ DemandMetricStore = (*CachedDemandMetricStore)(nil)

func (c *CachedDemandMetricStore) Find(code string) (*DemandMetric, bool) {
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

func (c *CachedDemandMetricStore) Save(item *DemandMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandMetricStore) List() []*DemandMetric {
	return c.Inner.List()
}

func NewCachedDemandMetricStore(inner DemandMetricStore, ttl int, clockValue clock.Clock) DemandMetricStore {
	return &CachedDemandMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandMetric](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandMetricQuery selects demand metrics. Empty fields match all.
type DemandMetricQuery struct {
	Name            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (d *DemandMetricQuery) Matches(item *DemandMetric) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
		return false
	}
	if item.LeadTimeDays < d.MinLeadTimeDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandMetricQuery) Apply(items []*DemandMetric) []*DemandMetric {
	matched := collections.Filter(items, func(candidate *DemandMetric) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandMetrics(store DemandMetricStore, query *DemandMetricQuery) []*DemandMetric {
	return query.Apply(store.List())
}

// DemandMetricModifier is one step of the demand metric calculation.
type DemandMetricModifier interface {
	Describe() string
	Adjust(item *DemandMetric, value float64) float64
}

type DemandMetricVersionOffsetAdjuster struct {
	Weight float64
}

var _ DemandMetricModifier = (*DemandMetricVersionOffsetAdjuster)(nil)

func (d *DemandMetricVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", d.Weight)
}

func (d *DemandMetricVersionOffsetAdjuster) Adjust(item *DemandMetric, value float64) float64 {
	return value + float64(item.Version)*d.Weight
}

type MinimumDemandMetricAdjuster struct {
	Minimum float64
}

var _ DemandMetricModifier = (*MinimumDemandMetricAdjuster)(nil)

func (m *MinimumDemandMetricAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDemandMetricAdjuster) Adjust(item *DemandMetric, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedDemandMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DemandMetricModifier = (*FlaggedDemandMetricAdjuster)(nil)

func (f *FlaggedDemandMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDemandMetricAdjuster) Adjust(item *DemandMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingDemandMetricAdjuster struct {
	Step float64
}

var _ DemandMetricModifier = (*RoundingDemandMetricAdjuster)(nil)

func (r *RoundingDemandMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDemandMetricAdjuster) Adjust(item *DemandMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// DemandMetricEngine runs the demand metric steps in order and keeps a trace of each.
type DemandMetricEngine struct {
	Steps   []DemandMetricModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandMetricEngine) Evaluate(item *DemandMetric) float64 {
	current := item.NetValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DemandMetricEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandMetricEngine) EvaluateAll(items []*DemandMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDemandMetricEngine(flagsValue *flags.Registry) *DemandMetricEngine {
	return &DemandMetricEngine{
		Steps: []DemandMetricModifier{
			&DemandMetricVersionOffsetAdjuster{Weight: 1.6},
			&MinimumDemandMetricAdjuster{Minimum: 20.5},
			&FlaggedDemandMetricAdjuster{Flags: flagsValue, Flag: "demand-metric-batched", Percent: 5.6},
			&RoundingDemandMetricAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   0.0,
		Ceiling: 69194.9,
	}
}

// DemandMetricView how screens and exports show a demand metric.
type DemandMetricView struct {
	Code          string
	Name          string
	Version       string
	CreatedAtText string
	LeadTimeDays  string
	ArchivedText  string
	Rate          string
	MarginRate    string
	StatusLabel   string
}

func ToDemandMetricView(item *DemandMetric) *DemandMetricView {
	return &DemandMetricView{
		Code:          item.Code,
		Name:          item.Name,
		Version:       strconv.Itoa(item.Version),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		ArchivedText:  fmt.Sprintf("%v", item.Archived),
		Rate:          strconv.FormatFloat(item.Rate, 'f', 2, 64),
		MarginRate:    strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToDemandMetricViews(items []*DemandMetric) []*DemandMetricView {
	views := []*DemandMetricView{}
	for _, item := range items {
		views = append(views, ToDemandMetricView(item))
	}
	return views
}

func SumDemandMetricView(view *DemandMetricView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedVersion) + float64(parsedCreatedAt) + float64(parsedLeadTimeDays), nil
}

// DemandMetricDesk moves demand metrics through their life cycle and keeps a journal of what it did.
type DemandMetricDesk struct {
	Store     DemandMetricStore
	Validator *DemandMetricValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DemandMetricEngine
}

func (d *DemandMetricDesk) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DemandMetricDesk) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand metric %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DemandMetricStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (d *DemandMetricDesk) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand metric %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DemandMetricStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (d *DemandMetricDesk) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("demand metric %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DemandMetricDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDemandMetricDesk(store DemandMetricStore, clockValue clock.Clock, flagsValue *flags.Registry) *DemandMetricDesk {
	return &DemandMetricDesk{
		Store:     store,
		Validator: DefaultDemandMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDemandMetricEngine(flagsValue),
	}
}

func DemandMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// NormalizeDemandMetricCode puts a demand metric code in its canonical DM- form.
func NormalizeDemandMetricCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DM-") {
		return clean
	}
	return fmt.Sprintf("DM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeDemandMetric runs the default retry policy against a probe that succeeds late.
func ProbeDemandMetric() int {
	policy := retry.DefaultPolicy("demand-metric")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
