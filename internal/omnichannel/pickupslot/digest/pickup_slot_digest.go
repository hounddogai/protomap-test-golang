// Package digest holds the pickup slot digest records of omnichannel's pickup slot work, and the rules,
// stores, and calculations around them.
package digest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotDigestStatus where a pickup slot digest is in its life cycle.
type PickupSlotDigestStatus string

const (
	PickupSlotDigestStatusOpen     PickupSlotDigestStatus = "open"
	PickupSlotDigestStatusInReview PickupSlotDigestStatus = "in_review"
	PickupSlotDigestStatusResolved PickupSlotDigestStatus = "resolved"
	PickupSlotDigestStatusReopened PickupSlotDigestStatus = "reopened"
	PickupSlotDigestStatusArchived PickupSlotDigestStatus = "archived"
)

// PickupSlotDigest is a pickup slot digest. Its code is unique within a tenant.
type PickupSlotDigest struct {
	Code         string
	Label        string
	Locale       string
	ExpiresAt    int
	Budget       float64
	LeadTimeDays int
	ShelfCode    string
	FloorValue   float64
	Region       string
	Status       PickupSlotDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotDigest) IsTerminal() bool {
	switch p.Status {
	case PickupSlotDigestStatusArchived:
		return true
	}
	return false
}

func (p *PickupSlotDigest) CanMoveTo(next PickupSlotDigestStatus) bool {
	switch p.Status {
	case PickupSlotDigestStatusOpen:
		return next == PickupSlotDigestStatusArchived
	case PickupSlotDigestStatusInReview:
		switch next {
		case PickupSlotDigestStatusReopened:
			return true
		}
		return false
	case PickupSlotDigestStatusResolved:
		switch next {
		case PickupSlotDigestStatusReopened, PickupSlotDigestStatusArchived:
			return true
		}
		return false
	case PickupSlotDigestStatusReopened:
		switch next {
		case PickupSlotDigestStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotDigest) MoveTo(next PickupSlotDigestStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot digest %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PickupSlotDigest) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PickupSlotDigest) AdjustedValue() float64 {
	return math.Round((float64(p.ExpiresAt)+float64(p.LeadTimeDays))*100) / 100
}

func (p *PickupSlotDigest) Copy() *PickupSlotDigest {
	return &PickupSlotDigest{
		Code:         p.Code,
		Label:        p.Label,
		Locale:       p.Locale,
		ExpiresAt:    p.ExpiresAt,
		Budget:       p.Budget,
		LeadTimeDays: p.LeadTimeDays,
		ShelfCode:    p.ShelfCode,
		FloorValue:   p.FloorValue,
		Region:       p.Region,
		Status:       p.Status,
	}
}

func (p *PickupSlotDigest) GroupKey() string {
	return text.Normalize(p.Locale)
}

// NewPickupSlotDigest starts a pickup slot digest in status open.
func NewPickupSlotDigest(code string, label string) *PickupSlotDigest {
	return &PickupSlotDigest{
		Code:         code,
		Label:        label,
		Locale:       "",
		ExpiresAt:    0,
		Budget:       0.0,
		LeadTimeDays: 0,
		ShelfCode:    "",
		FloorValue:   0.0,
		Region:       "",
		Status:       PickupSlotDigestStatusOpen,
	}
}

// PickupSlotDigestRule is a rule a pickup slot digest must pass. Check returns its problems, or none.
type PickupSlotDigestRule interface {
	Check(item *PickupSlotDigest) []string
}

type PickupSlotDigestLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ PickupSlotDigestRule = (*PickupSlotDigestLeadTimeDaysRangeRule)(nil)

func (p *PickupSlotDigestLeadTimeDaysRangeRule) Check(item *PickupSlotDigest) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, p.Max))
	}
	return problems
}

type PickupSlotDigestCodePrefixRule struct {
	Prefix string
}

var _ PickupSlotDigestRule = (*PickupSlotDigestCodePrefixRule)(nil)

func (p *PickupSlotDigestCodePrefixRule) Check(item *PickupSlotDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PickupSlotDigestShelfCodeLengthRule struct {
	MaxLength int
}

var _ PickupSlotDigestRule = (*PickupSlotDigestShelfCodeLengthRule)(nil)

func (p *PickupSlotDigestShelfCodeLengthRule) Check(item *PickupSlotDigest) []string {
	size := len(item.ShelfCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotDigestRequiredShelfCodeRule struct {
	Message string
}

var _ PickupSlotDigestRule = (*PickupSlotDigestRequiredShelfCodeRule)(nil)

func (p *PickupSlotDigestRequiredShelfCodeRule) Check(item *PickupSlotDigest) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotDigestFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ PickupSlotDigestRule = (*PickupSlotDigestFloorValueRangeRule)(nil)

func (p *PickupSlotDigestFloorValueRangeRule) Check(item *PickupSlotDigest) []string {
	value := item.FloorValue
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, p.Max))
	}
	return problems
}

