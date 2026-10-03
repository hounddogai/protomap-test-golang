package ledger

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

// AccrualTierStatus where a accrual tier is in its life cycle.
type AccrualTierStatus string

const (
	AccrualTierStatusDraft     AccrualTierStatus = "draft"
	AccrualTierStatusPending   AccrualTierStatus = "pending"
	AccrualTierStatusActive    AccrualTierStatus = "active"
	AccrualTierStatusSuspended AccrualTierStatus = "suspended"
	AccrualTierStatusClosed    AccrualTierStatus = "closed"
)

// AccrualTier is the record of a accrual tier and its current status.
type AccrualTier struct {
	Code       string
	Name       string
	Category   string
	EndsAt     int
	Minimum    float64
	Reviewer   string
	Brand      string
	Attributes map[string]string
	GraceDays  int
	Aisle      string
	Amount     float64
	Status     AccrualTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualTier) IsTerminal() bool {
	switch a.Status {
	case AccrualTierStatusClosed:
		return true
	}
	return false
}

func (a *AccrualTier) CanMoveTo(next AccrualTierStatus) bool {
	switch a.Status {
	case AccrualTierStatusDraft:
		switch next {
		case AccrualTierStatusPending, AccrualTierStatusSuspended:
			return true
		}
		return false
	case AccrualTierStatusPending:
		return next == AccrualTierStatusSuspended || next == AccrualTierStatusClosed
	case AccrualTierStatusActive:
		return next == AccrualTierStatusClosed
	case AccrualTierStatusSuspended:
		return next == AccrualTierStatusClosed
	}
	return false
}

func (a *AccrualTier) MoveTo(next AccrualTierStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual tier %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.EndsAt = int(time.Now().Unix())
	return nil
}

func (a *AccrualTier) Label() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Name)
}

