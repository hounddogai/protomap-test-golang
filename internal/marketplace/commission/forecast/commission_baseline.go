package forecast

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CommissionBaselineStatus where a commission baseline is in its life cycle.
type CommissionBaselineStatus string

const (
	CommissionBaselineStatusPlanned    CommissionBaselineStatus = "planned"
	CommissionBaselineStatusScheduled  CommissionBaselineStatus = "scheduled"
	CommissionBaselineStatusInProgress CommissionBaselineStatus = "in_progress"
	CommissionBaselineStatusCompleted  CommissionBaselineStatus = "completed"
	CommissionBaselineStatusCancelled  CommissionBaselineStatus = "cancelled"
)

// CommissionBaseline is one commission baseline, with what the planners need to act on it.
type CommissionBaseline struct {
	Code         string
	Label        string
	StartsAt     int
	Retries      int
	CreatedAt    int
	Ceiling      float64
	LeadTimeDays int
	Checksum     string
	Reviewer     string
	Budget       float64
	Rate         float64
	Status       CommissionBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionBaseline) IsTerminal() bool {
	switch c.Status {
	case CommissionBaselineStatusCancelled:
		return true
	}
	return false
}

func (c *CommissionBaseline) CanMoveTo(next CommissionBaselineStatus) bool {
	switch c.Status {
	case CommissionBaselineStatusPlanned:
		return next == CommissionBaselineStatusCompleted || next == CommissionBaselineStatusCancelled
	case CommissionBaselineStatusScheduled:
		return next == CommissionBaselineStatusCompleted
	case CommissionBaselineStatusInProgress:
		return next == CommissionBaselineStatusCompleted
	case CommissionBaselineStatusCompleted:
		switch next {
		case CommissionBaselineStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionBaseline) MoveTo(next CommissionBaselineStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission baseline %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *CommissionBaseline) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *CommissionBaseline) ProjectedExposure() float64 {
	return math.Round((float64(c.Retries)+float64(c.CreatedAt))*100) / 100
}

func (c *CommissionBaseline) Copy() *CommissionBaseline {
	return &CommissionBaseline{
		Code:         c.Code,
		Label:        c.Label,
		StartsAt:     c.StartsAt,
		Retries:      c.Retries,
		CreatedAt:    c.CreatedAt,
		Ceiling:      c.Ceiling,
		LeadTimeDays: c.LeadTimeDays,
		Checksum:     c.Checksum,
		Reviewer:     c.Reviewer,
		Budget:       c.Budget,
		Rate:         c.Rate,
		Status:       c.Status,
	}
}

func (c *CommissionBaseline) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCommissionBaseline starts a commission baseline in status planned.
func NewCommissionBaseline(code string, label string) *CommissionBaseline {
	return &CommissionBaseline{
		Code:         code,
		Label:        label,
		StartsAt:     0,
		Retries:      0,
		CreatedAt:    0,
		Ceiling:      0.0,
		LeadTimeDays: 0,
		Checksum:     "",
		Reviewer:     "",
		Budget:       0.0,
		Rate:         0.0,
		Status:       CommissionBaselineStatusPlanned,
	}
}

// CommissionBaselineRule is a rule a commission baseline must pass. Check returns its problems, or none.
type CommissionBaselineRule interface {
	Check(item *CommissionBaseline) []string
}

type CommissionBaselineCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ CommissionBaselineRule = (*CommissionBaselineCeilingRangeRule)(nil)

func (c *CommissionBaselineCeilingRangeRule) Check(item *CommissionBaseline) []string {
	value := item.Ceiling
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CommissionBaselineReviewerLengthRule struct {
	MaxLength int
}

var _ CommissionBaselineRule = (*CommissionBaselineReviewerLengthRule)(nil)

func (c *CommissionBaselineReviewerLengthRule) Check(item *CommissionBaseline) []string {
	size := len(item.Reviewer)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionBaselineChecksumLengthRule struct {
	MaxLength int
}

var _ CommissionBaselineRule = (*CommissionBaselineChecksumLengthRule)(nil)

func (c *CommissionBaselineChecksumLengthRule) Check(item *CommissionBaseline) []string {
	size := len(item.Checksum)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionBaselineRequiredLabelRule struct {
	Message string
}

var _ CommissionBaselineRule = (*CommissionBaselineRequiredLabelRule)(nil)

func (c *CommissionBaselineRequiredLabelRule) Check(item *CommissionBaseline) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CommissionBaselineValidator runs every rule of a commission baseline.
type CommissionBaselineValidator struct {
	Rules []CommissionBaselineRule
}

func (c *CommissionBaselineValidator) Validate(item *CommissionBaseline) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CommissionBaselineValidator) RequireValid(item *CommissionBaseline) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionBaselineValidator) ValidateAll(items []*CommissionBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionBaselineValidator() *CommissionBaselineValidator {
	return &CommissionBaselineValidator{
		Rules: []CommissionBaselineRule{
			&CommissionBaselineCeilingRangeRule{Min: 1.5, Max: 3676.0},
			&CommissionBaselineReviewerLengthRule{MaxLength: 16},
			&CommissionBaselineChecksumLengthRule{MaxLength: 3600},
			&CommissionBaselineRequiredLabelRule{Message: "commission baseline needs an entry"},
		},
	}
}

// CommissionBaselineStore keeps commission baselines by code.
type CommissionBaselineStore interface {
	Find(code string) (*CommissionBaseline, bool)
	Save(item *CommissionBaseline)
	Remove(code string) bool
	List() []*CommissionBaseline
}

// MemoryCommissionBaselineStore keeps records in memory, in the order they were first saved.
type MemoryCommissionBaselineStore struct {
	Items map[string]*CommissionBaseline
	Order []string
}

var _ CommissionBaselineStore = (*MemoryCommissionBaselineStore)(nil)

func (m *MemoryCommissionBaselineStore) Find(code string) (*CommissionBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionBaselineStore) Save(item *CommissionBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionBaselineStore) Remove(code string) bool {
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

func (m *MemoryCommissionBaselineStore) List() []*CommissionBaseline {
	out := []*CommissionBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionBaselineStore() CommissionBaselineStore {
	return &MemoryCommissionBaselineStore{Items: map[string]*CommissionBaseline{}, Order: []string{}}
}

// CachedCommissionBaselineStore serves reads from a short-lived cache in front of another store.
type CachedCommissionBaselineStore struct {
	Inner  CommissionBaselineStore
	Cache  *cache.TTLCache[*CommissionBaseline]
	Hits   int
	Misses int
}

var _ CommissionBaselineStore = (*CachedCommissionBaselineStore)(nil)

func (c *CachedCommissionBaselineStore) Find(code string) (*CommissionBaseline, bool) {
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

func (c *CachedCommissionBaselineStore) Save(item *CommissionBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionBaselineStore) List() []*CommissionBaseline {
	return c.Inner.List()
}

func NewCachedCommissionBaselineStore(inner CommissionBaselineStore, ttl int, clockValue clock.Clock) CommissionBaselineStore {
	return &CachedCommissionBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionBaseline](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionBaselineQuery selects commission baselines. Empty fields match all.
type CommissionBaselineQuery struct {
	Label    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (c *CommissionBaselineQuery) Matches(item *CommissionBaseline) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Rate < c.MinRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionBaselineQuery) Apply(items []*CommissionBaseline) []*CommissionBaseline {
	matched := collections.Filter(items, func(candidate *CommissionBaseline) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionBaselines(store CommissionBaselineStore, query *CommissionBaselineQuery) []*CommissionBaseline {
	return query.Apply(store.List())
}

// CommissionBaselineAdjuster is one step of the commission baseline calculation.
type CommissionBaselineAdjuster interface {
	Describe() string
	Adjust(item *CommissionBaseline, value float64) float64
}

type FlaggedCommissionBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CommissionBaselineAdjuster = (*FlaggedCommissionBaselineAdjuster)(nil)

func (f *FlaggedCommissionBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCommissionBaselineAdjuster) Adjust(item *CommissionBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelCommissionBaselineAdjuster struct {
	Factors map[string]float64
}

var _ CommissionBaselineAdjuster = (*LabelCommissionBaselineAdjuster)(nil)

func (l *LabelCommissionBaselineAdjuster) Describe() string {
	return "by label"
}

func (l *LabelCommissionBaselineAdjuster) Adjust(item *CommissionBaseline, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapCommissionBaselineAdjuster struct {
	Cap float64
}

var _ CommissionBaselineAdjuster = (*CapCommissionBaselineAdjuster)(nil)

func (c *CapCommissionBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCommissionBaselineAdjuster) Adjust(item *CommissionBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type PercentCommissionBaselineAdjuster struct {
	Percent float64
}

var _ CommissionBaselineAdjuster = (*PercentCommissionBaselineAdjuster)(nil)

func (p *PercentCommissionBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCommissionBaselineAdjuster) Adjust(item *CommissionBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingCommissionBaselineAdjuster struct {
	Step float64
}

var _ CommissionBaselineAdjuster = (*RoundingCommissionBaselineAdjuster)(nil)

func (r *RoundingCommissionBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCommissionBaselineAdjuster) Adjust(item *CommissionBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CommissionBaselineLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ CommissionBaselineAdjuster = (*CommissionBaselineLeadTimeDaysOffsetAdjuster)(nil)

func (c *CommissionBaselineLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", c.Weight)
}

func (c *CommissionBaselineLeadTimeDaysOffsetAdjuster) Adjust(item *CommissionBaseline, value float64) float64 {
	return value + float64(item.LeadTimeDays)*c.Weight
}

// CommissionBaselineEngine runs the commission baseline steps in order and keeps a trace of each.
type CommissionBaselineEngine struct {
	Steps   []CommissionBaselineAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionBaselineEngine) Evaluate(item *CommissionBaseline) float64 {
	current := item.ProjectedExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CommissionBaselineEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionBaselineEngine) EvaluateAll(items []*CommissionBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCommissionBaselineEngine(flagsValue *flags.Registry) *CommissionBaselineEngine {
	return &CommissionBaselineEngine{
		Steps: []CommissionBaselineAdjuster{
			&FlaggedCommissionBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "commission-baseline-lenient",
				Percent: -3.4,
			},
			&LabelCommissionBaselineAdjuster{Factors: map[string]float64{"east": 1.05, "online": 0.99}},
			&CapCommissionBaselineAdjuster{Cap: 19336.0},
			&PercentCommissionBaselineAdjuster{Percent: -11.6},
			&RoundingCommissionBaselineAdjuster{Step: 0.5},
			&CommissionBaselineLeadTimeDaysOffsetAdjuster{Weight: 0.48},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 18666.3,
	}
}

// CommissionBaselineView how screens and exports show a commission baseline.
type CommissionBaselineView struct {
	CodeText     string
	LabelText    string
	StartsAtText string
	Retries      string
	CreatedAt    string
	Ceiling      string
	LeadTimeDays string
	ChecksumText string
	Reviewer     string
	Budget       string
	RateText     string
	StatusLabel  string
}

func ToCommissionBaselineView(item *CommissionBaseline) *CommissionBaselineView {
	return &CommissionBaselineView{
		CodeText:     item.Code,
		LabelText:    item.Label,
		StartsAtText: strconv.Itoa(item.StartsAt),
		Retries:      strconv.Itoa(item.Retries),
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		ChecksumText: item.Checksum,
		Reviewer:     item.Reviewer,
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionBaselineViews(items []*CommissionBaseline) []*CommissionBaselineView {
	views := []*CommissionBaselineView{}
	for _, item := range items {
		views = append(views, ToCommissionBaselineView(item))
	}
	return views
}

func SumCommissionBaselineView(view *CommissionBaselineView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedRetries) + float64(parsedCreatedAt), nil
}

// CommissionBaselineWorkflow moves commission baselines through their life cycle and keeps a journal of what
// it did.
type CommissionBaselineWorkflow struct {
	Store     CommissionBaselineStore
	Validator *CommissionBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CommissionBaselineEngine
}

func (c *CommissionBaselineWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CommissionBaselineWorkflow) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission baseline %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CommissionBaselineStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *CommissionBaselineWorkflow) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission baseline %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CommissionBaselineStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *CommissionBaselineWorkflow) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("commission baseline %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CommissionBaselineWorkflow) Audit(cutoff int) int {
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

func NewCommissionBaselineWorkflow(store CommissionBaselineStore, clockValue clock.Clock, flagsValue *flags.Registry) *CommissionBaselineWorkflow {
	return &CommissionBaselineWorkflow{
		Store:     store,
		Validator: DefaultCommissionBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCommissionBaselineEngine(flagsValue),
	}
}

func CommissionBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeCommissionBaselineCode puts a commission baseline code in its canonical CB- form.
func NormalizeCommissionBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CB-") {
		return clean
	}
	return fmt.Sprintf("CB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CommissionBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.96
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyCommissionBaseline names the band a commission baseline score falls in.
func ClassifyCommissionBaseline(score float64) string {
	if score < 1.6 {
		return "low"
	}
	if score < 66.8 {
		return "medium"
	}
	if score < 69.0 {
		return "high"
	}
	return "watch"
}
