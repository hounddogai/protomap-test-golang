package adjustment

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

// RegionalChurnMilestoneStatus where a regional churn milestone is in its life cycle.
type RegionalChurnMilestoneStatus string

const (
	RegionalChurnMilestoneStatusOpen     RegionalChurnMilestoneStatus = "open"
	RegionalChurnMilestoneStatusInReview RegionalChurnMilestoneStatus = "in_review"
	RegionalChurnMilestoneStatusResolved RegionalChurnMilestoneStatus = "resolved"
	RegionalChurnMilestoneStatusReopened RegionalChurnMilestoneStatus = "reopened"
	RegionalChurnMilestoneStatusArchived RegionalChurnMilestoneStatus = "archived"
)

// RegionalChurnMilestone is one regional churn milestone, with what the planners need to act on it.
type RegionalChurnMilestone struct {
	Code      string
	Name      string
	GraceDays int
	PromoCode string
	Score     float64
	Version   int
	Status    RegionalChurnMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalChurnMilestone) IsTerminal() bool {
	switch r.Status {
	case RegionalChurnMilestoneStatusArchived:
		return true
	}
	return false
}

func (r *RegionalChurnMilestone) CanMoveTo(next RegionalChurnMilestoneStatus) bool {
	switch r.Status {
	case RegionalChurnMilestoneStatusOpen:
		return next == RegionalChurnMilestoneStatusResolved || next == RegionalChurnMilestoneStatusReopened
	case RegionalChurnMilestoneStatusInReview:
		return next == RegionalChurnMilestoneStatusArchived
	case RegionalChurnMilestoneStatusResolved:
		switch next {
		case RegionalChurnMilestoneStatusReopened, RegionalChurnMilestoneStatusArchived:
			return true
		}
		return false
	case RegionalChurnMilestoneStatusReopened:
		return next == RegionalChurnMilestoneStatusArchived
	}
	return false
}

func (r *RegionalChurnMilestone) MoveTo(next RegionalChurnMilestoneStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional churn milestone %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Version += 1
	return nil
}

func (r *RegionalChurnMilestone) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Name)
}

func (r *RegionalChurnMilestone) ProjectedValue() float64 {
	return math.Round((r.Score+float64(r.Version))*100) / 100
}

func (r *RegionalChurnMilestone) Copy() *RegionalChurnMilestone {
	return &RegionalChurnMilestone{
		Code:      r.Code,
		Name:      r.Name,
		GraceDays: r.GraceDays,
		PromoCode: r.PromoCode,
		Score:     r.Score,
		Version:   r.Version,
		Status:    r.Status,
	}
}

func (r *RegionalChurnMilestone) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRegionalChurnMilestone starts a regional churn milestone in status open.
func NewRegionalChurnMilestone(code string, name string) *RegionalChurnMilestone {
	return &RegionalChurnMilestone{
		Code:      code,
		Name:      name,
		GraceDays: 0,
		PromoCode: "",
		Score:     0.0,
		Version:   0,
		Status:    RegionalChurnMilestoneStatusOpen,
	}
}

// RegionalChurnMilestoneRule is a rule a regional churn milestone must pass. Check returns its problems, or
// none.
type RegionalChurnMilestoneRule interface {
	Check(item *RegionalChurnMilestone) []string
}

type RegionalChurnMilestoneAllowedNameRule struct {
	Allowed []string
}

var _ RegionalChurnMilestoneRule = (*RegionalChurnMilestoneAllowedNameRule)(nil)

func (r *RegionalChurnMilestoneAllowedNameRule) Check(item *RegionalChurnMilestone) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is blocked", item.Name)}
	}
	return []string{}
}

type RegionalChurnMilestoneRequiredPromoCodeRule struct {
	Message string
}

var _ RegionalChurnMilestoneRule = (*RegionalChurnMilestoneRequiredPromoCodeRule)(nil)

func (r *RegionalChurnMilestoneRequiredPromoCodeRule) Check(item *RegionalChurnMilestone) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalChurnMilestoneGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ RegionalChurnMilestoneRule = (*RegionalChurnMilestoneGraceDaysRangeRule)(nil)

