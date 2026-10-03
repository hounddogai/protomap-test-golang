package forecast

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationMilestoneStatus where a reconciliation milestone is in its life cycle.
type ReconciliationMilestoneStatus string

const (
	ReconciliationMilestoneStatusDraft     ReconciliationMilestoneStatus = "draft"
	ReconciliationMilestoneStatusPending   ReconciliationMilestoneStatus = "pending"
	ReconciliationMilestoneStatusActive    ReconciliationMilestoneStatus = "active"
	ReconciliationMilestoneStatusSuspended ReconciliationMilestoneStatus = "suspended"
	ReconciliationMilestoneStatusClosed    ReconciliationMilestoneStatus = "closed"
)

// ReconciliationMilestone is the record of a reconciliation milestone and its current status.
type ReconciliationMilestone struct {
	Code       string
	Title      string
	CreatedAt  int
	Region     string
	Phone      string
	MarginRate float64
	Visible    bool
	Archived   bool
	GraceDays  int
	Channel    string
	Status     ReconciliationMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationMilestone) IsTerminal() bool {
	switch r.Status {
	case ReconciliationMilestoneStatusClosed:
		return true
	}
	return false
}

func (r *ReconciliationMilestone) CanMoveTo(next ReconciliationMilestoneStatus) bool {
	switch r.Status {
	case ReconciliationMilestoneStatusDraft:
		return next == ReconciliationMilestoneStatusPending || next == ReconciliationMilestoneStatusActive
	case ReconciliationMilestoneStatusPending:
		switch next {
		case ReconciliationMilestoneStatusActive, ReconciliationMilestoneStatusClosed:
			return true
		}
		return false
	case ReconciliationMilestoneStatusActive:
		switch next {
		case ReconciliationMilestoneStatusClosed:
			return true
		}
		return false
	case ReconciliationMilestoneStatusSuspended:
		switch next {
		case ReconciliationMilestoneStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationMilestone) MoveTo(next ReconciliationMilestoneStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation milestone %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.CreatedAt = int(time.Now().Unix())
	return nil
}

func (r *ReconciliationMilestone) Label() string {
	return fmt.Sprintf("%v %v", "reconciliation milestone", r.Code)
}

func (r *ReconciliationMilestone) ProjectedTotal() float64 {
	return math.Round((float64(r.CreatedAt)+r.MarginRate)*100) / 100
}

func (r *ReconciliationMilestone) Copy() *ReconciliationMilestone {
	return &ReconciliationMilestone{
		Code:       r.Code,
		Title:      r.Title,
		CreatedAt:  r.CreatedAt,
		Region:     r.Region,
		Phone:      r.Phone,
		MarginRate: r.MarginRate,
		Visible:    r.Visible,
		Archived:   r.Archived,
		GraceDays:  r.GraceDays,
		Channel:    r.Channel,
		Status:     r.Status,
	}
}

func (r *ReconciliationMilestone) GroupKey() string {
	return text.Normalize(r.Region)
}

// NewReconciliationMilestone starts a reconciliation milestone in status draft.
func NewReconciliationMilestone(code string, title string) *ReconciliationMilestone {
	return &ReconciliationMilestone{
		Code:       code,
		Title:      title,
		CreatedAt:  0,
		Region:     "",
		Phone:      "",
		MarginRate: 0.0,
		Visible:    false,
		Archived:   false,
		GraceDays:  0,
		Channel:    "",
		Status:     ReconciliationMilestoneStatusDraft,
	}
}

// ReconciliationMilestoneRule is a rule a reconciliation milestone must pass. Check returns its problems, or
// none.
type ReconciliationMilestoneRule interface {
	Check(item *ReconciliationMilestone) []string
}

type ReconciliationMilestoneCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ ReconciliationMilestoneRule = (*ReconciliationMilestoneCreatedAtRangeRule)(nil)

func (r *ReconciliationMilestoneCreatedAtRangeRule) Check(item *ReconciliationMilestone) []string {
	value := item.CreatedAt
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type ReconciliationMilestoneVisibleGuardRule struct {
	Limit int
}

var _ ReconciliationMilestoneRule = (*ReconciliationMilestoneVisibleGuardRule)(nil)

func (r *ReconciliationMilestoneVisibleGuardRule) Check(item *ReconciliationMilestone) []string {
	if item.Visible && item.CreatedAt > r.Limit {
		return []string{fmt.Sprintf("created at %v exceeds %v while visible", item.CreatedAt, r.Limit)}
	}
	return []string{}
}

type ReconciliationMilestoneRequiredPhoneRule struct {
	Message string
}

var _ ReconciliationMilestoneRule = (*ReconciliationMilestoneRequiredPhoneRule)(nil)

func (r *ReconciliationMilestoneRequiredPhoneRule) Check(item *ReconciliationMilestone) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// ReconciliationMilestoneValidator runs every rule of a reconciliation milestone.
type ReconciliationMilestoneValidator struct {
	Rules []ReconciliationMilestoneRule
}

func (r *ReconciliationMilestoneValidator) Validate(item *ReconciliationMilestone) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *ReconciliationMilestoneValidator) RequireValid(item *ReconciliationMilestone) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationMilestoneValidator) ValidateAll(items []*ReconciliationMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationMilestoneValidator() *ReconciliationMilestoneValidator {
	return &ReconciliationMilestoneValidator{
		Rules: []ReconciliationMilestoneRule{
			&ReconciliationMilestoneCreatedAtRangeRule{Min: 64, Max: 86400},
			&ReconciliationMilestoneVisibleGuardRule{Limit: 80},
			&ReconciliationMilestoneRequiredPhoneRule{Message: "reconciliation milestone needs this field"},
		},
	}
}

// ReconciliationMilestoneStore keeps reconciliation milestones by code.
type ReconciliationMilestoneStore interface {
	Find(code string) (*ReconciliationMilestone, bool)
	Save(item *ReconciliationMilestone)
	Remove(code string) bool
	List() []*ReconciliationMilestone
}

// MemoryReconciliationMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationMilestoneStore struct {
	Items map[string]*ReconciliationMilestone
	Order []string
}

var _ ReconciliationMilestoneStore = (*MemoryReconciliationMilestoneStore)(nil)

func (m *MemoryReconciliationMilestoneStore) Find(code string) (*ReconciliationMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationMilestoneStore) Save(item *ReconciliationMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationMilestoneStore) Remove(code string) bool {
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

func (m *MemoryReconciliationMilestoneStore) List() []*ReconciliationMilestone {
	out := []*ReconciliationMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationMilestoneStore() ReconciliationMilestoneStore {
	return &MemoryReconciliationMilestoneStore{Items: map[string]*ReconciliationMilestone{}, Order: []string{}}
}

// CachedReconciliationMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationMilestoneStore struct {
	Inner  ReconciliationMilestoneStore
	Cache  *cache.TTLCache[*ReconciliationMilestone]
	Hits   int
	Misses int
}

var _ ReconciliationMilestoneStore = (*CachedReconciliationMilestoneStore)(nil)

func (c *CachedReconciliationMilestoneStore) Find(code string) (*ReconciliationMilestone, bool) {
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

func (c *CachedReconciliationMilestoneStore) Save(item *ReconciliationMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationMilestoneStore) List() []*ReconciliationMilestone {
	return c.Inner.List()
}

func NewCachedReconciliationMilestoneStore(inner ReconciliationMilestoneStore, ttl int, clockValue clock.Clock) ReconciliationMilestoneStore {
	return &CachedReconciliationMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationMilestone](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationMilestoneQuery selects reconciliation milestones. Empty fields match all.
type ReconciliationMilestoneQuery struct {
	Region        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (r *ReconciliationMilestoneQuery) Matches(item *ReconciliationMilestone) bool {
	if r.Region != "" && text.Normalize(item.Region) != text.Normalize(r.Region) {
		return false
	}
	if item.MarginRate < r.MinMarginRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationMilestoneQuery) Apply(items []*ReconciliationMilestone) []*ReconciliationMilestone {
	matched := collections.Filter(items, func(candidate *ReconciliationMilestone) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationMilestones(store ReconciliationMilestoneStore, query *ReconciliationMilestoneQuery) []*ReconciliationMilestone {
	return query.Apply(store.List())
}

// ReconciliationMilestoneAdjuster is one step of the reconciliation milestone calculation.
type ReconciliationMilestoneAdjuster interface {
	Describe() string
	Adjust(item *ReconciliationMilestone, value float64) float64
}

type TieredReconciliationMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ReconciliationMilestoneAdjuster = (*TieredReconciliationMilestoneAdjuster)(nil)

func (trma *TieredReconciliationMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trma.Bounds))
}

func (trma *TieredReconciliationMilestoneAdjuster) Adjust(item *ReconciliationMilestone, value float64) float64 {
	for index := range len(trma.Bounds) {
		if value <= trma.Bounds[index] && index < len(trma.Rates) {
			return value * trma.Rates[index]
		}
	}
	return value
}

type RoundingReconciliationMilestoneAdjuster struct {
	Step float64
}

var _ ReconciliationMilestoneAdjuster = (*RoundingReconciliationMilestoneAdjuster)(nil)

func (r *RoundingReconciliationMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingReconciliationMilestoneAdjuster) Adjust(item *ReconciliationMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapReconciliationMilestoneAdjuster struct {
	Cap float64
}

var _ ReconciliationMilestoneAdjuster = (*CapReconciliationMilestoneAdjuster)(nil)

func (c *CapReconciliationMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapReconciliationMilestoneAdjuster) Adjust(item *ReconciliationMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type PercentReconciliationMilestoneAdjuster struct {
	Percent float64
}

var _ ReconciliationMilestoneAdjuster = (*PercentReconciliationMilestoneAdjuster)(nil)

func (p *PercentReconciliationMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentReconciliationMilestoneAdjuster) Adjust(item *ReconciliationMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ReconciliationMilestoneEngine runs the reconciliation milestone steps in order and keeps a trace of each.
type ReconciliationMilestoneEngine struct {
	Steps   []ReconciliationMilestoneAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationMilestoneEngine) Evaluate(item *ReconciliationMilestone) float64 {
	current := item.ProjectedTotal()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *ReconciliationMilestoneEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationMilestoneEngine) EvaluateAll(items []*ReconciliationMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultReconciliationMilestoneEngine() *ReconciliationMilestoneEngine {
	return &ReconciliationMilestoneEngine{
		Steps: []ReconciliationMilestoneAdjuster{
			&TieredReconciliationMilestoneAdjuster{
				Bounds: []float64{1056.0, 9926.0},
				Rates:  []float64{1.11, 0.82},
			},
			&RoundingReconciliationMilestoneAdjuster{Step: 0.25},
			&CapReconciliationMilestoneAdjuster{Cap: 46195.0},
			&PercentReconciliationMilestoneAdjuster{Percent: 16.7},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 76538.2,
	}
}

// ReconciliationMilestoneView how screens and exports show a reconciliation milestone.
type ReconciliationMilestoneView struct {
	Code          string
	Title         string
	CreatedAt     string
	Region        string
	PhoneText     string
	MarginRate    string
	Visible       string
	Archived      string
	GraceDaysText string
	ChannelText   string
	StatusLabel   string
}

func ToReconciliationMilestoneView(item *ReconciliationMilestone) *ReconciliationMilestoneView {
	return &ReconciliationMilestoneView{
		Code:          item.Code,
		Title:         item.Title,
		CreatedAt:     strconv.Itoa(item.CreatedAt),
		Region:        text.Truncate(item.Region, 40),
		PhoneText:     item.Phone,
		MarginRate:    strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Visible:       fmt.Sprintf("%v", item.Visible),
		Archived:      fmt.Sprintf("%v", item.Archived),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		ChannelText:   text.Truncate(item.Channel, 40),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationMilestoneViews(items []*ReconciliationMilestone) []*ReconciliationMilestoneView {
	views := []*ReconciliationMilestoneView{}
	for _, item := range items {
		views = append(views, ToReconciliationMilestoneView(item))
	}
	return views
}

func SumReconciliationMilestoneView(view *ReconciliationMilestoneView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedCreatedAt) + parsedMarginRate + float64(parsedGraceDays), nil
}

// ReconciliationMilestoneReport totals of reconciliation milestones by region.
type ReconciliationMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *ReconciliationMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *ReconciliationMilestoneReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"region", "count", "total", "share"})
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

func BuildReconciliationMilestoneReport(title string, items []*ReconciliationMilestone, clockValue clock.Clock) *ReconciliationMilestoneReport {
	groups := collections.GroupBy(items, func(entry *ReconciliationMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ReconciliationMilestone) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ReconciliationMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ReconciliationMilestoneCoordinator moves reconciliation milestones through their life cycle and keeps a
// journal of what it did.
type ReconciliationMilestoneCoordinator struct {
	Store     ReconciliationMilestoneStore
	Validator *ReconciliationMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ReconciliationMilestoneEngine
}

func (r *ReconciliationMilestoneCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationMilestoneCoordinator) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation milestone %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationMilestoneStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (r *ReconciliationMilestoneCoordinator) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation milestone %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationMilestoneStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (r *ReconciliationMilestoneCoordinator) Quote(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("reconciliation milestone %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *ReconciliationMilestoneCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewReconciliationMilestoneCoordinator(store ReconciliationMilestoneStore, clockValue clock.Clock) *ReconciliationMilestoneCoordinator {
	return &ReconciliationMilestoneCoordinator{
		Store:     store,
		Validator: DefaultReconciliationMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultReconciliationMilestoneEngine(),
	}
}

func ReconciliationMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyReconciliationMilestone names the band a reconciliation milestone score falls in.
func ClassifyReconciliationMilestone(score float64) string {
	if score < 44.3 {
		return "ok"
	}
	if score < 77.2 {
		return "critical"
	}
	return "high"
}
