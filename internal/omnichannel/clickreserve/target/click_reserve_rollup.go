package target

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

// ClickReserveRollupStatus where a click reserve rollup is in its life cycle.
type ClickReserveRollupStatus string

const (
	ClickReserveRollupStatusOpen     ClickReserveRollupStatus = "open"
	ClickReserveRollupStatusInReview ClickReserveRollupStatus = "in_review"
	ClickReserveRollupStatusResolved ClickReserveRollupStatus = "resolved"
	ClickReserveRollupStatusReopened ClickReserveRollupStatus = "reopened"
	ClickReserveRollupStatusArchived ClickReserveRollupStatus = "archived"
)

// ClickReserveRollup is a click reserve rollup. Its code is unique within a tenant.
type ClickReserveRollup struct {
	Code     string
	Label    string
	Reviewer string
	Margin   float64
	Unit     string
	VendorID string
	Maximum  float64
	Sequence int
	Status   ClickReserveRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveRollup) IsTerminal() bool {
	switch c.Status {
	case ClickReserveRollupStatusArchived:
		return true
	}
	return false
}

func (c *ClickReserveRollup) CanMoveTo(next ClickReserveRollupStatus) bool {
	switch c.Status {
	case ClickReserveRollupStatusOpen:
		switch next {
		case ClickReserveRollupStatusArchived:
			return true
		}
		return false
	case ClickReserveRollupStatusInReview:
		return next == ClickReserveRollupStatusResolved
	case ClickReserveRollupStatusResolved:
		switch next {
		case ClickReserveRollupStatusReopened, ClickReserveRollupStatusArchived:
			return true
		}
		return false
	case ClickReserveRollupStatusReopened:
		switch next {
		case ClickReserveRollupStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *ClickReserveRollup) MoveTo(next ClickReserveRollupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve rollup %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClickReserveRollup) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *ClickReserveRollup) NetVolume() float64 {
	return math.Round(float64(c.Sequence)*c.Margin*100) / 100
}

func (c *ClickReserveRollup) Copy() *ClickReserveRollup {
	return &ClickReserveRollup{
		Code:     c.Code,
		Label:    c.Label,
		Reviewer: c.Reviewer,
		Margin:   c.Margin,
		Unit:     c.Unit,
		VendorID: c.VendorID,
		Maximum:  c.Maximum,
		Sequence: c.Sequence,
		Status:   c.Status,
	}
}

func (c *ClickReserveRollup) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewClickReserveRollup starts a click reserve rollup in status open.
func NewClickReserveRollup(code string, label string) *ClickReserveRollup {
	return &ClickReserveRollup{
		Code:     code,
		Label:    label,
		Reviewer: "",
		Margin:   0.0,
		Unit:     "",
		VendorID: "",
		Maximum:  0.0,
		Sequence: 0,
		Status:   ClickReserveRollupStatusOpen,
	}
}

// ClickReserveRollupRule is a rule a click reserve rollup must pass. Check returns its problems, or none.
type ClickReserveRollupRule interface {
	Check(item *ClickReserveRollup) []string
}

type ClickReserveRollupCodePrefixRule struct {
	Prefix string
}

var _ ClickReserveRollupRule = (*ClickReserveRollupCodePrefixRule)(nil)

func (c *ClickReserveRollupCodePrefixRule) Check(item *ClickReserveRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ClickReserveRollupAllowedUnitRule struct {
	Allowed []string
}

var _ ClickReserveRollupRule = (*ClickReserveRollupAllowedUnitRule)(nil)

func (c *ClickReserveRollupAllowedUnitRule) Check(item *ClickReserveRollup) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is too long", item.Unit)}
	}
	return []string{}
}

type ClickReserveRollupRequiredLabelRule struct {
	Message string
}

var _ ClickReserveRollupRule = (*ClickReserveRollupRequiredLabelRule)(nil)

