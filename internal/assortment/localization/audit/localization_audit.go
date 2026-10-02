// Package audit holds the localization audit records of assortment's localization work, and the rules,
// stores, and calculations around them.
package audit

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationAuditStatus where a localization audit is in its life cycle.
type LocalizationAuditStatus string

const (
	LocalizationAuditStatusDraft     LocalizationAuditStatus = "draft"
	LocalizationAuditStatusPending   LocalizationAuditStatus = "pending"
	LocalizationAuditStatusActive    LocalizationAuditStatus = "active"
	LocalizationAuditStatusSuspended LocalizationAuditStatus = "suspended"
	LocalizationAuditStatusClosed    LocalizationAuditStatus = "closed"
)

// LocalizationAudit is the record of a localization audit and its current status.
type LocalizationAudit struct {
	Code       string
	Name       string
	BasketSize int
	Limit      int
	Maximum    float64
	Country    string
	Discount   float64
	Status     LocalizationAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationAudit) IsTerminal() bool {
	switch l.Status {
	case LocalizationAuditStatusClosed:
		return true
	}
	return false
}

func (l *LocalizationAudit) CanMoveTo(next LocalizationAuditStatus) bool {
	switch l.Status {
	case LocalizationAuditStatusDraft:
		return next == LocalizationAuditStatusClosed
	case LocalizationAuditStatusPending:
		return next == LocalizationAuditStatusActive
	case LocalizationAuditStatusActive:
		switch next {
		case LocalizationAuditStatusClosed:
			return true
		}
		return false
	case LocalizationAuditStatusSuspended:
		return next == LocalizationAuditStatusClosed
	}
	return false
}

func (l *LocalizationAudit) MoveTo(next LocalizationAuditStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization audit %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LocalizationAudit) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *LocalizationAudit) NetValue() float64 {
	return math.Round((float64(l.Limit)+l.Discount)*100) / 100
}

func (l *LocalizationAudit) Copy() *LocalizationAudit {
	return &LocalizationAudit{
		Code:       l.Code,
		Name:       l.Name,
		BasketSize: l.BasketSize,
		Limit:      l.Limit,
		Maximum:    l.Maximum,
		Country:    l.Country,
		Discount:   l.Discount,
		Status:     l.Status,
	}
}

func (l *LocalizationAudit) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewLocalizationAudit starts a localization audit in status draft.
func NewLocalizationAudit(code string, name string) *LocalizationAudit {
	return &LocalizationAudit{
		Code:       code,
		Name:       name,
		BasketSize: 0,
		Limit:      0,
		Maximum:    0.0,
		Country:    "",
		Discount:   0.0,
		Status:     LocalizationAuditStatusDraft,
	}
}

// LocalizationAuditRule is a rule a localization audit must pass. Check returns its problems, or none.
type LocalizationAuditRule interface {
	Check(item *LocalizationAudit) []string
}

type LocalizationAuditRequiredCodeRule struct {
	Message string
}

var _ LocalizationAuditRule = (*LocalizationAuditRequiredCodeRule)(nil)

func (l *LocalizationAuditRequiredCodeRule) Check(item *LocalizationAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationAuditRequiredCountryRule struct {
	Message string
}

var _ LocalizationAuditRule = (*LocalizationAuditRequiredCountryRule)(nil)

func (l *LocalizationAuditRequiredCountryRule) Check(item *LocalizationAudit) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationAuditNameLengthRule struct {
	MaxLength int
}

var _ LocalizationAuditRule = (*LocalizationAuditNameLengthRule)(nil)

func (l *LocalizationAuditNameLengthRule) Check(item *LocalizationAudit) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationAuditDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ LocalizationAuditRule = (*LocalizationAuditDiscountRangeRule)(nil)

func (l *LocalizationAuditDiscountRangeRule) Check(item *LocalizationAudit) []string {
	value := item.Discount
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, l.Max))
	}
	return problems
}

// LocalizationAuditValidator runs every rule of a localization audit.
type LocalizationAuditValidator struct {
	Rules []LocalizationAuditRule
}

