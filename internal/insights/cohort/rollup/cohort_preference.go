package rollup

import (
	"fmt"
	"maps"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CohortPreferenceStatus where a cohort preference is in its life cycle.
type CohortPreferenceStatus string

const (
	CohortPreferenceStatusCreated   CohortPreferenceStatus = "created"
	CohortPreferenceStatusValidated CohortPreferenceStatus = "validated"
	CohortPreferenceStatusPublished CohortPreferenceStatus = "published"
	CohortPreferenceStatusRetired   CohortPreferenceStatus = "retired"
)

// CohortPreference is one cohort preference, with what the planners need to act on it.
type CohortPreference struct {
	Code      string
	Label     string
	Threshold float64
	Margin    float64
	Cost      float64
	Visible   bool
	StartsAt  int
	Phone     string
	ShelfCode string
	Reviewer  string
	Status    CohortPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortPreference) IsTerminal() bool {
	switch c.Status {
	case CohortPreferenceStatusRetired:
		return true
	}
	return false
}

func (c *CohortPreference) CanMoveTo(next CohortPreferenceStatus) bool {
	switch c.Status {
	case CohortPreferenceStatusCreated:
		return next == CohortPreferenceStatusValidated
	case CohortPreferenceStatusValidated:
		switch next {
		case CohortPreferenceStatusRetired:
			return true
		}
		return false
	case CohortPreferenceStatusPublished:
		switch next {
		case CohortPreferenceStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CohortPreference) MoveTo(next CohortPreferenceStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort preference %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *CohortPreference) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *CohortPreference) WeightedValue() float64 {
	return math.Round((c.Margin+c.Threshold)*100) / 100
}

func (c *CohortPreference) Copy() *CohortPreference {
	return &CohortPreference{
		Code:      c.Code,
		Label:     c.Label,
		Threshold: c.Threshold,
		Margin:    c.Margin,
		Cost:      c.Cost,
		Visible:   c.Visible,
		StartsAt:  c.StartsAt,
		Phone:     c.Phone,
		ShelfCode: c.ShelfCode,
		Reviewer:  c.Reviewer,
		Status:    c.Status,
	}
}

func (c *CohortPreference) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCohortPreference starts a cohort preference in status created.
func NewCohortPreference(code string, label string) *CohortPreference {
	return &CohortPreference{
		Code:      code,
		Label:     label,
		Threshold: 0.0,
		Margin:    0.0,
		Cost:      0.0,
		Visible:   false,
		StartsAt:  0,
		Phone:     "",
		ShelfCode: "",
		Reviewer:  "",
		Status:    CohortPreferenceStatusCreated,
	}
}

// CohortPreferenceRule is a rule a cohort preference must pass. Check returns its problems, or none.
type CohortPreferenceRule interface {
	Check(item *CohortPreference) []string
}

type CohortPreferenceVisibleGuardRule struct {
	Limit float64
}

var _ CohortPreferenceRule = (*CohortPreferenceVisibleGuardRule)(nil)

func (c *CohortPreferenceVisibleGuardRule) Check(item *CohortPreference) []string {
	if item.Visible && item.Threshold > c.Limit {
		return []string{fmt.Sprintf("threshold %v exceeds %v while visible", item.Threshold, c.Limit)}
	}
	return []string{}
}

type CohortPreferenceCostRangeRule struct {
	Min float64
	Max float64
}

var _ CohortPreferenceRule = (*CohortPreferenceCostRangeRule)(nil)

func (c *CohortPreferenceCostRangeRule) Check(item *CohortPreference) []string {
	value := item.Cost
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, c.Max))
	}
	return problems
}

type CohortPreferenceAllowedReviewerRule struct {
	Allowed []string
}

var _ CohortPreferenceRule = (*CohortPreferenceAllowedReviewerRule)(nil)

func (c *CohortPreferenceAllowedReviewerRule) Check(item *CohortPreference) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is above maximum", item.Reviewer)}
	}
	return []string{}
}

type CohortPreferenceLabelLengthRule struct {
	MaxLength int
}

