// Package estimate holds the onboarding estimate records of vendorhub's onboarding work, and the rules,
// stores, and calculations around them.
package estimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingEstimateStatus where a onboarding estimate is in its life cycle.
type OnboardingEstimateStatus string

const (
	OnboardingEstimateStatusProposed  OnboardingEstimateStatus = "proposed"
	OnboardingEstimateStatusApproved  OnboardingEstimateStatus = "approved"
	OnboardingEstimateStatusRejected  OnboardingEstimateStatus = "rejected"
	OnboardingEstimateStatusWithdrawn OnboardingEstimateStatus = "withdrawn"
)

// OnboardingEstimate is a onboarding estimate as the onboarding team keeps it.
type OnboardingEstimate struct {
	Code         string
	Name         string
	ContactEmail string
	DiscountRate float64
	LeadTimeDays int
	Timezone     string
	Sequence     int
	CreatedAt    int
	ExpiresAt    int
	Attempts     int
	Status       OnboardingEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingEstimate) IsTerminal() bool {
	switch o.Status {
	case OnboardingEstimateStatusWithdrawn:
		return true
	}
	return false
}

func (o *OnboardingEstimate) CanMoveTo(next OnboardingEstimateStatus) bool {
	switch o.Status {
	case OnboardingEstimateStatusProposed:
		return next == OnboardingEstimateStatusRejected || next == OnboardingEstimateStatusWithdrawn
	case OnboardingEstimateStatusApproved:
		return next == OnboardingEstimateStatusRejected || next == OnboardingEstimateStatusWithdrawn
	case OnboardingEstimateStatusRejected:
		switch next {
		case OnboardingEstimateStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingEstimate) MoveTo(next OnboardingEstimateStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding estimate %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.CreatedAt = int(time.Now().Unix())
	return nil
}

func (o *OnboardingEstimate) Label() string {
	return fmt.Sprintf("%v (%v)", o.Code, o.Name)
}

func (o *OnboardingEstimate) ProjectedVolume() float64 {
	return math.Round((float64(o.ExpiresAt)+float64(o.Sequence))*100) / 100
}

func (o *OnboardingEstimate) Copy() *OnboardingEstimate {
	return &OnboardingEstimate{
		Code:         o.Code,
		Name:         o.Name,
		ContactEmail: o.ContactEmail,
		DiscountRate: o.DiscountRate,
		LeadTimeDays: o.LeadTimeDays,
		Timezone:     o.Timezone,
		Sequence:     o.Sequence,
		CreatedAt:    o.CreatedAt,
		ExpiresAt:    o.ExpiresAt,
		Attempts:     o.Attempts,
		Status:       o.Status,
	}
}

func (o *OnboardingEstimate) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOnboardingEstimate starts a onboarding estimate in status proposed.
func NewOnboardingEstimate(code string, name string) *OnboardingEstimate {
	return &OnboardingEstimate{
		Code:         code,
		Name:         name,
		ContactEmail: "",
		DiscountRate: 0.0,
		LeadTimeDays: 0,
		Timezone:     "",
		Sequence:     0,
		CreatedAt:    0,
		ExpiresAt:    0,
		Attempts:     0,
		Status:       OnboardingEstimateStatusProposed,
	}
}

// OnboardingEstimateRule is a rule a onboarding estimate must pass. Check returns its problems, or none.
type OnboardingEstimateRule interface {
	Check(item *OnboardingEstimate) []string
}

type OnboardingEstimateCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ OnboardingEstimateRule = (*OnboardingEstimateCreatedAtRangeRule)(nil)

func (o *OnboardingEstimateCreatedAtRangeRule) Check(item *OnboardingEstimate) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, o.Max))
	}
	return problems
}

type OnboardingEstimateCodePrefixRule struct {
	Prefix string
}

var _ OnboardingEstimateRule = (*OnboardingEstimateCodePrefixRule)(nil)

func (o *OnboardingEstimateCodePrefixRule) Check(item *OnboardingEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OnboardingEstimateNameLengthRule struct {
	MaxLength int
}

var _ OnboardingEstimateRule = (*OnboardingEstimateNameLengthRule)(nil)

func (o *OnboardingEstimateNameLengthRule) Check(item *OnboardingEstimate) []string {
	size := len(item.Name)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

// OnboardingEstimateValidator runs every rule of a onboarding estimate.
type OnboardingEstimateValidator struct {
	Rules []OnboardingEstimateRule
}

func (o *OnboardingEstimateValidator) Validate(item *OnboardingEstimate) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OnboardingEstimateValidator) RequireValid(item *OnboardingEstimate) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingEstimateValidator) ValidateAll(items []*OnboardingEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingEstimateValidator() *OnboardingEstimateValidator {
	return &OnboardingEstimateValidator{
		Rules: []OnboardingEstimateRule{
			&OnboardingEstimateCreatedAtRangeRule{Min: 32, Max: 1000},
			&OnboardingEstimateCodePrefixRule{Prefix: "X"},
			&OnboardingEstimateNameLengthRule{MaxLength: 16},
		},
	}
}

// OnboardingEstimateStore keeps onboarding estimates by code.
type OnboardingEstimateStore interface {
	Find(code string) (*OnboardingEstimate, bool)
	Save(item *OnboardingEstimate)
	Remove(code string) bool
	List() []*OnboardingEstimate
}

// MemoryOnboardingEstimateStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingEstimateStore struct {
	Items map[string]*OnboardingEstimate
	Order []string
}

