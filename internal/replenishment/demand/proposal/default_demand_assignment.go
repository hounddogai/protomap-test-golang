package proposal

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

// DefaultDemandAssignmentStatus where a default demand assignment is in its life cycle.
type DefaultDemandAssignmentStatus string

const (
	DefaultDemandAssignmentStatusOpen     DefaultDemandAssignmentStatus = "open"
	DefaultDemandAssignmentStatusInReview DefaultDemandAssignmentStatus = "in_review"
	DefaultDemandAssignmentStatusResolved DefaultDemandAssignmentStatus = "resolved"
	DefaultDemandAssignmentStatusReopened DefaultDemandAssignmentStatus = "reopened"
	DefaultDemandAssignmentStatusArchived DefaultDemandAssignmentStatus = "archived"
)

// DefaultDemandAssignment is a default demand assignment as the demand team keeps it.
type DefaultDemandAssignment struct {
	Code       string
	Name       string
	Budget     float64
	Ratio      float64
	Region     string
	StartsAt   int
	UpdatedAt  int
	Active     bool
	Currency   string
	FloorValue float64
	Maximum    float64
	Status     DefaultDemandAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultDemandAssignment) IsTerminal() bool {
	switch d.Status {
	case DefaultDemandAssignmentStatusArchived:
		return true
	}
	return false
}

func (d *DefaultDemandAssignment) CanMoveTo(next DefaultDemandAssignmentStatus) bool {
	switch d.Status {
	case DefaultDemandAssignmentStatusOpen:
		return next == DefaultDemandAssignmentStatusResolved || next == DefaultDemandAssignmentStatusArchived
	case DefaultDemandAssignmentStatusInReview:
		switch next {
		case DefaultDemandAssignmentStatusResolved, DefaultDemandAssignmentStatusReopened:
			return true
		}
		return false
	case DefaultDemandAssignmentStatusResolved:
		return next == DefaultDemandAssignmentStatusReopened || next == DefaultDemandAssignmentStatusArchived
	case DefaultDemandAssignmentStatusReopened:
		switch next {
		case DefaultDemandAssignmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultDemandAssignment) MoveTo(next DefaultDemandAssignmentStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default demand assignment %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.StartsAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultDemandAssignment) Label() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Name)
}

func (d *DefaultDemandAssignment) EffectiveTotal() float64 {
	return math.Round((d.FloorValue-float64(d.StartsAt))*100) / 100
}

func (d *DefaultDemandAssignment) Copy() *DefaultDemandAssignment {
	return &DefaultDemandAssignment{
		Code:       d.Code,
		Name:       d.Name,
		Budget:     d.Budget,
		Ratio:      d.Ratio,
		Region:     d.Region,
		StartsAt:   d.StartsAt,
		UpdatedAt:  d.UpdatedAt,
		Active:     d.Active,
		Currency:   d.Currency,
		FloorValue: d.FloorValue,
		Maximum:    d.Maximum,
		Status:     d.Status,
	}
}

func (d *DefaultDemandAssignment) GroupKey() string {
	return text.Normalize(d.Region)
}

// NewDefaultDemandAssignment starts a default demand assignment in status open.
func NewDefaultDemandAssignment(code string, name string) *DefaultDemandAssignment {
	return &DefaultDemandAssignment{
		Code:       code,
		Name:       name,
		Budget:     0.0,
		Ratio:      0.0,
		Region:     "",
		StartsAt:   0,
		UpdatedAt:  0,
		Active:     false,
		Currency:   "",
		FloorValue: 0.0,
		Maximum:    0.0,
		Status:     DefaultDemandAssignmentStatusOpen,
	}
}

// DefaultDemandAssignmentRule is a rule a default demand assignment must pass. Check returns its problems, or
// none.
type DefaultDemandAssignmentRule interface {
	Check(item *DefaultDemandAssignment) []string
}

type DefaultDemandAssignmentRequiredCodeRule struct {
	Message string
}

var _ DefaultDemandAssignmentRule = (*DefaultDemandAssignmentRequiredCodeRule)(nil)