var _ CohortPreferenceRule = (*CohortPreferenceLabelLengthRule)(nil)

func (c *CohortPreferenceLabelLengthRule) Check(item *CohortPreference) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CohortPreferenceValidator runs every rule of a cohort preference.
type CohortPreferenceValidator struct {
	Rules []CohortPreferenceRule
}

func (c *CohortPreferenceValidator) Validate(item *CohortPreference) []string {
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

func (c *CohortPreferenceValidator) RequireValid(item *CohortPreference) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortPreferenceValidator) ValidateAll(items []*CohortPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortPreferenceValidator() *CohortPreferenceValidator {
	return &CohortPreferenceValidator{
		Rules: []CohortPreferenceRule{
			&CohortPreferenceVisibleGuardRule{Limit: 2.4},
			&CohortPreferenceCostRangeRule{Min: 9.5, Max: 3099.6},
			&CohortPreferenceAllowedReviewerRule{Allowed: []string{"default", "strict"}},
			&CohortPreferenceLabelLengthRule{MaxLength: 32},
		},
	}
}

// CohortPreferenceStore keeps cohort preferences by code.
type CohortPreferenceStore interface {
	Find(code string) (*CohortPreference, bool)
	Save(item *CohortPreference)
	Remove(code string) bool
	List() []*CohortPreference
}

// MemoryCohortPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryCohortPreferenceStore struct {
	Items map[string]*CohortPreference
	Order []string
}

var _ CohortPreferenceStore = (*MemoryCohortPreferenceStore)(nil)

