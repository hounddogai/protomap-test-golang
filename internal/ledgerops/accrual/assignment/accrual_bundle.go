package assignment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualBundleStatus where a accrual bundle is in its life cycle.
type AccrualBundleStatus string

const (
	AccrualBundleStatusIdle     AccrualBundleStatus = "idle"
	AccrualBundleStatusWarming  AccrualBundleStatus = "warming"
	AccrualBundleStatusReady    AccrualBundleStatus = "ready"
	AccrualBundleStatusDraining AccrualBundleStatus = "draining"
	AccrualBundleStatusStopped  AccrualBundleStatus = "stopped"
)

// AccrualBundle is the record of a accrual bundle and its current status.
type AccrualBundle struct {
	Code            string
	Title           string
	Threshold       float64
	StoreID         string
	Cost            float64
	Discount        float64
	Maximum         float64
	DurationMinutes int
	Ratio           float64
	Channel         string
	Summary         string
	Status          AccrualBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualBundle) IsTerminal() bool {
	switch a.Status {
	case AccrualBundleStatusStopped:
		return true
	}
	return false
}

func (a *AccrualBundle) CanMoveTo(next AccrualBundleStatus) bool {
	switch a.Status {
	case AccrualBundleStatusIdle:
		return next == AccrualBundleStatusWarming
	case AccrualBundleStatusWarming:
		return next == AccrualBundleStatusDraining || next == AccrualBundleStatusStopped
	case AccrualBundleStatusReady:
		return next == AccrualBundleStatusDraining
	case AccrualBundleStatusDraining:
		switch next {
		case AccrualBundleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (a *AccrualBundle) MoveTo(next AccrualBundleStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual bundle %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualBundle) Label() string {
	return fmt.Sprintf("%v %v", "accrual bundle", a.Code)
}

func (a *AccrualBundle) ProjectedTotal() float64 {
	return math.Round((a.Ratio-float64(a.DurationMinutes))*100) / 100
}

func (a *AccrualBundle) Copy() *AccrualBundle {
	return &AccrualBundle{
		Code:            a.Code,
		Title:           a.Title,
		Threshold:       a.Threshold,
		StoreID:         a.StoreID,
		Cost:            a.Cost,
		Discount:        a.Discount,
		Maximum:         a.Maximum,
		DurationMinutes: a.DurationMinutes,
		Ratio:           a.Ratio,
		Channel:         a.Channel,
		Summary:         a.Summary,
		Status:          a.Status,
	}
}

func (a *AccrualBundle) GroupKey() string {
	return text.Normalize(a.Channel)
}

// NewAccrualBundle starts a accrual bundle in status idle.
func NewAccrualBundle(code string, title string) *AccrualBundle {
	return &AccrualBundle{
		Code:            code,
		Title:           title,
		Threshold:       0.0,
		StoreID:         "",
		Cost:            0.0,
		Discount:        0.0,
		Maximum:         0.0,
		DurationMinutes: 0,
		Ratio:           0.0,
		Channel:         "",
		Summary:         "",
		Status:          AccrualBundleStatusIdle,
	}
}

// AccrualBundleRule is a rule a accrual bundle must pass. Check returns its problems, or none.
type AccrualBundleRule interface {
	Check(item *AccrualBundle) []string
}

type AccrualBundleThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualBundleRule = (*AccrualBundleThresholdRangeRule)(nil)

func (a *AccrualBundleThresholdRangeRule) Check(item *AccrualBundle) []string {
	value := item.Threshold
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, a.Max))
	}
	return problems
}

type AccrualBundleStoreIDLengthRule struct {
	MaxLength int
}

var _ AccrualBundleRule = (*AccrualBundleStoreIDLengthRule)(nil)