func (r *RegionalChurnMilestoneGraceDaysRangeRule) Check(item *RegionalChurnMilestone) []string {
	value := item.GraceDays
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalChurnMilestoneVersionRangeRule struct {
	Min int
	Max int
}

var _ RegionalChurnMilestoneRule = (*RegionalChurnMilestoneVersionRangeRule)(nil)

func (r *RegionalChurnMilestoneVersionRangeRule) Check(item *RegionalChurnMilestone) []string {
	value := item.Version
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalChurnMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ RegionalChurnMilestoneRule = (*RegionalChurnMilestoneCodeLengthRule)(nil)

func (r *RegionalChurnMilestoneCodeLengthRule) Check(item *RegionalChurnMilestone) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalChurnMilestoneRequiredCodeRule struct {
	Message string
}

var _ RegionalChurnMilestoneRule = (*RegionalChurnMilestoneRequiredCodeRule)(nil)

func (r *RegionalChurnMilestoneRequiredCodeRule) Check(item *RegionalChurnMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RegionalChurnMilestoneValidator runs every rule of a regional churn milestone.
type RegionalChurnMilestoneValidator struct {
	Rules []RegionalChurnMilestoneRule
}

func (r *RegionalChurnMilestoneValidator) Validate(item *RegionalChurnMilestone) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalChurnMilestoneValidator) RequireValid(item *RegionalChurnMilestone) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalChurnMilestoneValidator) ValidateAll(items []*RegionalChurnMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalChurnMilestoneValidator() *RegionalChurnMilestoneValidator {
	return &RegionalChurnMilestoneValidator{
		Rules: []RegionalChurnMilestoneRule{
			&RegionalChurnMilestoneAllowedNameRule{Allowed: []string{"fallback"}},
			&RegionalChurnMilestoneRequiredPromoCodeRule{Message: "regional churn milestone needs a value"},
			&RegionalChurnMilestoneGraceDaysRangeRule{Min: 32, Max: 64},
			&RegionalChurnMilestoneVersionRangeRule{Min: 16, Max: 80},
			&RegionalChurnMilestoneCodeLengthRule{MaxLength: 120},
			&RegionalChurnMilestoneRequiredCodeRule{Message: "regional churn milestone needs an entry"},
		},
	}
}

// RegionalChurnMilestoneStore keeps regional churn milestones by code.
type RegionalChurnMilestoneStore interface {
	Find(code string) (*RegionalChurnMilestone, bool)
	Save(item *RegionalChurnMilestone)
	Remove(code string) bool
	List() []*RegionalChurnMilestone
}

// MemoryRegionalChurnMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryRegionalChurnMilestoneStore struct {
	Items map[string]*RegionalChurnMilestone
	Order []string
}

var _ RegionalChurnMilestoneStore = (*MemoryRegionalChurnMilestoneStore)(nil)

func (m *MemoryRegionalChurnMilestoneStore) Find(code string) (*RegionalChurnMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalChurnMilestoneStore) Save(item *RegionalChurnMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalChurnMilestoneStore) Remove(code string) bool {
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

func (m *MemoryRegionalChurnMilestoneStore) List() []*RegionalChurnMilestone {
	out := []*RegionalChurnMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalChurnMilestoneStore() RegionalChurnMilestoneStore {
	return &MemoryRegionalChurnMilestoneStore{Items: map[string]*RegionalChurnMilestone{}, Order: []string{}}
}

// CachedRegionalChurnMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedRegionalChurnMilestoneStore struct {
	Inner  RegionalChurnMilestoneStore
	Cache  *cache.TTLCache[*RegionalChurnMilestone]
	Hits   int
	Misses int
}

var _ RegionalChurnMilestoneStore = (*CachedRegionalChurnMilestoneStore)(nil)

func (c *CachedRegionalChurnMilestoneStore) Find(code string) (*RegionalChurnMilestone, bool) {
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

func (c *CachedRegionalChurnMilestoneStore) Save(item *RegionalChurnMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalChurnMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalChurnMilestoneStore) List() []*RegionalChurnMilestone {
	return c.Inner.List()
}

func NewCachedRegionalChurnMilestoneStore(inner RegionalChurnMilestoneStore, ttl int, clockValue clock.Clock) RegionalChurnMilestoneStore {
	return &CachedRegionalChurnMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalChurnMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalChurnMilestoneQuery selects regional churn milestones. Empty fields match all.
type RegionalChurnMilestoneQuery struct {
	Name       string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (r *RegionalChurnMilestoneQuery) Matches(item *RegionalChurnMilestone) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.Version < r.MinVersion {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalChurnMilestoneQuery) Apply(items []*RegionalChurnMilestone) []*RegionalChurnMilestone {
	matched := collections.Filter(items, func(candidate *RegionalChurnMilestone) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalChurnMilestones(store RegionalChurnMilestoneStore, query *RegionalChurnMilestoneQuery) []*RegionalChurnMilestone {
	return query.Apply(store.List())
}

// RegionalChurnMilestoneAdjuster is one step of the regional churn milestone calculation.
type RegionalChurnMilestoneAdjuster interface {
	Describe() string
	Adjust(item *RegionalChurnMilestone, value float64) float64
}

type RoundingRegionalChurnMilestoneAdjuster struct {
	Step float64
}

var _ RegionalChurnMilestoneAdjuster = (*RoundingRegionalChurnMilestoneAdjuster)(nil)

func (r *RoundingRegionalChurnMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalChurnMilestoneAdjuster) Adjust(item *RegionalChurnMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentRegionalChurnMilestoneAdjuster struct {
	Percent float64
}

var _ RegionalChurnMilestoneAdjuster = (*PercentRegionalChurnMilestoneAdjuster)(nil)

func (p *PercentRegionalChurnMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalChurnMilestoneAdjuster) Adjust(item *RegionalChurnMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredRegionalChurnMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalChurnMilestoneAdjuster = (*TieredRegionalChurnMilestoneAdjuster)(nil)

func (trcma *TieredRegionalChurnMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trcma.Bounds))
}

func (trcma *TieredRegionalChurnMilestoneAdjuster) Adjust(item *RegionalChurnMilestone, value float64) float64 {
	for index := range len(trcma.Bounds) {
		if value <= trcma.Bounds[index] && index < len(trcma.Rates) {
			return value * trcma.Rates[index]
		}
	}
	return value
}

// RegionalChurnMilestoneEngine runs the regional churn milestone steps in order and keeps a trace of each.
type RegionalChurnMilestoneEngine struct {
	Steps   []RegionalChurnMilestoneAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalChurnMilestoneEngine) Price(item *RegionalChurnMilestone) float64 {
	current := item.ProjectedValue()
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

func (r *RegionalChurnMilestoneEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalChurnMilestoneEngine) EvaluateAll(items []*RegionalChurnMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRegionalChurnMilestoneEngine() *RegionalChurnMilestoneEngine {
	return &RegionalChurnMilestoneEngine{
		Steps: []RegionalChurnMilestoneAdjuster{
			&RoundingRegionalChurnMilestoneAdjuster{Step: 0.5},
			&PercentRegionalChurnMilestoneAdjuster{Percent: -13.7},
			&TieredRegionalChurnMilestoneAdjuster{
				Bounds: []float64{1961.0, 6763.0, 9235.0},
				Rates:  []float64{0.95, 0.96, 0.95},
			},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 67331.4,
	}
}

// RegionalChurnMilestoneView how screens and exports show a regional churn milestone.
type RegionalChurnMilestoneView struct {
	Code        string
	Name        string
	GraceDays   string
	PromoCode   string
	Score       string
	Version     string
	StatusLabel string
}

func ToRegionalChurnMilestoneView(item *RegionalChurnMilestone) *RegionalChurnMilestoneView {
	return &RegionalChurnMilestoneView{
		Code:        item.Code,
		Name:        item.Name,
		GraceDays:   strconv.Itoa(item.GraceDays),
		PromoCode:   item.PromoCode,
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		Version:     strconv.Itoa(item.Version),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalChurnMilestoneViews(items []*RegionalChurnMilestone) []*RegionalChurnMilestoneView {
	views := []*RegionalChurnMilestoneView{}
	for _, item := range items {
		views = append(views, ToRegionalChurnMilestoneView(item))
	}
	return views
}

func SumRegionalChurnMilestoneView(view *RegionalChurnMilestoneView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedGraceDays) + parsedScore + float64(parsedVersion), nil
}

// RegionalChurnMilestoneReport totals of regional churn milestones by name.
type RegionalChurnMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalChurnMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalChurnMilestoneReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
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

func BuildRegionalChurnMilestoneReport(title string, items []*RegionalChurnMilestone, clockValue clock.Clock) *RegionalChurnMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &RegionalChurnMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RegionalChurnMilestoneService moves regional churn milestones through their life cycle and keeps a journal
// of what it did.
type RegionalChurnMilestoneService struct {
	Store     RegionalChurnMilestoneStore
	Validator *RegionalChurnMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RegionalChurnMilestoneEngine
}

func (r *RegionalChurnMilestoneService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalChurnMilestoneService) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional churn milestone %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalChurnMilestoneStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (r *RegionalChurnMilestoneService) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional churn milestone %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalChurnMilestoneStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (r *RegionalChurnMilestoneService) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("regional churn milestone %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RegionalChurnMilestoneService) ReviewStale(cutoff int) int {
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

func NewRegionalChurnMilestoneService(store RegionalChurnMilestoneStore, clockValue clock.Clock) *RegionalChurnMilestoneService {
	return &RegionalChurnMilestoneService{
		Store:     store,
		Validator: DefaultRegionalChurnMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRegionalChurnMilestoneEngine(),
	}
}

// ProbeRegionalChurnMilestone runs the default retry policy against a probe that succeeds late.
func ProbeRegionalChurnMilestone() int {
	policy := retry.DefaultPolicy("regional-churn-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyRegionalChurnMilestone names the band a regional churn milestone score falls in.
func ClassifyRegionalChurnMilestone(score float64) string {
	if score < 21.8 {
		return "low"
	}
	if score < 25.9 {
		return "elevated"
	}
	if score < 63.7 {
		return "watch"
	}
	if score < 64.5 {
		return "critical"
	}
	return "high"
}

func RegionalChurnMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.31
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeRegionalChurnMilestoneLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
