// Package rungroup holds the capped forecast run group records of replenishment's forecast run work, and the
// rules, stores, and calculations around them.
package rungroup

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedForecastRunGroupStatus where a capped forecast run group is in its life cycle.
type CappedForecastRunGroupStatus string

const (
	CappedForecastRunGroupStatusProposed  CappedForecastRunGroupStatus = "proposed"
	CappedForecastRunGroupStatusApproved  CappedForecastRunGroupStatus = "approved"
	CappedForecastRunGroupStatusRejected  CappedForecastRunGroupStatus = "rejected"
	CappedForecastRunGroupStatusWithdrawn CappedForecastRunGroupStatus = "withdrawn"
)

// CappedForecastRunGroup is the record of a capped forecast run group and its current status.
type CappedForecastRunGroup struct {
	Code        string
	Label       string
	Budget      float64
	Retries     int
	Description string
	Ceiling     float64
	Status      CappedForecastRunGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedForecastRunGroup) IsTerminal() bool {
	switch c.Status {
	case CappedForecastRunGroupStatusWithdrawn:
		return true
	}
	return false
}

func (c *CappedForecastRunGroup) CanMoveTo(next CappedForecastRunGroupStatus) bool {
	switch c.Status {
	case CappedForecastRunGroupStatusProposed:
		return next == CappedForecastRunGroupStatusWithdrawn
	case CappedForecastRunGroupStatusApproved:
		switch next {
		case CappedForecastRunGroupStatusRejected, CappedForecastRunGroupStatusWithdrawn:
			return true
		}
		return false
	case CappedForecastRunGroupStatusRejected:
		switch next {
		case CappedForecastRunGroupStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *CappedForecastRunGroup) MoveTo(next CappedForecastRunGroupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped forecast run group %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedForecastRunGroup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "capped forecast run group", c.Code)
}

func (c *CappedForecastRunGroup) ProjectedTotal() float64 {
	return math.Round(c.Budget*c.Ceiling*100) / 100
}

func (c *CappedForecastRunGroup) Copy() *CappedForecastRunGroup {
	return &CappedForecastRunGroup{
		Code:        c.Code,
		Label:       c.Label,
		Budget:      c.Budget,
		Retries:     c.Retries,
		Description: c.Description,
		Ceiling:     c.Ceiling,
		Status:      c.Status,
	}
}

func (c *CappedForecastRunGroup) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCappedForecastRunGroup starts a capped forecast run group in status proposed.
func NewCappedForecastRunGroup(code string, label string) *CappedForecastRunGroup {
	return &CappedForecastRunGroup{
		Code:        code,
		Label:       label,
		Budget:      0.0,
		Retries:     0,
		Description: "",
		Ceiling:     0.0,
		Status:      CappedForecastRunGroupStatusProposed,
	}
}

// CappedForecastRunGroupRule is a rule a capped forecast run group must pass. Check returns its problems, or
// none.
type CappedForecastRunGroupRule interface {
	Check(item *CappedForecastRunGroup) []string
}

type CappedForecastRunGroupRetriesRangeRule struct {
	Min int
	Max int
}

var _ CappedForecastRunGroupRule = (*CappedForecastRunGroupRetriesRangeRule)(nil)

func (c *CappedForecastRunGroupRetriesRangeRule) Check(item *CappedForecastRunGroup) []string {
	value := item.Retries
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedForecastRunGroupCodePrefixRule struct {
	Prefix string
}

var _ CappedForecastRunGroupRule = (*CappedForecastRunGroupCodePrefixRule)(nil)

func (c *CappedForecastRunGroupCodePrefixRule) Check(item *CappedForecastRunGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CappedForecastRunGroupBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ CappedForecastRunGroupRule = (*CappedForecastRunGroupBudgetRangeRule)(nil)

func (c *CappedForecastRunGroupBudgetRangeRule) Check(item *CappedForecastRunGroup) []string {
	value := item.Budget
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedForecastRunGroupDescriptionLengthRule struct {
	MaxLength int
}

var _ CappedForecastRunGroupRule = (*CappedForecastRunGroupDescriptionLengthRule)(nil)

func (c *CappedForecastRunGroupDescriptionLengthRule) Check(item *CappedForecastRunGroup) []string {
	size := len(item.Description)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedForecastRunGroupLabelLengthRule struct {
	MaxLength int
}

var _ CappedForecastRunGroupRule = (*CappedForecastRunGroupLabelLengthRule)(nil)

func (c *CappedForecastRunGroupLabelLengthRule) Check(item *CappedForecastRunGroup) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedForecastRunGroupValidator runs every rule of a capped forecast run group.
type CappedForecastRunGroupValidator struct {
	Rules []CappedForecastRunGroupRule
}

func (c *CappedForecastRunGroupValidator) Validate(item *CappedForecastRunGroup) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedForecastRunGroupValidator) RequireValid(item *CappedForecastRunGroup) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedForecastRunGroupValidator) ValidateAll(items []*CappedForecastRunGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedForecastRunGroupValidator() *CappedForecastRunGroupValidator {
	return &CappedForecastRunGroupValidator{
		Rules: []CappedForecastRunGroupRule{
			&CappedForecastRunGroupRetriesRangeRule{Min: 32, Max: 32},
			&CappedForecastRunGroupCodePrefixRule{Prefix: "Q"},
			&CappedForecastRunGroupBudgetRangeRule{Min: 3.2, Max: 2932.7},
			&CappedForecastRunGroupDescriptionLengthRule{MaxLength: 120},
			&CappedForecastRunGroupLabelLengthRule{MaxLength: 120},
		},
	}
}

// CappedForecastRunGroupStore keeps capped forecast run groups by code.
type CappedForecastRunGroupStore interface {
	Find(code string) (*CappedForecastRunGroup, bool)
	Save(item *CappedForecastRunGroup)
	Remove(code string) bool
	List() []*CappedForecastRunGroup
}

// MemoryCappedForecastRunGroupStore keeps records in memory, in the order they were first saved.
type MemoryCappedForecastRunGroupStore struct {
	Items map[string]*CappedForecastRunGroup
	Order []string
}

var _ CappedForecastRunGroupStore = (*MemoryCappedForecastRunGroupStore)(nil)

func (m *MemoryCappedForecastRunGroupStore) Find(code string) (*CappedForecastRunGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedForecastRunGroupStore) Save(item *CappedForecastRunGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedForecastRunGroupStore) Remove(code string) bool {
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

func (m *MemoryCappedForecastRunGroupStore) List() []*CappedForecastRunGroup {
	out := []*CappedForecastRunGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedForecastRunGroupStore() CappedForecastRunGroupStore {
	return &MemoryCappedForecastRunGroupStore{Items: map[string]*CappedForecastRunGroup{}, Order: []string{}}
}

// CachedCappedForecastRunGroupStore serves reads from a short-lived cache in front of another store.
type CachedCappedForecastRunGroupStore struct {
	Inner  CappedForecastRunGroupStore
	Cache  *cache.TTLCache[*CappedForecastRunGroup]
	Hits   int
	Misses int
}

var _ CappedForecastRunGroupStore = (*CachedCappedForecastRunGroupStore)(nil)

func (c *CachedCappedForecastRunGroupStore) Find(code string) (*CappedForecastRunGroup, bool) {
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

func (c *CachedCappedForecastRunGroupStore) Save(item *CappedForecastRunGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedForecastRunGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedForecastRunGroupStore) List() []*CappedForecastRunGroup {
	return c.Inner.List()
}

func NewCachedCappedForecastRunGroupStore(inner CappedForecastRunGroupStore, ttl int, clockValue clock.Clock) CappedForecastRunGroupStore {
	return &CachedCappedForecastRunGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedForecastRunGroup](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedForecastRunGroupQuery selects capped forecast run groups. Empty fields match all.
type CappedForecastRunGroupQuery struct {
	Label      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (c *CappedForecastRunGroupQuery) Matches(item *CappedForecastRunGroup) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Ceiling < c.MinCeiling {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedForecastRunGroupQuery) Apply(items []*CappedForecastRunGroup) []*CappedForecastRunGroup {
	matched := collections.Filter(items, func(candidate *CappedForecastRunGroup) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedForecastRunGroups(store CappedForecastRunGroupStore, query *CappedForecastRunGroupQuery) []*CappedForecastRunGroup {
	return query.Apply(store.List())
}

// CappedForecastRunGroupFactor is one step of the capped forecast run group calculation.
type CappedForecastRunGroupFactor interface {
	Describe() string
	Adjust(item *CappedForecastRunGroup, value float64) float64
}

type CappedForecastRunGroupRetriesOffsetAdjuster struct {
	Weight float64
}

var _ CappedForecastRunGroupFactor = (*CappedForecastRunGroupRetriesOffsetAdjuster)(nil)

func (c *CappedForecastRunGroupRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", c.Weight)
}

func (c *CappedForecastRunGroupRetriesOffsetAdjuster) Adjust(item *CappedForecastRunGroup, value float64) float64 {
	return value + float64(item.Retries)*c.Weight
}

type RoundingCappedForecastRunGroupAdjuster struct {
	Step float64
}

var _ CappedForecastRunGroupFactor = (*RoundingCappedForecastRunGroupAdjuster)(nil)

func (r *RoundingCappedForecastRunGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCappedForecastRunGroupAdjuster) Adjust(item *CappedForecastRunGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelCappedForecastRunGroupAdjuster struct {
	Factors map[string]float64
}

var _ CappedForecastRunGroupFactor = (*LabelCappedForecastRunGroupAdjuster)(nil)

func (l *LabelCappedForecastRunGroupAdjuster) Describe() string {
	return "by label"
}

func (l *LabelCappedForecastRunGroupAdjuster) Adjust(item *CappedForecastRunGroup, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentCappedForecastRunGroupAdjuster struct {
	Percent float64
}

var _ CappedForecastRunGroupFactor = (*PercentCappedForecastRunGroupAdjuster)(nil)

func (p *PercentCappedForecastRunGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCappedForecastRunGroupAdjuster) Adjust(item *CappedForecastRunGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapCappedForecastRunGroupAdjuster struct {
	Cap float64
}

var _ CappedForecastRunGroupFactor = (*CapCappedForecastRunGroupAdjuster)(nil)

func (c *CapCappedForecastRunGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedForecastRunGroupAdjuster) Adjust(item *CappedForecastRunGroup, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumCappedForecastRunGroupAdjuster struct {
	Minimum float64
}

var _ CappedForecastRunGroupFactor = (*MinimumCappedForecastRunGroupAdjuster)(nil)

func (m *MinimumCappedForecastRunGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedForecastRunGroupAdjuster) Adjust(item *CappedForecastRunGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CappedForecastRunGroupEngine runs the capped forecast run group steps in order and keeps a trace of each.
type CappedForecastRunGroupEngine struct {
	Steps   []CappedForecastRunGroupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedForecastRunGroupEngine) Run(item *CappedForecastRunGroup) float64 {
	current := item.ProjectedTotal()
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

func (c *CappedForecastRunGroupEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedForecastRunGroupEngine) EvaluateAll(items []*CappedForecastRunGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCappedForecastRunGroupEngine() *CappedForecastRunGroupEngine {
	return &CappedForecastRunGroupEngine{
		Steps: []CappedForecastRunGroupFactor{
			&CappedForecastRunGroupRetriesOffsetAdjuster{Weight: 0.35},
			&RoundingCappedForecastRunGroupAdjuster{Step: 0.5},
			&LabelCappedForecastRunGroupAdjuster{
				Factors: map[string]float64{"central": 1.24, "west": 0.81, "north": 0.93},
			},
			&PercentCappedForecastRunGroupAdjuster{Percent: 23.1},
			&CapCappedForecastRunGroupAdjuster{Cap: 21877.0},
			&MinimumCappedForecastRunGroupAdjuster{Minimum: 27.7},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 33865.9,
	}
}

// CappedForecastRunGroupView how screens and exports show a capped forecast run group.
type CappedForecastRunGroupView struct {
	Code            string
	Label           string
	Budget          string
	Retries         string
	DescriptionText string
	CeilingText     string
	StatusLabel     string
}

func ToCappedForecastRunGroupView(item *CappedForecastRunGroup) *CappedForecastRunGroupView {
	return &CappedForecastRunGroupView{
		Code:            item.Code,
		Label:           item.Label,
		Budget:          strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Retries:         strconv.Itoa(item.Retries),
		DescriptionText: item.Description,
		CeilingText:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToCappedForecastRunGroupViews(items []*CappedForecastRunGroup) []*CappedForecastRunGroupView {
	views := []*CappedForecastRunGroupView{}
	for _, item := range items {
		views = append(views, ToCappedForecastRunGroupView(item))
	}
	return views
}

func SumCappedForecastRunGroupView(view *CappedForecastRunGroupView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedBudget + float64(parsedRetries) + parsedCeiling, nil
}

// CappedForecastRunGroupService moves capped forecast run groups through their life cycle and keeps a journal
// of what it did.
type CappedForecastRunGroupService struct {
	Store     CappedForecastRunGroupStore
	Validator *CappedForecastRunGroupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CappedForecastRunGroupEngine
}

func (c *CappedForecastRunGroupService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedForecastRunGroupService) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped forecast run group %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedForecastRunGroupStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *CappedForecastRunGroupService) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped forecast run group %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedForecastRunGroupStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *CappedForecastRunGroupService) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("capped forecast run group %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CappedForecastRunGroupService) Scan(cutoff int) int {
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

func NewCappedForecastRunGroupService(store CappedForecastRunGroupStore, clockValue clock.Clock) *CappedForecastRunGroupService {
	return &CappedForecastRunGroupService{
		Store:     store,
		Validator: DefaultCappedForecastRunGroupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCappedForecastRunGroupEngine(),
	}
}

func MergeCappedForecastRunGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// CappedForecastRunGroupBudgetFit counts how many amounts fit in a budget of 15061.0, in order.
func CappedForecastRunGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 15061.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CappedForecastRunGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
