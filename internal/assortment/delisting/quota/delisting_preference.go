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

// DelistingPreferenceStatus where a delisting preference is in its life cycle.
type DelistingPreferenceStatus string

const (
	DelistingPreferenceStatusCreated   DelistingPreferenceStatus = "created"
	DelistingPreferenceStatusValidated DelistingPreferenceStatus = "validated"
	DelistingPreferenceStatusPublished DelistingPreferenceStatus = "published"
	DelistingPreferenceStatusRetired   DelistingPreferenceStatus = "retired"
)

// DelistingPreference is one delisting preference, with what the planners need to act on it.
type DelistingPreference struct {
	Code         string
	Label        string
	DiscountRate float64
	Name         string
	Minimum      float64
	Archived     bool
	Timezone     string
	Status       DelistingPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingPreference) IsTerminal() bool {
	switch d.Status {
	case DelistingPreferenceStatusRetired:
		return true
	}
	return false
}

func (d *DelistingPreference) CanMoveTo(next DelistingPreferenceStatus) bool {
	switch d.Status {
	case DelistingPreferenceStatusCreated:
		return next == DelistingPreferenceStatusPublished || next == DelistingPreferenceStatusRetired
	case DelistingPreferenceStatusValidated:
		return next == DelistingPreferenceStatusPublished || next == DelistingPreferenceStatusRetired
	case DelistingPreferenceStatusPublished:
		switch next {
		case DelistingPreferenceStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingPreference) MoveTo(next DelistingPreferenceStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting preference %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingPreference) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "delisting preference", d.Code)
}

func (d *DelistingPreference) WeightedExposure() float64 {
	return math.Round((d.DiscountRate-d.Minimum)*100) / 100
}

func (d *DelistingPreference) Copy() *DelistingPreference {
	return &DelistingPreference{
		Code:         d.Code,
		Label:        d.Label,
		DiscountRate: d.DiscountRate,
		Name:         d.Name,
		Minimum:      d.Minimum,
		Archived:     d.Archived,
		Timezone:     d.Timezone,
		Status:       d.Status,
	}
}

func (d *DelistingPreference) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDelistingPreference starts a delisting preference in status created.
func NewDelistingPreference(code string, label string) *DelistingPreference {
	return &DelistingPreference{
		Code:         code,
		Label:        label,
		DiscountRate: 0.0,
		Name:         "",
		Minimum:      0.0,
		Archived:     false,
		Timezone:     "",
		Status:       DelistingPreferenceStatusCreated,
	}
}

// DelistingPreferenceRule is a rule a delisting preference must pass. Check returns its problems, or none.
type DelistingPreferenceRule interface {
	Check(item *DelistingPreference) []string
}

type DelistingPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ DelistingPreferenceRule = (*DelistingPreferenceCodeLengthRule)(nil)

func (d *DelistingPreferenceCodeLengthRule) Check(item *DelistingPreference) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingPreferenceRequiredTimezoneRule struct {
	Message string
}

var _ DelistingPreferenceRule = (*DelistingPreferenceRequiredTimezoneRule)(nil)

func (d *DelistingPreferenceRequiredTimezoneRule) Check(item *DelistingPreference) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingPreferenceRequiredLabelRule struct {
	Message string
}

var _ DelistingPreferenceRule = (*DelistingPreferenceRequiredLabelRule)(nil)

func (d *DelistingPreferenceRequiredLabelRule) Check(item *DelistingPreference) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingPreferenceCodePrefixRule struct {
	Prefix string
}

var _ DelistingPreferenceRule = (*DelistingPreferenceCodePrefixRule)(nil)

func (d *DelistingPreferenceCodePrefixRule) Check(item *DelistingPreference) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DelistingPreferenceRequiredCodeRule struct {
	Message string
}

var _ DelistingPreferenceRule = (*DelistingPreferenceRequiredCodeRule)(nil)

func (d *DelistingPreferenceRequiredCodeRule) Check(item *DelistingPreference) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DelistingPreferenceValidator runs every rule of a delisting preference.
type DelistingPreferenceValidator struct {
	Rules []DelistingPreferenceRule
}