// PickupSlotDigestValidator runs every rule of a pickup slot digest.
type PickupSlotDigestValidator struct {
	Rules []PickupSlotDigestRule
}

func (p *PickupSlotDigestValidator) Validate(item *PickupSlotDigest) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotDigestValidator) RequireValid(item *PickupSlotDigest) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotDigestValidator) ValidateAll(items []*PickupSlotDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotDigestValidator() *PickupSlotDigestValidator {
	return &PickupSlotDigestValidator{
		Rules: []PickupSlotDigestRule{
			&PickupSlotDigestLeadTimeDaysRangeRule{Min: 64, Max: 1000},
			&PickupSlotDigestCodePrefixRule{Prefix: "ACM"},
			&PickupSlotDigestShelfCodeLengthRule{MaxLength: 1000},
			&PickupSlotDigestRequiredShelfCodeRule{Message: "pickup slot digest needs a value"},
			&PickupSlotDigestFloorValueRangeRule{Min: 4.5, Max: 3056.7},
		},
	}
}

// PickupSlotDigestStore keeps pickup slot digests by code.
type PickupSlotDigestStore interface {
	Find(code string) (*PickupSlotDigest, bool)
	Save(item *PickupSlotDigest)
	Remove(code string) bool
	List() []*PickupSlotDigest
}

// MemoryPickupSlotDigestStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotDigestStore struct {
	Items map[string]*PickupSlotDigest
	Order []string
}

var _ PickupSlotDigestStore = (*MemoryPickupSlotDigestStore)(nil)

func (m *MemoryPickupSlotDigestStore) Find(code string) (*PickupSlotDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotDigestStore) Save(item *PickupSlotDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotDigestStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotDigestStore) List() []*PickupSlotDigest {
	out := []*PickupSlotDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotDigestStore() PickupSlotDigestStore {
	return &MemoryPickupSlotDigestStore{Items: map[string]*PickupSlotDigest{}, Order: []string{}}
}

// CachedPickupSlotDigestStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotDigestStore struct {
	Inner  PickupSlotDigestStore
	Cache  *cache.TTLCache[*PickupSlotDigest]
	Hits   int
	Misses int
}

var _ PickupSlotDigestStore = (*CachedPickupSlotDigestStore)(nil)