var _ OnboardingEstimateStore = (*MemoryOnboardingEstimateStore)(nil)

func (m *MemoryOnboardingEstimateStore) Find(code string) (*OnboardingEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingEstimateStore) Save(item *OnboardingEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingEstimateStore) Remove(code string) bool {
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

func (m *MemoryOnboardingEstimateStore) List() []*OnboardingEstimate {
	out := []*OnboardingEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingEstimateStore() OnboardingEstimateStore {
	return &MemoryOnboardingEstimateStore{Items: map[string]*OnboardingEstimate{}, Order: []string{}}
}

// CachedOnboardingEstimateStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingEstimateStore struct {
	Inner  OnboardingEstimateStore
	Cache  *cache.TTLCache[*OnboardingEstimate]
	Hits   int
	Misses int
}

var _ OnboardingEstimateStore = (*CachedOnboardingEstimateStore)(nil)

func (c *CachedOnboardingEstimateStore) Find(code string) (*OnboardingEstimate, bool) {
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

func (c *CachedOnboardingEstimateStore) Save(item *OnboardingEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingEstimateStore) List() []*OnboardingEstimate {
	return c.Inner.List()
}

func NewCachedOnboardingEstimateStore(inner OnboardingEstimateStore, ttl int, clockValue clock.Clock) OnboardingEstimateStore {
	return &CachedOnboardingEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingEstimate](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingEstimateQuery selects onboarding estimates. Empty fields match all.
type OnboardingEstimateQuery struct {
	Name         string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (o *OnboardingEstimateQuery) Matches(item *OnboardingEstimate) bool {
	if o.Name != "" && text.Normalize(item.Name) != text.Normalize(o.Name) {
		return false
	}
	if item.CreatedAt < o.MinCreatedAt {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingEstimateQuery) Apply(items []*OnboardingEstimate) []*OnboardingEstimate {
	matched := collections.Filter(items, func(candidate *OnboardingEstimate) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingEstimates(store OnboardingEstimateStore, query *OnboardingEstimateQuery) []*OnboardingEstimate {
	return query.Apply(store.List())
}

// OnboardingEstimateFactor is one step of the onboarding estimate calculation.
type OnboardingEstimateFactor interface {
	Describe() string
	Adjust(item *OnboardingEstimate, value float64) float64
}

type TieredOnboardingEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OnboardingEstimateFactor = (*TieredOnboardingEstimateAdjuster)(nil)

func (toea *TieredOnboardingEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(toea.Bounds))
}

func (toea *TieredOnboardingEstimateAdjuster) Adjust(item *OnboardingEstimate, value float64) float64 {
	for index := range len(toea.Bounds) {
		if value <= toea.Bounds[index] && index < len(toea.Rates) {
			return value * toea.Rates[index]
		}
	}
	return value
}

type MinimumOnboardingEstimateAdjuster struct {
	Minimum float64
}

var _ OnboardingEstimateFactor = (*MinimumOnboardingEstimateAdjuster)(nil)

func (m *MinimumOnboardingEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingEstimateAdjuster) Adjust(item *OnboardingEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type OnboardingEstimateExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ OnboardingEstimateFactor = (*OnboardingEstimateExpiresAtOffsetAdjuster)(nil)

func (o *OnboardingEstimateExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", o.Weight)
}

func (o *OnboardingEstimateExpiresAtOffsetAdjuster) Adjust(item *OnboardingEstimate, value float64) float64 {
	return value + float64(item.ExpiresAt)*o.Weight
}

type NameOnboardingEstimateAdjuster struct {
	Factors map[string]float64
}

var _ OnboardingEstimateFactor = (*NameOnboardingEstimateAdjuster)(nil)

func (n *NameOnboardingEstimateAdjuster) Describe() string {
	return "by name"
}

func (n *NameOnboardingEstimateAdjuster) Adjust(item *OnboardingEstimate, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentOnboardingEstimateAdjuster struct {
	Percent float64
}

var _ OnboardingEstimateFactor = (*PercentOnboardingEstimateAdjuster)(nil)

func (p *PercentOnboardingEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOnboardingEstimateAdjuster) Adjust(item *OnboardingEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingOnboardingEstimateAdjuster struct {
	Step float64
}

var _ OnboardingEstimateFactor = (*RoundingOnboardingEstimateAdjuster)(nil)

func (r *RoundingOnboardingEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOnboardingEstimateAdjuster) Adjust(item *OnboardingEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// OnboardingEstimateEngine runs the onboarding estimate steps in order and keeps a trace of each.
type OnboardingEstimateEngine struct {
	Steps   []OnboardingEstimateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingEstimateEngine) Compute(item *OnboardingEstimate) float64 {
	current := item.ProjectedVolume()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OnboardingEstimateEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingEstimateEngine) EvaluateAll(items []*OnboardingEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Compute(item)
	}
	return results
}

func DefaultOnboardingEstimateEngine() *OnboardingEstimateEngine {
	return &OnboardingEstimateEngine{
		Steps: []OnboardingEstimateFactor{
			&TieredOnboardingEstimateAdjuster{
				Bounds: []float64{5653.0, 5750.0, 8338.0},
				Rates:  []float64{0.8, 1.1, 0.89},
			},
			&MinimumOnboardingEstimateAdjuster{Minimum: 14.8},
			&OnboardingEstimateExpiresAtOffsetAdjuster{Weight: 1.93},
			&NameOnboardingEstimateAdjuster{
				Factors: map[string]float64{"east": 1.11, "north": 0.79, "online": 1.24},
			},
			&PercentOnboardingEstimateAdjuster{Percent: -0.1},
			&RoundingOnboardingEstimateAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 54774.4,
	}
}

// OnboardingEstimateView how screens and exports show a onboarding estimate.
type OnboardingEstimateView struct {
	CodeText      string
	Name          string
	ContactEmail  string
	DiscountRate  string
	LeadTimeDays  string
	TimezoneText  string
	Sequence      string
	CreatedAt     string
	ExpiresAtText string
	Attempts      string
	StatusLabel   string
}

func ToOnboardingEstimateView(item *OnboardingEstimate) *OnboardingEstimateView {
	return &OnboardingEstimateView{
		CodeText:      item.Code,
		Name:          item.Name,
		ContactEmail:  item.ContactEmail,
		DiscountRate:  strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		TimezoneText:  item.Timezone,
		Sequence:      strconv.Itoa(item.Sequence),
		CreatedAt:     strconv.Itoa(item.CreatedAt),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		Attempts:      strconv.Itoa(item.Attempts),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingEstimateViews(items []*OnboardingEstimate) []*OnboardingEstimateView {
	views := []*OnboardingEstimateView{}
	for _, item := range items {
		views = append(views, ToOnboardingEstimateView(item))
	}
	return views
}

func SumOnboardingEstimateView(view *OnboardingEstimateView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return parsedDiscountRate + float64(parsedLeadTimeDays) + float64(parsedSequence), nil
}

// OnboardingEstimateCoordinator moves onboarding estimates through their life cycle and keeps a journal of
// what it did.
type OnboardingEstimateCoordinator struct {
	Store     OnboardingEstimateStore
	Validator *OnboardingEstimateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OnboardingEstimateEngine
}

func (o *OnboardingEstimateCoordinator) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OnboardingEstimateCoordinator) Advance(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding estimate %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OnboardingEstimateStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (o *OnboardingEstimateCoordinator) Close(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding estimate %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OnboardingEstimateStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (o *OnboardingEstimateCoordinator) Score(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("onboarding estimate %v not found", code)
	}
	result := o.Engine.Compute(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OnboardingEstimateCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOnboardingEstimateCoordinator(store OnboardingEstimateStore, clockValue clock.Clock) *OnboardingEstimateCoordinator {
	return &OnboardingEstimateCoordinator{
		Store:     store,
		Validator: DefaultOnboardingEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOnboardingEstimateEngine(),
	}
}

// ProbeOnboardingEstimate runs the default retry policy against a probe that succeeds late.
func ProbeOnboardingEstimate() int {
	policy := retry.DefaultPolicy("onboarding-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyOnboardingEstimate names the band a onboarding estimate score falls in.
func ClassifyOnboardingEstimate(score float64) string {
	if score < 14.0 {
		return "elevated"
	}
	if score < 41.9 {
		return "minimal"
	}
	if score < 45.8 {
		return "ok"
	}
	if score < 56.4 {
		return "watch"
	}
	return "critical"
}

func MergeOnboardingEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeOnboardingEstimateCode puts a onboarding estimate code in its canonical OE- form.
func NormalizeOnboardingEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OE-") {
		return clean
	}
	return fmt.Sprintf("OE-%v", strings.ReplaceAll(clean, " ", "-"))
}