func (d *DelistingPreferenceValidator) Validate(item *DelistingPreference) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DelistingPreferenceValidator) RequireValid(item *DelistingPreference) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingPreferenceValidator) ValidateAll(items []*DelistingPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingPreferenceValidator() *DelistingPreferenceValidator {
	return &DelistingPreferenceValidator{
		Rules: []DelistingPreferenceRule{
			&DelistingPreferenceCodeLengthRule{MaxLength: 86400},
			&DelistingPreferenceRequiredTimezoneRule{Message: "delisting preference needs a value"},
			&DelistingPreferenceRequiredLabelRule{Message: "delisting preference needs this field"},
			&DelistingPreferenceCodePrefixRule{Prefix: "ACM"},
			&DelistingPreferenceRequiredCodeRule{Message: "delisting preference needs a value"},
		},
	}
}

// DelistingPreferenceStore keeps delisting preferences by code.
type DelistingPreferenceStore interface {
	Find(code string) (*DelistingPreference, bool)
	Save(item *DelistingPreference)
	Remove(code string) bool
	List() []*DelistingPreference
}

// MemoryDelistingPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryDelistingPreferenceStore struct {
	Items map[string]*DelistingPreference
	Order []string
}

var _ DelistingPreferenceStore = (*MemoryDelistingPreferenceStore)(nil)