func (a *AccrualBundleStoreIDLengthRule) Check(item *AccrualBundle) []string {
	size := len(item.StoreID)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualBundleDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualBundleRule = (*AccrualBundleDiscountRangeRule)(nil)

func (a *AccrualBundleDiscountRangeRule) Check(item *AccrualBundle) []string {
	value := item.Discount
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AccrualBundleRequiredChannelRule struct {
	Message string
}

var _ AccrualBundleRule = (*AccrualBundleRequiredChannelRule)(nil)

func (a *AccrualBundleRequiredChannelRule) Check(item *AccrualBundle) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualBundleMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualBundleRule = (*AccrualBundleMaximumRangeRule)(nil)

func (a *AccrualBundleMaximumRangeRule) Check(item *AccrualBundle) []string {
	value := item.Maximum
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, a.Max))
	}
	return problems
}

// AccrualBundleValidator runs every rule of a accrual bundle.
type AccrualBundleValidator struct {
	Rules []AccrualBundleRule
}

func (a *AccrualBundleValidator) Validate(item *AccrualBundle) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualBundleValidator) RequireValid(item *AccrualBundle) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualBundleValidator) ValidateAll(items []*AccrualBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualBundleValidator() *AccrualBundleValidator {
	return &AccrualBundleValidator{
		Rules: []AccrualBundleRule{
			&AccrualBundleThresholdRangeRule{Min: 9.5, Max: 2176.2},
			&AccrualBundleStoreIDLengthRule{MaxLength: 255},
			&AccrualBundleDiscountRangeRule{Min: 10.0, Max: 1592.8},
			&AccrualBundleRequiredChannelRule{Message: "accrual bundle needs this field"},
			&AccrualBundleMaximumRangeRule{Min: 6.6, Max: 3044.1},
		},
	}
}

// AccrualBundleStore keeps accrual bundles by code.
type AccrualBundleStore interface {
	Find(code string) (*AccrualBundle, bool)
	Save(item *AccrualBundle)
	Remove(code string) bool
	List() []*AccrualBundle
}

// MemoryAccrualBundleStore keeps records in memory, in the order they were first saved.
type MemoryAccrualBundleStore struct {
	Items map[string]*AccrualBundle
	Order []string
}

var _ AccrualBundleStore = (*MemoryAccrualBundleStore)(nil)

func (m *MemoryAccrualBundleStore) Find(code string) (*AccrualBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualBundleStore) Save(item *AccrualBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualBundleStore) Remove(code string) bool {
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

func (m *MemoryAccrualBundleStore) List() []*AccrualBundle {
	out := []*AccrualBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualBundleStore() AccrualBundleStore {
	return &MemoryAccrualBundleStore{Items: map[string]*AccrualBundle{}, Order: []string{}}
}

// CachedAccrualBundleStore serves reads from a short-lived cache in front of another store.
type CachedAccrualBundleStore struct {
	Inner  AccrualBundleStore
	Cache  *cache.TTLCache[*AccrualBundle]
	Hits   int
	Misses int
}

var _ AccrualBundleStore = (*CachedAccrualBundleStore)(nil)

func (c *CachedAccrualBundleStore) Find(code string) (*AccrualBundle, bool) {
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

func (c *CachedAccrualBundleStore) Save(item *AccrualBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualBundleStore) List() []*AccrualBundle {
	return c.Inner.List()
}

func NewCachedAccrualBundleStore(inner AccrualBundleStore, ttl int, clockValue clock.Clock) AccrualBundleStore {
	return &CachedAccrualBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualBundle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualBundleQuery selects accrual bundles. Empty fields match all.
type AccrualBundleQuery struct {
	Channel    string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (a *AccrualBundleQuery) Matches(item *AccrualBundle) bool {
	if a.Channel != "" && text.Normalize(item.Channel) != text.Normalize(a.Channel) {
		return false
	}
	if item.Maximum < a.MinMaximum {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualBundleQuery) Apply(items []*AccrualBundle) []*AccrualBundle {
	matched := collections.Filter(items, func(candidate *AccrualBundle) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualBundles(store AccrualBundleStore, query *AccrualBundleQuery) []*AccrualBundle {
	return query.Apply(store.List())
}

// AccrualBundleModifier is one step of the accrual bundle calculation.
type AccrualBundleModifier interface {
	Describe() string
	Adjust(item *AccrualBundle, value float64) float64
}

type ChannelAccrualBundleAdjuster struct {
	Factors map[string]float64
}

var _ AccrualBundleModifier = (*ChannelAccrualBundleAdjuster)(nil)

func (c *ChannelAccrualBundleAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelAccrualBundleAdjuster) Adjust(item *AccrualBundle, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedAccrualBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AccrualBundleModifier = (*FlaggedAccrualBundleAdjuster)(nil)

func (f *FlaggedAccrualBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAccrualBundleAdjuster) Adjust(item *AccrualBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingAccrualBundleAdjuster struct {
	Step float64
}

var _ AccrualBundleModifier = (*RoundingAccrualBundleAdjuster)(nil)

func (r *RoundingAccrualBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAccrualBundleAdjuster) Adjust(item *AccrualBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// AccrualBundleEngine runs the accrual bundle steps in order and keeps a trace of each.
type AccrualBundleEngine struct {
	Steps   []AccrualBundleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualBundleEngine) Evaluate(item *AccrualBundle) float64 {
	current := item.ProjectedTotal()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AccrualBundleEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualBundleEngine) EvaluateAll(items []*AccrualBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAccrualBundleEngine(flagsValue *flags.Registry) *AccrualBundleEngine {
	return &AccrualBundleEngine{
		Steps: []AccrualBundleModifier{
			&ChannelAccrualBundleAdjuster{
				Factors: map[string]float64{"north": 0.88, "east": 1.05, "online": 1.1},
			},
			&FlaggedAccrualBundleAdjuster{Flags: flagsValue, Flag: "accrual-bundle-fallback", Percent: 2.2},
			&RoundingAccrualBundleAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 84414.8,
	}
}

// AccrualBundleView how screens and exports show a accrual bundle.
type AccrualBundleView struct {
	CodeText        string
	Title           string
	Threshold       string
	StoreID         string
	Cost            string
	Discount        string
	Maximum         string
	DurationMinutes string
	Ratio           string
	Channel         string
	SummaryText     string
	StatusLabel     string
}

func ToAccrualBundleView(item *AccrualBundle) *AccrualBundleView {
	return &AccrualBundleView{
		CodeText:        item.Code,
		Title:           item.Title,
		Threshold:       strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StoreID:         item.StoreID,
		Cost:            strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Discount:        strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Maximum:         strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Ratio:           strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Channel:         item.Channel,
		SummaryText:     item.Summary,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualBundleViews(items []*AccrualBundle) []*AccrualBundleView {
	views := []*AccrualBundleView{}
	for _, item := range items {
		views = append(views, ToAccrualBundleView(item))
	}
	return views
}

func SumAccrualBundleView(view *AccrualBundleView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedThreshold + parsedCost + parsedDiscount, nil
}

// AccrualBundleReport totals of accrual bundles by channel.
type AccrualBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualBundleReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAccrualBundleReport(title string, items []*AccrualBundle, clockValue clock.Clock) *AccrualBundleReport {
	groups := collections.GroupBy(items, func(entry *AccrualBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AccrualBundle) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &AccrualBundleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// AccrualBundleWorkflow moves accrual bundles through their life cycle and keeps a journal of what it did.
type AccrualBundleWorkflow struct {
	Store     AccrualBundleStore
	Validator *AccrualBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AccrualBundleEngine
}

func (a *AccrualBundleWorkflow) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AccrualBundleWorkflow) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual bundle %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AccrualBundleStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (a *AccrualBundleWorkflow) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual bundle %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AccrualBundleStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (a *AccrualBundleWorkflow) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("accrual bundle %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AccrualBundleWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAccrualBundleWorkflow(store AccrualBundleStore, clockValue clock.Clock, flagsValue *flags.Registry) *AccrualBundleWorkflow {
	return &AccrualBundleWorkflow{
		Store:     store,
		Validator: DefaultAccrualBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAccrualBundleEngine(flagsValue),
	}
}

// ClassifyAccrualBundle names the band a accrual bundle score falls in.
func ClassifyAccrualBundle(score float64) string {
	if score < 6.8 {
		return "watch"
	}
	if score < 64.1 {
		return "critical"
	}
	return "high"
}

// AccrualBundleBudgetFit counts how many amounts fit in a budget of 67321.0, in order.
func AccrualBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 67321.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeAccrualBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