func (m *MemoryCohortPreferenceStore) Find(code string) (*CohortPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortPreferenceStore) Save(item *CohortPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortPreferenceStore) Remove(code string) bool {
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

func (m *MemoryCohortPreferenceStore) List() []*CohortPreference {
	out := []*CohortPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortPreferenceStore() CohortPreferenceStore {
	return &MemoryCohortPreferenceStore{Items: map[string]*CohortPreference{}, Order: []string{}}
}

// CachedCohortPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedCohortPreferenceStore struct {
	Inner  CohortPreferenceStore
	Cache  *cache.TTLCache[*CohortPreference]
	Hits   int
	Misses int
}

var _ CohortPreferenceStore = (*CachedCohortPreferenceStore)(nil)

func (c *CachedCohortPreferenceStore) Find(code string) (*CohortPreference, bool) {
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

func (c *CachedCohortPreferenceStore) Save(item *CohortPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortPreferenceStore) List() []*CohortPreference {
	return c.Inner.List()
}

func NewCachedCohortPreferenceStore(inner CohortPreferenceStore, ttl int, clockValue clock.Clock) CohortPreferenceStore {
	return &CachedCohortPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortPreference](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortPreferenceQuery selects cohort preferences. Empty fields match all.
type CohortPreferenceQuery struct {
	Label     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (c *CohortPreferenceQuery) Matches(item *CohortPreference) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Margin < c.MinMargin {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortPreferenceQuery) Apply(items []*CohortPreference) []*CohortPreference {
	matched := collections.Filter(items, func(candidate *CohortPreference) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortPreferences(store CohortPreferenceStore, query *CohortPreferenceQuery) []*CohortPreference {
	return query.Apply(store.List())
}

// CohortPreferenceModifier is one step of the cohort preference calculation.
type CohortPreferenceModifier interface {
	Describe() string
	Adjust(item *CohortPreference, value float64) float64
}

type CohortPreferenceStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ CohortPreferenceModifier = (*CohortPreferenceStartsAtOffsetAdjuster)(nil)

func (c *CohortPreferenceStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", c.Weight)
}

func (c *CohortPreferenceStartsAtOffsetAdjuster) Adjust(item *CohortPreference, value float64) float64 {
	return value + float64(item.StartsAt)*c.Weight
}

type FlaggedCohortPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CohortPreferenceModifier = (*FlaggedCohortPreferenceAdjuster)(nil)

func (f *FlaggedCohortPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCohortPreferenceAdjuster) Adjust(item *CohortPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelCohortPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ CohortPreferenceModifier = (*LabelCohortPreferenceAdjuster)(nil)

func (l *LabelCohortPreferenceAdjuster) Describe() string {
	return "by label"
}

func (l *LabelCohortPreferenceAdjuster) Adjust(item *CohortPreference, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CohortPreferenceEngine runs the cohort preference steps in order and keeps a trace of each.
type CohortPreferenceEngine struct {
	Steps   []CohortPreferenceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortPreferenceEngine) Price(item *CohortPreference) float64 {
	current := item.WeightedValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CohortPreferenceEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortPreferenceEngine) EvaluateAll(items []*CohortPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCohortPreferenceEngine(flagsValue *flags.Registry) *CohortPreferenceEngine {
	return &CohortPreferenceEngine{
		Steps: []CohortPreferenceModifier{
			&CohortPreferenceStartsAtOffsetAdjuster{Weight: 1.19},
			&FlaggedCohortPreferenceAdjuster{Flags: flagsValue, Flag: "cohort-preference-pending", Percent: 3.3},
			&LabelCohortPreferenceAdjuster{Factors: map[string]float64{"central": 0.9}},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 51879.3,
	}
}

// CohortPreferenceView how screens and exports show a cohort preference.
type CohortPreferenceView struct {
	Code         string
	LabelText    string
	Threshold    string
	MarginText   string
	CostText     string
	VisibleText  string
	StartsAt     string
	PhoneText    string
	ShelfCode    string
	ReviewerText string
	StatusLabel  string
}

func ToCohortPreferenceView(item *CohortPreference) *CohortPreferenceView {
	return &CohortPreferenceView{
		Code:         item.Code,
		LabelText:    text.Truncate(item.Label, 64),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		MarginText:   strconv.FormatFloat(item.Margin, 'f', 2, 64),
		CostText:     strconv.FormatFloat(item.Cost, 'f', 2, 64),
		VisibleText:  fmt.Sprintf("%v", item.Visible),
		StartsAt:     strconv.Itoa(item.StartsAt),
		PhoneText:    item.Phone,
		ShelfCode:    item.ShelfCode,
		ReviewerText: item.Reviewer,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCohortPreferenceViews(items []*CohortPreference) []*CohortPreferenceView {
	views := []*CohortPreferenceView{}
	for _, item := range items {
		views = append(views, ToCohortPreferenceView(item))
	}
	return views
}

func SumCohortPreferenceView(view *CohortPreferenceView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedThreshold + parsedMargin + parsedCost, nil
}

// CohortPreferenceReport totals of cohort preferences by label.
type CohortPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CohortPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CohortPreferenceReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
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

func BuildCohortPreferenceReport(title string, items []*CohortPreference, clockValue clock.Clock) *CohortPreferenceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &CohortPreferenceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CohortPreferenceDesk moves cohort preferences through their life cycle and keeps a journal of what it did.
type CohortPreferenceDesk struct {
	Store     CohortPreferenceStore
	Validator *CohortPreferenceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CohortPreferenceEngine
}

func (c *CohortPreferenceDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CohortPreferenceDesk) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort preference %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CohortPreferenceStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *CohortPreferenceDesk) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort preference %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CohortPreferenceStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *CohortPreferenceDesk) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cohort preference %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CohortPreferenceDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewCohortPreferenceDesk(store CohortPreferenceStore, clockValue clock.Clock, flagsValue *flags.Registry) *CohortPreferenceDesk {
	return &CohortPreferenceDesk{
		Store:     store,
		Validator: DefaultCohortPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCohortPreferenceEngine(flagsValue),
	}
}

func CohortPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func CohortPreferenceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.65
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func CohortPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeCohortPreferenceCode puts a cohort preference code in its canonical CP- form.
func NormalizeCohortPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CP-") {
		return clean
	}
	return fmt.Sprintf("CP-%v", strings.ReplaceAll(clean, " ", "-"))
}