func (c *CachedPickupSlotDigestStore) Find(code string) (*PickupSlotDigest, bool) {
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

func (c *CachedPickupSlotDigestStore) Save(item *PickupSlotDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotDigestStore) List() []*PickupSlotDigest {
	return c.Inner.List()
}

func NewCachedPickupSlotDigestStore(inner PickupSlotDigestStore, ttl int, clockValue clock.Clock) PickupSlotDigestStore {
	return &CachedPickupSlotDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotDigest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotDigestQuery selects pickup slot digests. Empty fields match all.
type PickupSlotDigestQuery struct {
	Locale       string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (p *PickupSlotDigestQuery) Matches(item *PickupSlotDigest) bool {
	if p.Locale != "" && text.Normalize(item.Locale) != text.Normalize(p.Locale) {
		return false
	}
	if item.ExpiresAt < p.MinExpiresAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotDigestQuery) Apply(items []*PickupSlotDigest) []*PickupSlotDigest {
	matched := collections.Filter(items, func(candidate *PickupSlotDigest) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotDigests(store PickupSlotDigestStore, query *PickupSlotDigestQuery) []*PickupSlotDigest {
	return query.Apply(store.List())
}

// PickupSlotDigestAdjuster is one step of the pickup slot digest calculation.
type PickupSlotDigestAdjuster interface {
	Describe() string
	Adjust(item *PickupSlotDigest, value float64) float64
}

type TieredPickupSlotDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PickupSlotDigestAdjuster = (*TieredPickupSlotDigestAdjuster)(nil)

func (tpsda *TieredPickupSlotDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsda.Bounds))
}

func (tpsda *TieredPickupSlotDigestAdjuster) Adjust(item *PickupSlotDigest, value float64) float64 {
	for index := range len(tpsda.Bounds) {
		if value <= tpsda.Bounds[index] && index < len(tpsda.Rates) {
			return value * tpsda.Rates[index]
		}
	}
	return value
}

type FlaggedPickupSlotDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PickupSlotDigestAdjuster = (*FlaggedPickupSlotDigestAdjuster)(nil)

func (f *FlaggedPickupSlotDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPickupSlotDigestAdjuster) Adjust(item *PickupSlotDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LocalePickupSlotDigestAdjuster struct {
	Factors map[string]float64
}

var _ PickupSlotDigestAdjuster = (*LocalePickupSlotDigestAdjuster)(nil)

func (l *LocalePickupSlotDigestAdjuster) Describe() string {
	return "by locale"
}

func (l *LocalePickupSlotDigestAdjuster) Adjust(item *PickupSlotDigest, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentPickupSlotDigestAdjuster struct {
	Percent float64
}

var _ PickupSlotDigestAdjuster = (*PercentPickupSlotDigestAdjuster)(nil)

func (p *PercentPickupSlotDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPickupSlotDigestAdjuster) Adjust(item *PickupSlotDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapPickupSlotDigestAdjuster struct {
	Cap float64
}

var _ PickupSlotDigestAdjuster = (*CapPickupSlotDigestAdjuster)(nil)

func (c *CapPickupSlotDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPickupSlotDigestAdjuster) Adjust(item *PickupSlotDigest, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumPickupSlotDigestAdjuster struct {
	Minimum float64
}

var _ PickupSlotDigestAdjuster = (*MinimumPickupSlotDigestAdjuster)(nil)

func (m *MinimumPickupSlotDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPickupSlotDigestAdjuster) Adjust(item *PickupSlotDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PickupSlotDigestEngine runs the pickup slot digest steps in order and keeps a trace of each.
type PickupSlotDigestEngine struct {
	Steps   []PickupSlotDigestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PickupSlotDigestEngine) Run(item *PickupSlotDigest) float64 {
	current := item.AdjustedValue()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PickupSlotDigestEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PickupSlotDigestEngine) EvaluateAll(items []*PickupSlotDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPickupSlotDigestEngine(flagsValue *flags.Registry) *PickupSlotDigestEngine {
	return &PickupSlotDigestEngine{
		Steps: []PickupSlotDigestAdjuster{
			&TieredPickupSlotDigestAdjuster{
				Bounds: []float64{3638.0, 6674.0, 6830.0},
				Rates:  []float64{0.84, 1.0, 1.1},
			},
			&FlaggedPickupSlotDigestAdjuster{
				Flags:   flagsValue,
				Flag:    "pickup-slot-digest-regional",
				Percent: 0.9,
			},
			&LocalePickupSlotDigestAdjuster{
				Factors: map[string]float64{"east": 0.74, "online": 0.78, "central": 0.98},
			},
			&PercentPickupSlotDigestAdjuster{Percent: -20.2},
			&CapPickupSlotDigestAdjuster{Cap: 26701.0},
			&MinimumPickupSlotDigestAdjuster{Minimum: 47.9},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 58177.4,
	}
}

// PickupSlotDigestView how screens and exports show a pickup slot digest.
type PickupSlotDigestView struct {
	Code           string
	LabelText      string
	Locale         string
	ExpiresAt      string
	BudgetText     string
	LeadTimeDays   string
	ShelfCodeText  string
	FloorValueText string
	Region         string
	StatusLabel    string
}

func ToPickupSlotDigestView(item *PickupSlotDigest) *PickupSlotDigestView {
	return &PickupSlotDigestView{
		Code:           item.Code,
		LabelText:      item.Label,
		Locale:         text.Truncate(item.Locale, 120),
		ExpiresAt:      strconv.Itoa(item.ExpiresAt),
		BudgetText:     strconv.FormatFloat(item.Budget, 'f', 2, 64),
		LeadTimeDays:   strconv.Itoa(item.LeadTimeDays),
		ShelfCodeText:  text.Truncate(item.ShelfCode, 40),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Region:         text.Truncate(item.Region, 120),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotDigestViews(items []*PickupSlotDigest) []*PickupSlotDigestView {
	views := []*PickupSlotDigestView{}
	for _, item := range items {
		views = append(views, ToPickupSlotDigestView(item))
	}
	return views
}

func SumPickupSlotDigestView(view *PickupSlotDigestView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedExpiresAt) + parsedBudget + float64(parsedLeadTimeDays), nil
}

// PickupSlotDigestDesk moves pickup slot digests through their life cycle and keeps a journal of what it did.
type PickupSlotDigestDesk struct {
	Store     PickupSlotDigestStore
	Validator *PickupSlotDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PickupSlotDigestEngine
}

func (p *PickupSlotDigestDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PickupSlotDigestDesk) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot digest %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PickupSlotDigestStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (p *PickupSlotDigestDesk) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot digest %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PickupSlotDigestStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (p *PickupSlotDigestDesk) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pickup slot digest %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PickupSlotDigestDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPickupSlotDigestDesk(store PickupSlotDigestStore, clockValue clock.Clock, flagsValue *flags.Registry) *PickupSlotDigestDesk {
	return &PickupSlotDigestDesk{
		Store:     store,
		Validator: DefaultPickupSlotDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPickupSlotDigestEngine(flagsValue),
	}
}

// NormalizePickupSlotDigestCode puts a pickup slot digest code in its canonical PSD- form.
func NormalizePickupSlotDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PSD-") {
		return clean
	}
	return fmt.Sprintf("PSD-%v", strings.ReplaceAll(clean, " ", "-"))
}

// PickupSlotDigestBudgetFit counts how many amounts fit in a budget of 76385.0, in order.
func PickupSlotDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 76385.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbePickupSlotDigest runs the default retry policy against a probe that succeeds late.
func ProbePickupSlotDigest() int {
	policy := retry.DefaultPolicy("pickup-slot-digest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergePickupSlotDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