func (a *AccrualTier) Attribute(key string, fallback string) string {
	found, ok := a.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (a *AccrualTier) WeightedTotal() float64 {
	return math.Round(float64(a.EndsAt)*a.Amount*100) / 100
}

func (a *AccrualTier) Copy() *AccrualTier {
	return &AccrualTier{
		Code:       a.Code,
		Name:       a.Name,
		Category:   a.Category,
		EndsAt:     a.EndsAt,
		Minimum:    a.Minimum,
		Reviewer:   a.Reviewer,
		Brand:      a.Brand,
		Attributes: a.Attributes,
		GraceDays:  a.GraceDays,
		Aisle:      a.Aisle,
		Amount:     a.Amount,
		Status:     a.Status,
	}
}

func (a *AccrualTier) GroupKey() string {
	return text.Normalize(a.Category)
}

// NewAccrualTier starts a accrual tier in status draft.
func NewAccrualTier(code string, name string) *AccrualTier {
	return &AccrualTier{
		Code:       code,
		Name:       name,
		Category:   "",
		EndsAt:     0,
		Minimum:    0.0,
		Reviewer:   "",
		Brand:      "",
		Attributes: map[string]string{},
		GraceDays:  0,
		Aisle:      "",
		Amount:     0.0,
		Status:     AccrualTierStatusDraft,
	}
}

// AccrualTierRule is a rule a accrual tier must pass. Check returns its problems, or none.
type AccrualTierRule interface {
	Check(item *AccrualTier) []string
}

type AccrualTierMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ AccrualTierRule = (*AccrualTierMinimumRangeRule)(nil)

func (a *AccrualTierMinimumRangeRule) Check(item *AccrualTier) []string {
	value := item.Minimum
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AccrualTierCodeLengthRule struct {
	MaxLength int
}

var _ AccrualTierRule = (*AccrualTierCodeLengthRule)(nil)

func (a *AccrualTierCodeLengthRule) Check(item *AccrualTier) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualTierRequiredReviewerRule struct {
	Message string
}

var _ AccrualTierRule = (*AccrualTierRequiredReviewerRule)(nil)

func (a *AccrualTierRequiredReviewerRule) Check(item *AccrualTier) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AccrualTierCodePrefixRule struct {
	Prefix string
}

var _ AccrualTierRule = (*AccrualTierCodePrefixRule)(nil)

func (a *AccrualTierCodePrefixRule) Check(item *AccrualTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AccrualTierNameLengthRule struct {
	MaxLength int
}

var _ AccrualTierRule = (*AccrualTierNameLengthRule)(nil)

func (a *AccrualTierNameLengthRule) Check(item *AccrualTier) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AccrualTierValidator runs every rule of a accrual tier.
type AccrualTierValidator struct {
	Rules []AccrualTierRule
}

func (a *AccrualTierValidator) Validate(item *AccrualTier) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AccrualTierValidator) RequireValid(item *AccrualTier) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualTierValidator) ValidateAll(items []*AccrualTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualTierValidator() *AccrualTierValidator {
	return &AccrualTierValidator{
		Rules: []AccrualTierRule{
			&AccrualTierMinimumRangeRule{Min: 6.5, Max: 4840.7},
			&AccrualTierCodeLengthRule{MaxLength: 16},
			&AccrualTierRequiredReviewerRule{Message: "accrual tier needs this field"},
			&AccrualTierCodePrefixRule{Prefix: "REF"},
			&AccrualTierNameLengthRule{MaxLength: 120},
		},
	}
}

// AccrualTierStore keeps accrual tiers by code.
type AccrualTierStore interface {
	Find(code string) (*AccrualTier, bool)
	Save(item *AccrualTier)
	Remove(code string) bool
	List() []*AccrualTier
}

// MemoryAccrualTierStore keeps records in memory, in the order they were first saved.
type MemoryAccrualTierStore struct {
	Items map[string]*AccrualTier
	Order []string
}

var _ AccrualTierStore = (*MemoryAccrualTierStore)(nil)

func (m *MemoryAccrualTierStore) Find(code string) (*AccrualTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualTierStore) Save(item *AccrualTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualTierStore) Remove(code string) bool {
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

func (m *MemoryAccrualTierStore) List() []*AccrualTier {
	out := []*AccrualTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualTierStore() AccrualTierStore {
	return &MemoryAccrualTierStore{Items: map[string]*AccrualTier{}, Order: []string{}}
}

// CachedAccrualTierStore serves reads from a short-lived cache in front of another store.
type CachedAccrualTierStore struct {
	Inner  AccrualTierStore
	Cache  *cache.TTLCache[*AccrualTier]
	Hits   int
	Misses int
}

var _ AccrualTierStore = (*CachedAccrualTierStore)(nil)

func (c *CachedAccrualTierStore) Find(code string) (*AccrualTier, bool) {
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

func (c *CachedAccrualTierStore) Save(item *AccrualTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualTierStore) List() []*AccrualTier {
	return c.Inner.List()
}

func NewCachedAccrualTierStore(inner AccrualTierStore, ttl int, clockValue clock.Clock) AccrualTierStore {
	return &CachedAccrualTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualTier](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualTierQuery selects accrual tiers. Empty fields match all.
type AccrualTierQuery struct {
	Category  string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (a *AccrualTierQuery) Matches(item *AccrualTier) bool {
	if a.Category != "" && text.Normalize(item.Category) != text.Normalize(a.Category) {
		return false
	}
	if item.Amount < a.MinAmount {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualTierQuery) Apply(items []*AccrualTier) []*AccrualTier {
	matched := collections.Filter(items, func(candidate *AccrualTier) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualTiers(store AccrualTierStore, query *AccrualTierQuery) []*AccrualTier {
	return query.Apply(store.List())
}

// AccrualTierAdjuster is one step of the accrual tier calculation.
type AccrualTierAdjuster interface {
	Describe() string
	Adjust(item *AccrualTier, value float64) float64
}

type TieredAccrualTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AccrualTierAdjuster = (*TieredAccrualTierAdjuster)(nil)

func (tata *TieredAccrualTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tata.Bounds))
}

func (tata *TieredAccrualTierAdjuster) Adjust(item *AccrualTier, value float64) float64 {
	for index := range len(tata.Bounds) {
		if value <= tata.Bounds[index] && index < len(tata.Rates) {
			return value * tata.Rates[index]
		}
	}
	return value
}

type CapAccrualTierAdjuster struct {
	Cap float64
}

var _ AccrualTierAdjuster = (*CapAccrualTierAdjuster)(nil)

func (c *CapAccrualTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAccrualTierAdjuster) Adjust(item *AccrualTier, value float64) float64 {
	return min(value, c.Cap)
}

type PercentAccrualTierAdjuster struct {
	Percent float64
}

var _ AccrualTierAdjuster = (*PercentAccrualTierAdjuster)(nil)

func (p *PercentAccrualTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAccrualTierAdjuster) Adjust(item *AccrualTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AccrualTierEngine runs the accrual tier steps in order and keeps a trace of each.
type AccrualTierEngine struct {
	Steps   []AccrualTierAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualTierEngine) Compute(item *AccrualTier) float64 {
	current := item.WeightedTotal()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AccrualTierEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualTierEngine) EvaluateAll(items []*AccrualTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAccrualTierEngine() *AccrualTierEngine {
	return &AccrualTierEngine{
		Steps: []AccrualTierAdjuster{
			&TieredAccrualTierAdjuster{Bounds: []float64{4392.0, 5482.0}, Rates: []float64{1.05, 1.14}},
			&CapAccrualTierAdjuster{Cap: 29645.0},
			&PercentAccrualTierAdjuster{Percent: 22.8},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 21276.3,
	}
}

// AccrualTierView how screens and exports show a accrual tier.
type AccrualTierView struct {
	Code          string
	Name          string
	Category      string
	EndsAt        string
	Minimum       string
	Reviewer      string
	BrandText     string
	GraceDaysText string
	Aisle         string
	Amount        string
	StatusLabel   string
}

func ToAccrualTierView(item *AccrualTier) *AccrualTierView {
	return &AccrualTierView{
		Code:          item.Code,
		Name:          item.Name,
		Category:      item.Category,
		EndsAt:        strconv.Itoa(item.EndsAt),
		Minimum:       strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Reviewer:      item.Reviewer,
		BrandText:     item.Brand,
		GraceDaysText: strconv.Itoa(item.GraceDays),
		Aisle:         item.Aisle,
		Amount:        strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualTierViews(items []*AccrualTier) []*AccrualTierView {
	views := []*AccrualTierView{}
	for _, item := range items {
		views = append(views, ToAccrualTierView(item))
	}
	return views
}

func SumAccrualTierView(view *AccrualTierView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedEndsAt) + parsedMinimum + float64(parsedGraceDays), nil
}

// AccrualTierDesk moves accrual tiers through their life cycle and keeps a journal of what it did.
type AccrualTierDesk struct {
	Store     AccrualTierStore
	Validator *AccrualTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AccrualTierEngine
}

func (a *AccrualTierDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AccrualTierDesk) Advance(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual tier %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AccrualTierStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (a *AccrualTierDesk) Complete(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual tier %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AccrualTierStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (a *AccrualTierDesk) Quote(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("accrual tier %v not found", code)
	}
	result := a.Engine.Compute(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AccrualTierDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewAccrualTierDesk(store AccrualTierStore, clockValue clock.Clock) *AccrualTierDesk {
	return &AccrualTierDesk{
		Store:     store,
		Validator: DefaultAccrualTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAccrualTierEngine(),
	}
}

// NormalizeAccrualTierCode puts a accrual tier code in its canonical AT- form.
func NormalizeAccrualTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AT-") {
		return clean
	}
	return fmt.Sprintf("AT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeAccrualTier runs the default retry policy against a probe that succeeds late.
func ProbeAccrualTier() int {
	policy := retry.DefaultPolicy("accrual-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// AccrualTierBudgetFit counts how many amounts fit in a budget of 92777.0, in order.
func AccrualTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 92777.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyAccrualTier names the band a accrual tier score falls in.
func ClassifyAccrualTier(score float64) string {
	if score < 11.6 {
		return "ok"
	}
	if score < 23.5 {
		return "critical"
	}
	if score < 70.1 {
		return "high"
	}
	return "low"
}