func (d *DefaultDemandAssignmentRequiredCodeRule) Check(item *DefaultDemandAssignment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultDemandAssignmentNameLengthRule struct {
	MaxLength int
}

var _ DefaultDemandAssignmentRule = (*DefaultDemandAssignmentNameLengthRule)(nil)

func (d *DefaultDemandAssignmentNameLengthRule) Check(item *DefaultDemandAssignment) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultDemandAssignmentRequiredRegionRule struct {
	Message string
}

var _ DefaultDemandAssignmentRule = (*DefaultDemandAssignmentRequiredRegionRule)(nil)

func (d *DefaultDemandAssignmentRequiredRegionRule) Check(item *DefaultDemandAssignment) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultDemandAssignmentValidator runs every rule of a default demand assignment.
type DefaultDemandAssignmentValidator struct {
	Rules []DefaultDemandAssignmentRule
}

func (d *DefaultDemandAssignmentValidator) Validate(item *DefaultDemandAssignment) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultDemandAssignmentValidator) RequireValid(item *DefaultDemandAssignment) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultDemandAssignmentValidator) ValidateAll(items []*DefaultDemandAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultDemandAssignmentValidator() *DefaultDemandAssignmentValidator {
	return &DefaultDemandAssignmentValidator{
		Rules: []DefaultDemandAssignmentRule{
			&DefaultDemandAssignmentRequiredCodeRule{Message: "default demand assignment needs a value"},
			&DefaultDemandAssignmentNameLengthRule{MaxLength: 32},
			&DefaultDemandAssignmentRequiredRegionRule{Message: "default demand assignment needs an entry"},
		},
	}
}

// DefaultDemandAssignmentStore keeps default demand assignments by code.
type DefaultDemandAssignmentStore interface {
	Find(code string) (*DefaultDemandAssignment, bool)
	Save(item *DefaultDemandAssignment)
	Remove(code string) bool
	List() []*DefaultDemandAssignment
}

// MemoryDefaultDemandAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryDefaultDemandAssignmentStore struct {
	Items map[string]*DefaultDemandAssignment
	Order []string
}

var _ DefaultDemandAssignmentStore = (*MemoryDefaultDemandAssignmentStore)(nil)