func (l *LocalizationAuditValidator) Validate(item *LocalizationAudit) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LocalizationAuditValidator) RequireValid(item *LocalizationAudit) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationAuditValidator) ValidateAll(items []*LocalizationAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationAuditValidator() *LocalizationAuditValidator {
	return &LocalizationAuditValidator{
		Rules: []LocalizationAuditRule{
			&LocalizationAuditRequiredCodeRule{Message: "localization audit needs this field"},
			&LocalizationAuditRequiredCountryRule{Message: "localization audit needs an entry"},
			&LocalizationAuditNameLengthRule{MaxLength: 32},
			&LocalizationAuditDiscountRangeRule{Min: 2.0, Max: 2452.7},
		},
	}
}

// LocalizationAuditStore keeps localization audits by code.
type LocalizationAuditStore interface {
	Find(code string) (*LocalizationAudit, bool)
	Save(item *LocalizationAudit)
	Remove(code string) bool
	List() []*LocalizationAudit
}

// MemoryLocalizationAuditStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationAuditStore struct {
	Items map[string]*LocalizationAudit
	Order []string
}

var _ LocalizationAuditStore = (*MemoryLocalizationAuditStore)(nil)

func (m *MemoryLocalizationAuditStore) Find(code string) (*LocalizationAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationAuditStore) Save(item *LocalizationAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationAuditStore) Remove(code string) bool {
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

func (m *MemoryLocalizationAuditStore) List() []*LocalizationAudit {
	out := []*LocalizationAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationAuditStore() LocalizationAuditStore {
	return &MemoryLocalizationAuditStore{Items: map[string]*LocalizationAudit{}, Order: []string{}}
}

// CachedLocalizationAuditStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationAuditStore struct {
	Inner  LocalizationAuditStore
	Cache  *cache.TTLCache[*LocalizationAudit]
	Hits   int
	Misses int
}

var _ LocalizationAuditStore = (*CachedLocalizationAuditStore)(nil)

func (c *CachedLocalizationAuditStore) Find(code string) (*LocalizationAudit, bool) {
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

func (c *CachedLocalizationAuditStore) Save(item *LocalizationAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationAuditStore) List() []*LocalizationAudit {
	return c.Inner.List()
}

func NewCachedLocalizationAuditStore(inner LocalizationAuditStore, ttl int, clockValue clock.Clock) LocalizationAuditStore {
	return &CachedLocalizationAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationAudit](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationAuditQuery selects localization audits. Empty fields match all.
type LocalizationAuditQuery struct {
	Country  string
	MinLimit int
	Statuses []string
	Limit    int
}

func (l *LocalizationAuditQuery) Matches(item *LocalizationAudit) bool {
	if l.Country != "" && text.Normalize(item.Country) != text.Normalize(l.Country) {
		return false
	}
	if item.Limit < l.MinLimit {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationAuditQuery) Apply(items []*LocalizationAudit) []*LocalizationAudit {
	matched := collections.Filter(items, func(candidate *LocalizationAudit) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationAudits(store LocalizationAuditStore, query *LocalizationAuditQuery) []*LocalizationAudit {
	return query.Apply(store.List())
}

// LocalizationAuditStep is one step of the localization audit calculation.
type LocalizationAuditStep interface {
	Describe() string
	Adjust(item *LocalizationAudit, value float64) float64
}

type MinimumLocalizationAuditAdjuster struct {
	Minimum float64
}

var _ LocalizationAuditStep = (*MinimumLocalizationAuditAdjuster)(nil)

func (m *MinimumLocalizationAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLocalizationAuditAdjuster) Adjust(item *LocalizationAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedLocalizationAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LocalizationAuditStep = (*FlaggedLocalizationAuditAdjuster)(nil)

func (f *FlaggedLocalizationAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLocalizationAuditAdjuster) Adjust(item *LocalizationAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CountryLocalizationAuditAdjuster struct {
	Factors map[string]float64
}

var _ LocalizationAuditStep = (*CountryLocalizationAuditAdjuster)(nil)

func (c *CountryLocalizationAuditAdjuster) Describe() string {
	return "by country"
}

func (c *CountryLocalizationAuditAdjuster) Adjust(item *LocalizationAudit, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingLocalizationAuditAdjuster struct {
	Step float64
}

var _ LocalizationAuditStep = (*RoundingLocalizationAuditAdjuster)(nil)

func (r *RoundingLocalizationAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLocalizationAuditAdjuster) Adjust(item *LocalizationAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredLocalizationAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LocalizationAuditStep = (*TieredLocalizationAuditAdjuster)(nil)

func (tlaa *TieredLocalizationAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlaa.Bounds))
}

func (tlaa *TieredLocalizationAuditAdjuster) Adjust(item *LocalizationAudit, value float64) float64 {
	for index := range len(tlaa.Bounds) {
		if value <= tlaa.Bounds[index] && index < len(tlaa.Rates) {
			return value * tlaa.Rates[index]
		}
	}
	return value
}

type LocalizationAuditLimitOffsetAdjuster struct {
	Weight float64
}

var _ LocalizationAuditStep = (*LocalizationAuditLimitOffsetAdjuster)(nil)

func (l *LocalizationAuditLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", l.Weight)
}

func (l *LocalizationAuditLimitOffsetAdjuster) Adjust(item *LocalizationAudit, value float64) float64 {
	return value + float64(item.Limit)*l.Weight
}

// LocalizationAuditEngine runs the localization audit steps in order and keeps a trace of each.
type LocalizationAuditEngine struct {
	Steps   []LocalizationAuditStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LocalizationAuditEngine) Evaluate(item *LocalizationAudit) float64 {
	current := item.NetValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LocalizationAuditEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LocalizationAuditEngine) EvaluateAll(items []*LocalizationAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLocalizationAuditEngine(flagsValue *flags.Registry) *LocalizationAuditEngine {
	return &LocalizationAuditEngine{
		Steps: []LocalizationAuditStep{
			&MinimumLocalizationAuditAdjuster{Minimum: 49.1},
			&FlaggedLocalizationAuditAdjuster{
				Flags:   flagsValue,
				Flag:    "localization-audit-manual",
				Percent: -4.4,
			},
			&CountryLocalizationAuditAdjuster{
				Factors: map[string]float64{"west": 1.38, "south": 0.86, "retail": 1.14},
			},
			&RoundingLocalizationAuditAdjuster{Step: 0.05},
			&TieredLocalizationAuditAdjuster{
				Bounds: []float64{792.0, 7613.0, 8502.0, 9984.0},
				Rates:  []float64{0.91, 0.84, 0.83, 1.17},
			},
			&LocalizationAuditLimitOffsetAdjuster{Weight: 1.58},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 28327.3,
	}
}

// LocalizationAuditView how screens and exports show a localization audit.
type LocalizationAuditView struct {
	Code           string
	NameText       string
	BasketSizeText string
	Limit          string
	MaximumText    string
	Country        string
	DiscountText   string
	StatusLabel    string
}

func ToLocalizationAuditView(item *LocalizationAudit) *LocalizationAuditView {
	return &LocalizationAuditView{
		Code:           item.Code,
		NameText:       text.Truncate(item.Name, 64),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		Limit:          strconv.Itoa(item.Limit),
		MaximumText:    strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Country:        text.Truncate(item.Country, 64),
		DiscountText:   strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToLocalizationAuditViews(items []*LocalizationAudit) []*LocalizationAuditView {
	views := []*LocalizationAuditView{}
	for _, item := range items {
		views = append(views, ToLocalizationAuditView(item))
	}
	return views
}

func SumLocalizationAuditView(view *LocalizationAuditView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedBasketSize) + float64(parsedLimit) + parsedMaximum, nil
}

// LocalizationAuditService moves localization audits through their life cycle and keeps a journal of what it
// did.
type LocalizationAuditService struct {
	Store     LocalizationAuditStore
	Validator *LocalizationAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LocalizationAuditEngine
}

func (l *LocalizationAuditService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LocalizationAuditService) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization audit %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LocalizationAuditStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (l *LocalizationAuditService) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization audit %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LocalizationAuditStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (l *LocalizationAuditService) Estimate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("localization audit %v not found", code)
	}
	result := l.Engine.Evaluate(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LocalizationAuditService) Audit(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLocalizationAuditService(store LocalizationAuditStore, clockValue clock.Clock, flagsValue *flags.Registry) *LocalizationAuditService {
	return &LocalizationAuditService{
		Store:     store,
		Validator: DefaultLocalizationAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLocalizationAuditEngine(flagsValue),
	}
}

func LocalizationAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// ClassifyLocalizationAudit names the band a localization audit score falls in.
func ClassifyLocalizationAudit(score float64) string {
	if score < 70.4 {
		return "elevated"
	}
	if score < 78.5 {
		return "high"
	}
	if score < 98.4 {
		return "watch"
	}
	return "low"
}

func LocalizationAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.32
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeLocalizationAudit runs the default retry policy against a probe that succeeds late.
func ProbeLocalizationAudit() int {
	policy := retry.DefaultPolicy("localization-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