func (c *ClickReserveRollupRequiredLabelRule) Check(item *ClickReserveRollup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveRollupSequenceRangeRule struct {
	Min int
	Max int
}

var _ ClickReserveRollupRule = (*ClickReserveRollupSequenceRangeRule)(nil)

func (c *ClickReserveRollupSequenceRangeRule) Check(item *ClickReserveRollup) []string {
	value := item.Sequence
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClickReserveRollupLabelLengthRule struct {
	MaxLength int
}

var _ ClickReserveRollupRule = (*ClickReserveRollupLabelLengthRule)(nil)

func (c *ClickReserveRollupLabelLengthRule) Check(item *ClickReserveRollup) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveRollupCodeLengthRule struct {
	MaxLength int
}

var _ ClickReserveRollupRule = (*ClickReserveRollupCodeLengthRule)(nil)

func (c *ClickReserveRollupCodeLengthRule) Check(item *ClickReserveRollup) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClickReserveRollupValidator runs every rule of a click reserve rollup.
type ClickReserveRollupValidator struct {
	Rules []ClickReserveRollupRule
}

func (c *ClickReserveRollupValidator) Validate(item *ClickReserveRollup) []string {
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

func (c *ClickReserveRollupValidator) RequireValid(item *ClickReserveRollup) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveRollupValidator) ValidateAll(items []*ClickReserveRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveRollupValidator() *ClickReserveRollupValidator {
	return &ClickReserveRollupValidator{
		Rules: []ClickReserveRollupRule{
			&ClickReserveRollupCodePrefixRule{Prefix: "OPS"},
			&ClickReserveRollupAllowedUnitRule{Allowed: []string{"fallback", "weighted"}},
			&ClickReserveRollupRequiredLabelRule{Message: "click reserve rollup needs an entry"},
			&ClickReserveRollupSequenceRangeRule{Min: 32, Max: 64},
			&ClickReserveRollupLabelLengthRule{MaxLength: 120},
			&ClickReserveRollupCodeLengthRule{MaxLength: 255},
		},
	}
}

// ClickReserveRollupStore keeps click reserve rollups by code.
type ClickReserveRollupStore interface {
	Find(code string) (*ClickReserveRollup, bool)
	Save(item *ClickReserveRollup)
	Remove(code string) bool
	List() []*ClickReserveRollup
}

// MemoryClickReserveRollupStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveRollupStore struct {
	Items map[string]*ClickReserveRollup
	Order []string
}

var _ ClickReserveRollupStore = (*MemoryClickReserveRollupStore)(nil)

func (m *MemoryClickReserveRollupStore) Find(code string) (*ClickReserveRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveRollupStore) Save(item *ClickReserveRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveRollupStore) Remove(code string) bool {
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

func (m *MemoryClickReserveRollupStore) List() []*ClickReserveRollup {
	out := []*ClickReserveRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveRollupStore() ClickReserveRollupStore {
	return &MemoryClickReserveRollupStore{Items: map[string]*ClickReserveRollup{}, Order: []string{}}
}

// CachedClickReserveRollupStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveRollupStore struct {
	Inner  ClickReserveRollupStore
	Cache  *cache.TTLCache[*ClickReserveRollup]
	Hits   int
	Misses int
}

var _ ClickReserveRollupStore = (*CachedClickReserveRollupStore)(nil)

func (c *CachedClickReserveRollupStore) Find(code string) (*ClickReserveRollup, bool) {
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

func (c *CachedClickReserveRollupStore) Save(item *ClickReserveRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveRollupStore) List() []*ClickReserveRollup {
	return c.Inner.List()
}

func NewCachedClickReserveRollupStore(inner ClickReserveRollupStore, ttl int, clockValue clock.Clock) ClickReserveRollupStore {
	return &CachedClickReserveRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveRollup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveRollupQuery selects click reserve rollups. Empty fields match all.
type ClickReserveRollupQuery struct {
	Unit        string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (c *ClickReserveRollupQuery) Matches(item *ClickReserveRollup) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.Sequence < c.MinSequence {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveRollupQuery) Apply(items []*ClickReserveRollup) []*ClickReserveRollup {
	matched := collections.Filter(items, func(candidate *ClickReserveRollup) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveRollups(store ClickReserveRollupStore, query *ClickReserveRollupQuery) []*ClickReserveRollup {
	return query.Apply(store.List())
}

// ClickReserveRollupAdjuster is one step of the click reserve rollup calculation.
type ClickReserveRollupAdjuster interface {
	Describe() string
	Adjust(item *ClickReserveRollup, value float64) float64
}

type MinimumClickReserveRollupAdjuster struct {
	Minimum float64
}

var _ ClickReserveRollupAdjuster = (*MinimumClickReserveRollupAdjuster)(nil)

func (m *MinimumClickReserveRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClickReserveRollupAdjuster) Adjust(item *ClickReserveRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapClickReserveRollupAdjuster struct {
	Cap float64
}

var _ ClickReserveRollupAdjuster = (*CapClickReserveRollupAdjuster)(nil)

func (c *CapClickReserveRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClickReserveRollupAdjuster) Adjust(item *ClickReserveRollup, value float64) float64 {
	return min(value, c.Cap)
}

type UnitClickReserveRollupAdjuster struct {
	Factors map[string]float64
}

var _ ClickReserveRollupAdjuster = (*UnitClickReserveRollupAdjuster)(nil)

func (u *UnitClickReserveRollupAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitClickReserveRollupAdjuster) Adjust(item *ClickReserveRollup, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentClickReserveRollupAdjuster struct {
	Percent float64
}

var _ ClickReserveRollupAdjuster = (*PercentClickReserveRollupAdjuster)(nil)

func (p *PercentClickReserveRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClickReserveRollupAdjuster) Adjust(item *ClickReserveRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingClickReserveRollupAdjuster struct {
	Step float64
}

var _ ClickReserveRollupAdjuster = (*RoundingClickReserveRollupAdjuster)(nil)

func (r *RoundingClickReserveRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClickReserveRollupAdjuster) Adjust(item *ClickReserveRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ClickReserveRollupEngine runs the click reserve rollup steps in order and keeps a trace of each.
type ClickReserveRollupEngine struct {
	Steps   []ClickReserveRollupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveRollupEngine) Evaluate(item *ClickReserveRollup) float64 {
	current := item.NetVolume()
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

func (c *ClickReserveRollupEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveRollupEngine) EvaluateAll(items []*ClickReserveRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultClickReserveRollupEngine() *ClickReserveRollupEngine {
	return &ClickReserveRollupEngine{
		Steps: []ClickReserveRollupAdjuster{
			&MinimumClickReserveRollupAdjuster{Minimum: 1.2},
			&CapClickReserveRollupAdjuster{Cap: 36672.0},
			&UnitClickReserveRollupAdjuster{Factors: map[string]float64{"south": 1.35}},
			&PercentClickReserveRollupAdjuster{Percent: 2.7},
			&RoundingClickReserveRollupAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 71750.4,
	}
}

// ClickReserveRollupView how screens and exports show a click reserve rollup.
type ClickReserveRollupView struct {
	Code         string
	Label        string
	ReviewerText string
	Margin       string
	Unit         string
	VendorID     string
	MaximumText  string
	Sequence     string
	StatusLabel  string
}

func ToClickReserveRollupView(item *ClickReserveRollup) *ClickReserveRollupView {
	return &ClickReserveRollupView{
		Code:         text.Truncate(item.Code, 64),
		Label:        text.Truncate(item.Label, 64),
		ReviewerText: item.Reviewer,
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Unit:         text.Truncate(item.Unit, 64),
		VendorID:     item.VendorID,
		MaximumText:  strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Sequence:     strconv.Itoa(item.Sequence),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToClickReserveRollupViews(items []*ClickReserveRollup) []*ClickReserveRollupView {
	views := []*ClickReserveRollupView{}
	for _, item := range items {
		views = append(views, ToClickReserveRollupView(item))
	}
	return views
}

func SumClickReserveRollupView(view *ClickReserveRollupView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return parsedMargin + parsedMaximum + float64(parsedSequence), nil
}

// ClickReserveRollupService moves click reserve rollups through their life cycle and keeps a journal of what
// it did.
type ClickReserveRollupService struct {
	Store     ClickReserveRollupStore
	Validator *ClickReserveRollupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ClickReserveRollupEngine
}

func (c *ClickReserveRollupService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClickReserveRollupService) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve rollup %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClickReserveRollupStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *ClickReserveRollupService) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve rollup %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClickReserveRollupStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *ClickReserveRollupService) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("click reserve rollup %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ClickReserveRollupService) Sweep(cutoff int) int {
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

func NewClickReserveRollupService(store ClickReserveRollupStore, clockValue clock.Clock) *ClickReserveRollupService {
	return &ClickReserveRollupService{
		Store:     store,
		Validator: DefaultClickReserveRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultClickReserveRollupEngine(),
	}
}

// ClickReserveRollupBudgetFit counts how many amounts fit in a budget of 25176.0, in order.
func ClickReserveRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 25176.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ClickReserveRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergeClickReserveRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