func (m *MemoryDefaultDemandAssignmentStore) Find(code string) (*DefaultDemandAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultDemandAssignmentStore) Save(item *DefaultDemandAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultDemandAssignmentStore) Remove(code string) bool {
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

func (m *MemoryDefaultDemandAssignmentStore) List() []*DefaultDemandAssignment {
	out := []*DefaultDemandAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultDemandAssignmentStore() DefaultDemandAssignmentStore {
	return &MemoryDefaultDemandAssignmentStore{Items: map[string]*DefaultDemandAssignment{}, Order: []string{}}
}

// CachedDefaultDemandAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedDefaultDemandAssignmentStore struct {
	Inner  DefaultDemandAssignmentStore
	Cache  *cache.TTLCache[*DefaultDemandAssignment]
	Hits   int
	Misses int
}

var _ DefaultDemandAssignmentStore = (*CachedDefaultDemandAssignmentStore)(nil)

func (c *CachedDefaultDemandAssignmentStore) Find(code string) (*DefaultDemandAssignment, bool) {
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

func (c *CachedDefaultDemandAssignmentStore) Save(item *DefaultDemandAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultDemandAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultDemandAssignmentStore) List() []*DefaultDemandAssignment {
	return c.Inner.List()
}

func NewCachedDefaultDemandAssignmentStore(inner DefaultDemandAssignmentStore, ttl int, clockValue clock.Clock) DefaultDemandAssignmentStore {
	return &CachedDefaultDemandAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultDemandAssignment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultDemandAssignmentQuery selects default demand assignments. Empty fields match all.
type DefaultDemandAssignmentQuery struct {
	Region    string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (d *DefaultDemandAssignmentQuery) Matches(item *DefaultDemandAssignment) bool {
	if d.Region != "" && text.Normalize(item.Region) != text.Normalize(d.Region) {
		return false
	}
	if item.Budget < d.MinBudget {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultDemandAssignmentQuery) Apply(items []*DefaultDemandAssignment) []*DefaultDemandAssignment {
	matched := collections.Filter(items, func(candidate *DefaultDemandAssignment) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultDemandAssignments(store DefaultDemandAssignmentStore, query *DefaultDemandAssignmentQuery) []*DefaultDemandAssignment {
	return query.Apply(store.List())
}

// DefaultDemandAssignmentStep is one step of the default demand assignment calculation.
type DefaultDemandAssignmentStep interface {
	Describe() string
	Adjust(item *DefaultDemandAssignment, value float64) float64
}

type FlaggedDefaultDemandAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultDemandAssignmentStep = (*FlaggedDefaultDemandAssignmentAdjuster)(nil)

func (f *FlaggedDefaultDemandAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultDemandAssignmentAdjuster) Adjust(item *DefaultDemandAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type DefaultDemandAssignmentFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ DefaultDemandAssignmentStep = (*DefaultDemandAssignmentFloorValueOffsetAdjuster)(nil)

func (d *DefaultDemandAssignmentFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", d.Weight)
}

func (d *DefaultDemandAssignmentFloorValueOffsetAdjuster) Adjust(item *DefaultDemandAssignment, value float64) float64 {
	return value + item.FloorValue*d.Weight
}

type PercentDefaultDemandAssignmentAdjuster struct {
	Percent float64
}

var _ DefaultDemandAssignmentStep = (*PercentDefaultDemandAssignmentAdjuster)(nil)

func (p *PercentDefaultDemandAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultDemandAssignmentAdjuster) Adjust(item *DefaultDemandAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapDefaultDemandAssignmentAdjuster struct {
	Cap float64
}

var _ DefaultDemandAssignmentStep = (*CapDefaultDemandAssignmentAdjuster)(nil)

func (c *CapDefaultDemandAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultDemandAssignmentAdjuster) Adjust(item *DefaultDemandAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type RegionDefaultDemandAssignmentAdjuster struct {
	Factors map[string]float64
}

var _ DefaultDemandAssignmentStep = (*RegionDefaultDemandAssignmentAdjuster)(nil)

func (r *RegionDefaultDemandAssignmentAdjuster) Describe() string {
	return "by region"
}

func (r *RegionDefaultDemandAssignmentAdjuster) Adjust(item *DefaultDemandAssignment, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// DefaultDemandAssignmentEngine runs the default demand assignment steps in order and keeps a trace of each.
type DefaultDemandAssignmentEngine struct {
	Steps   []DefaultDemandAssignmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultDemandAssignmentEngine) Price(item *DefaultDemandAssignment) float64 {
	current := item.EffectiveTotal()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultDemandAssignmentEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultDemandAssignmentEngine) EvaluateAll(items []*DefaultDemandAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultDemandAssignmentEngine(flagsValue *flags.Registry) *DefaultDemandAssignmentEngine {
	return &DefaultDemandAssignmentEngine{
		Steps: []DefaultDemandAssignmentStep{
			&FlaggedDefaultDemandAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "default-demand-assignment-weighted",
				Percent: -7.8,
			},
			&DefaultDemandAssignmentFloorValueOffsetAdjuster{Weight: 0.14},
			&PercentDefaultDemandAssignmentAdjuster{Percent: 2.5},
			&CapDefaultDemandAssignmentAdjuster{Cap: 45697.0},
			&RegionDefaultDemandAssignmentAdjuster{Factors: map[string]float64{"west": 1.31}},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 42439.8,
	}
}

// DefaultDemandAssignmentView how screens and exports show a default demand assignment.
type DefaultDemandAssignmentView struct {
	Code          string
	NameText      string
	BudgetText    string
	Ratio         string
	Region        string
	StartsAt      string
	UpdatedAtText string
	Active        string
	CurrencyText  string
	FloorValue    string
	Maximum       string
	StatusLabel   string
}

func ToDefaultDemandAssignmentView(item *DefaultDemandAssignment) *DefaultDemandAssignmentView {
	return &DefaultDemandAssignmentView{
		Code:          item.Code,
		NameText:      text.Truncate(item.Name, 40),
		BudgetText:    strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Region:        item.Region,
		StartsAt:      strconv.Itoa(item.StartsAt),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		Active:        fmt.Sprintf("%v", item.Active),
		CurrencyText:  item.Currency,
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Maximum:       strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultDemandAssignmentViews(items []*DefaultDemandAssignment) []*DefaultDemandAssignmentView {
	views := []*DefaultDemandAssignmentView{}
	for _, item := range items {
		views = append(views, ToDefaultDemandAssignmentView(item))
	}
	return views
}

func SumDefaultDemandAssignmentView(view *DefaultDemandAssignmentView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedBudget + parsedRatio + float64(parsedStartsAt), nil
}

// DefaultDemandAssignmentService moves default demand assignments through their life cycle and keeps a
// journal of what it did.
type DefaultDemandAssignmentService struct {
	Store     DefaultDemandAssignmentStore
	Validator *DefaultDemandAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultDemandAssignmentEngine
}

func (d *DefaultDemandAssignmentService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultDemandAssignmentService) Submit(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default demand assignment %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultDemandAssignmentStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (d *DefaultDemandAssignmentService) Retire(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default demand assignment %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultDemandAssignmentStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (d *DefaultDemandAssignmentService) Estimate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default demand assignment %v not found", code)
	}
	result := d.Engine.Price(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultDemandAssignmentService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewDefaultDemandAssignmentService(store DefaultDemandAssignmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *DefaultDemandAssignmentService {
	return &DefaultDemandAssignmentService{
		Store:     store,
		Validator: DefaultDefaultDemandAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultDemandAssignmentEngine(flagsValue),
	}
}

func DefaultDemandAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ProbeDefaultDemandAssignment runs the default retry policy against a probe that succeeds late.
func ProbeDefaultDemandAssignment() int {
	policy := retry.DefaultPolicy("default-demand-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func DefaultDemandAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.77
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