func (m *MemoryDelistingPreferenceStore) Find(code string) (*DelistingPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingPreferenceStore) Save(item *DelistingPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingPreferenceStore) Remove(code string) bool {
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

func (m *MemoryDelistingPreferenceStore) List() []*DelistingPreference {
	out := []*DelistingPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingPreferenceStore() DelistingPreferenceStore {
	return &MemoryDelistingPreferenceStore{Items: map[string]*DelistingPreference{}, Order: []string{}}
}

// CachedDelistingPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedDelistingPreferenceStore struct {
	Inner  DelistingPreferenceStore
	Cache  *cache.TTLCache[*DelistingPreference]
	Hits   int
	Misses int
}

var _ DelistingPreferenceStore = (*CachedDelistingPreferenceStore)(nil)

func (c *CachedDelistingPreferenceStore) Find(code string) (*DelistingPreference, bool) {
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

func (c *CachedDelistingPreferenceStore) Save(item *DelistingPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingPreferenceStore) List() []*DelistingPreference {
	return c.Inner.List()
}

func NewCachedDelistingPreferenceStore(inner DelistingPreferenceStore, ttl int, clockValue clock.Clock) DelistingPreferenceStore {
	return &CachedDelistingPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingPreference](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingPreferenceQuery selects delisting preferences. Empty fields match all.
type DelistingPreferenceQuery struct {
	Label      string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (d *DelistingPreferenceQuery) Matches(item *DelistingPreference) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.Minimum < d.MinMinimum {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingPreferenceQuery) Apply(items []*DelistingPreference) []*DelistingPreference {
	matched := collections.Filter(items, func(candidate *DelistingPreference) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingPreferences(store DelistingPreferenceStore, query *DelistingPreferenceQuery) []*DelistingPreference {
	return query.Apply(store.List())
}

// DelistingPreferenceAdjuster is one step of the delisting preference calculation.
type DelistingPreferenceAdjuster interface {
	Describe() string
	Adjust(item *DelistingPreference, value float64) float64
}

type CapDelistingPreferenceAdjuster struct {
	Cap float64
}

var _ DelistingPreferenceAdjuster = (*CapDelistingPreferenceAdjuster)(nil)

func (c *CapDelistingPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDelistingPreferenceAdjuster) Adjust(item *DelistingPreference, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumDelistingPreferenceAdjuster struct {
	Minimum float64
}

var _ DelistingPreferenceAdjuster = (*MinimumDelistingPreferenceAdjuster)(nil)

func (m *MinimumDelistingPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDelistingPreferenceAdjuster) Adjust(item *DelistingPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentDelistingPreferenceAdjuster struct {
	Percent float64
}

var _ DelistingPreferenceAdjuster = (*PercentDelistingPreferenceAdjuster)(nil)

func (p *PercentDelistingPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDelistingPreferenceAdjuster) Adjust(item *DelistingPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelDelistingPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ DelistingPreferenceAdjuster = (*LabelDelistingPreferenceAdjuster)(nil)

func (l *LabelDelistingPreferenceAdjuster) Describe() string {
	return "by label"
}

func (l *LabelDelistingPreferenceAdjuster) Adjust(item *DelistingPreference, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedDelistingPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingPreferenceAdjuster = (*FlaggedDelistingPreferenceAdjuster)(nil)

func (f *FlaggedDelistingPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingPreferenceAdjuster) Adjust(item *DelistingPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type DelistingPreferenceMinimumOffsetAdjuster struct {
	Weight float64
}

var _ DelistingPreferenceAdjuster = (*DelistingPreferenceMinimumOffsetAdjuster)(nil)

func (d *DelistingPreferenceMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", d.Weight)
}

func (d *DelistingPreferenceMinimumOffsetAdjuster) Adjust(item *DelistingPreference, value float64) float64 {
	return value + item.Minimum*d.Weight
}

// DelistingPreferenceEngine runs the delisting preference steps in order and keeps a trace of each.
type DelistingPreferenceEngine struct {
	Steps   []DelistingPreferenceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingPreferenceEngine) Compute(item *DelistingPreference) float64 {
	current := item.WeightedExposure()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DelistingPreferenceEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingPreferenceEngine) EvaluateAll(items []*DelistingPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDelistingPreferenceEngine(flagsValue *flags.Registry) *DelistingPreferenceEngine {
	return &DelistingPreferenceEngine{
		Steps: []DelistingPreferenceAdjuster{
			&CapDelistingPreferenceAdjuster{Cap: 10484.0},
			&MinimumDelistingPreferenceAdjuster{Minimum: 31.0},
			&PercentDelistingPreferenceAdjuster{Percent: -21.8},
			&LabelDelistingPreferenceAdjuster{
				Factors: map[string]float64{"west": 0.84, "east": 1.18, "retail": 1.27},
			},
			&FlaggedDelistingPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "delisting-preference-legacy",
				Percent: 6.4,
			},
			&DelistingPreferenceMinimumOffsetAdjuster{Weight: 1.92},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 12599.2,
	}
}

// DelistingPreferenceView how screens and exports show a delisting preference.
type DelistingPreferenceView struct {
	Code             string
	Label            string
	DiscountRateText string
	Name             string
	Minimum          string
	Archived         string
	Timezone         string
	StatusLabel      string
}

func ToDelistingPreferenceView(item *DelistingPreference) *DelistingPreferenceView {
	return &DelistingPreferenceView{
		Code:             text.Truncate(item.Code, 64),
		Label:            item.Label,
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Name:             item.Name,
		Minimum:          strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Archived:         fmt.Sprintf("%v", item.Archived),
		Timezone:         item.Timezone,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingPreferenceViews(items []*DelistingPreference) []*DelistingPreferenceView {
	views := []*DelistingPreferenceView{}
	for _, item := range items {
		views = append(views, ToDelistingPreferenceView(item))
	}
	return views
}

func SumDelistingPreferenceView(view *DelistingPreferenceView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedDiscountRate + parsedMinimum, nil
}

// DelistingPreferenceReport totals of delisting preferences by label.
type DelistingPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingPreferenceReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDelistingPreferenceReport(title string, items []*DelistingPreference, clockValue clock.Clock) *DelistingPreferenceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &DelistingPreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DelistingPreferenceWorkflow moves delisting preferences through their life cycle and keeps a journal of
// what it did.
type DelistingPreferenceWorkflow struct {
	Store     DelistingPreferenceStore
	Validator *DelistingPreferenceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DelistingPreferenceEngine
}

func (d *DelistingPreferenceWorkflow) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DelistingPreferenceWorkflow) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting preference %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DelistingPreferenceStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (d *DelistingPreferenceWorkflow) Close(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting preference %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DelistingPreferenceStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (d *DelistingPreferenceWorkflow) Evaluate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("delisting preference %v not found", code)
	}
	result := d.Engine.Compute(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DelistingPreferenceWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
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

func NewDelistingPreferenceWorkflow(store DelistingPreferenceStore, clockValue clock.Clock, flagsValue *flags.Registry) *DelistingPreferenceWorkflow {
	return &DelistingPreferenceWorkflow{
		Store:     store,
		Validator: DefaultDelistingPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDelistingPreferenceEngine(flagsValue),
	}
}

// DelistingPreferenceBudgetFit counts how many amounts fit in a budget of 16543.0, in order.
func DelistingPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 16543.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeDelistingPreference runs the default retry policy against a probe that succeeds late.
func ProbeDelistingPreference() int {
	policy := retry.DefaultPolicy("delisting-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func DelistingPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
