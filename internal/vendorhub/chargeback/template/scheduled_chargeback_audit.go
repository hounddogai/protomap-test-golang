package template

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledChargebackAuditStatus where a scheduled chargeback audit is in its life cycle.
type ScheduledChargebackAuditStatus string

const (
	ScheduledChargebackAuditStatusDraft     ScheduledChargebackAuditStatus = "draft"
	ScheduledChargebackAuditStatusPending   ScheduledChargebackAuditStatus = "pending"
	ScheduledChargebackAuditStatusActive    ScheduledChargebackAuditStatus = "active"
	ScheduledChargebackAuditStatusSuspended ScheduledChargebackAuditStatus = "suspended"
	ScheduledChargebackAuditStatusClosed    ScheduledChargebackAuditStatus = "closed"
)

// ScheduledChargebackAudit is a scheduled chargeback audit. Its code is unique within a tenant.
type ScheduledChargebackAudit struct {
	Code     string
	Title    string
	Region   string
	StoreID  string
	Currency string
	Amount   float64
	Status   ScheduledChargebackAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledChargebackAudit) IsTerminal() bool {
	switch s.Status {
	case ScheduledChargebackAuditStatusClosed:
		return true
	}
	return false
}

func (s *ScheduledChargebackAudit) CanMoveTo(next ScheduledChargebackAuditStatus) bool {
	switch s.Status {
	case ScheduledChargebackAuditStatusDraft:
		switch next {
		case ScheduledChargebackAuditStatusSuspended:
			return true
		}
		return false
	case ScheduledChargebackAuditStatusPending:
		switch next {
		case ScheduledChargebackAuditStatusActive, ScheduledChargebackAuditStatusSuspended:
			return true
		}
		return false
	case ScheduledChargebackAuditStatusActive:
		switch next {
		case ScheduledChargebackAuditStatusSuspended, ScheduledChargebackAuditStatusClosed:
			return true
		}
		return false
	case ScheduledChargebackAuditStatusSuspended:
		switch next {
		case ScheduledChargebackAuditStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledChargebackAudit) MoveTo(next ScheduledChargebackAuditStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled chargeback audit %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledChargebackAudit) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *ScheduledChargebackAudit) MeasuredValue() float64 {
	return s.Amount
}

func (s *ScheduledChargebackAudit) Copy() *ScheduledChargebackAudit {
	return &ScheduledChargebackAudit{
		Code:     s.Code,
		Title:    s.Title,
		Region:   s.Region,
		StoreID:  s.StoreID,
		Currency: s.Currency,
		Amount:   s.Amount,
		Status:   s.Status,
	}
}

func (s *ScheduledChargebackAudit) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewScheduledChargebackAudit starts a scheduled chargeback audit in status draft.
func NewScheduledChargebackAudit(code string, title string) *ScheduledChargebackAudit {
	return &ScheduledChargebackAudit{
		Code:     code,
		Title:    title,
		Region:   "",
		StoreID:  "",
		Currency: "",
		Amount:   0.0,
		Status:   ScheduledChargebackAuditStatusDraft,
	}
}

// ScheduledChargebackAuditRule is a rule a scheduled chargeback audit must pass. Check returns its problems,
// or none.
type ScheduledChargebackAuditRule interface {
	Check(item *ScheduledChargebackAudit) []string
}

type ScheduledChargebackAuditAmountRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledChargebackAuditRule = (*ScheduledChargebackAuditAmountRangeRule)(nil)

func (s *ScheduledChargebackAuditAmountRangeRule) Check(item *ScheduledChargebackAudit) []string {
	value := item.Amount
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScheduledChargebackAuditRequiredTitleRule struct {
	Message string
}

var _ ScheduledChargebackAuditRule = (*ScheduledChargebackAuditRequiredTitleRule)(nil)

func (s *ScheduledChargebackAuditRequiredTitleRule) Check(item *ScheduledChargebackAudit) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledChargebackAuditRequiredRegionRule struct {
	Message string
}

var _ ScheduledChargebackAuditRule = (*ScheduledChargebackAuditRequiredRegionRule)(nil)

func (s *ScheduledChargebackAuditRequiredRegionRule) Check(item *ScheduledChargebackAudit) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledChargebackAuditRequiredStoreIDRule struct {
	Message string
}

var _ ScheduledChargebackAuditRule = (*ScheduledChargebackAuditRequiredStoreIDRule)(nil)

func (s *ScheduledChargebackAuditRequiredStoreIDRule) Check(item *ScheduledChargebackAudit) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledChargebackAuditAllowedCurrencyRule struct {
	Allowed []string
}

var _ ScheduledChargebackAuditRule = (*ScheduledChargebackAuditAllowedCurrencyRule)(nil)

func (s *ScheduledChargebackAuditAllowedCurrencyRule) Check(item *ScheduledChargebackAudit) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Currency)) {
		return []string{fmt.Sprintf("currency %v is blocked", item.Currency)}
	}
	return []string{}
}

// ScheduledChargebackAuditValidator runs every rule of a scheduled chargeback audit.
type ScheduledChargebackAuditValidator struct {
	Rules []ScheduledChargebackAuditRule
}

func (s *ScheduledChargebackAuditValidator) Validate(item *ScheduledChargebackAudit) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledChargebackAuditValidator) RequireValid(item *ScheduledChargebackAudit) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledChargebackAuditValidator) ValidateAll(items []*ScheduledChargebackAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledChargebackAuditValidator() *ScheduledChargebackAuditValidator {
	return &ScheduledChargebackAuditValidator{
		Rules: []ScheduledChargebackAuditRule{
			&ScheduledChargebackAuditAmountRangeRule{Min: 2.6, Max: 504.4},
			&ScheduledChargebackAuditRequiredTitleRule{Message: "scheduled chargeback audit needs an entry"},
			&ScheduledChargebackAuditRequiredRegionRule{Message: "scheduled chargeback audit needs a value"},
			&ScheduledChargebackAuditRequiredStoreIDRule{Message: "scheduled chargeback audit needs an entry"},
			&ScheduledChargebackAuditAllowedCurrencyRule{Allowed: []string{"regional"}},
		},
	}
}

// ScheduledChargebackAuditStore keeps scheduled chargeback audits by code.
type ScheduledChargebackAuditStore interface {
	Find(code string) (*ScheduledChargebackAudit, bool)
	Save(item *ScheduledChargebackAudit)
	Remove(code string) bool
	List() []*ScheduledChargebackAudit
}

// MemoryScheduledChargebackAuditStore keeps records in memory, in the order they were first saved.
type MemoryScheduledChargebackAuditStore struct {
	Items map[string]*ScheduledChargebackAudit
	Order []string
}

var _ ScheduledChargebackAuditStore = (*MemoryScheduledChargebackAuditStore)(nil)

func (m *MemoryScheduledChargebackAuditStore) Find(code string) (*ScheduledChargebackAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledChargebackAuditStore) Save(item *ScheduledChargebackAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledChargebackAuditStore) Remove(code string) bool {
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

func (m *MemoryScheduledChargebackAuditStore) List() []*ScheduledChargebackAudit {
	out := []*ScheduledChargebackAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledChargebackAuditStore() ScheduledChargebackAuditStore {
	return &MemoryScheduledChargebackAuditStore{
		Items: map[string]*ScheduledChargebackAudit{},
		Order: []string{},
	}
}

// CachedScheduledChargebackAuditStore serves reads from a short-lived cache in front of another store.
type CachedScheduledChargebackAuditStore struct {
	Inner  ScheduledChargebackAuditStore
	Cache  *cache.TTLCache[*ScheduledChargebackAudit]
	Hits   int
	Misses int
}

var _ ScheduledChargebackAuditStore = (*CachedScheduledChargebackAuditStore)(nil)

func (c *CachedScheduledChargebackAuditStore) Find(code string) (*ScheduledChargebackAudit, bool) {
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

func (c *CachedScheduledChargebackAuditStore) Save(item *ScheduledChargebackAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledChargebackAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledChargebackAuditStore) List() []*ScheduledChargebackAudit {
	return c.Inner.List()
}

func NewCachedScheduledChargebackAuditStore(inner ScheduledChargebackAuditStore, ttl int, clockValue clock.Clock) ScheduledChargebackAuditStore {
	return &CachedScheduledChargebackAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledChargebackAudit](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledChargebackAuditQuery selects scheduled chargeback audits. Empty fields match all.
type ScheduledChargebackAuditQuery struct {
	Region    string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (s *ScheduledChargebackAuditQuery) Matches(item *ScheduledChargebackAudit) bool {
	if s.Region != "" && text.Normalize(item.Region) != text.Normalize(s.Region) {
		return false
	}
	if item.Amount < s.MinAmount {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledChargebackAuditQuery) Apply(items []*ScheduledChargebackAudit) []*ScheduledChargebackAudit {
	matched := collections.Filter(items, func(candidate *ScheduledChargebackAudit) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledChargebackAudits(store ScheduledChargebackAuditStore, query *ScheduledChargebackAuditQuery) []*ScheduledChargebackAudit {
	return query.Apply(store.List())
}

// ScheduledChargebackAuditFactor is one step of the scheduled chargeback audit calculation.
type ScheduledChargebackAuditFactor interface {
	Describe() string
	Adjust(item *ScheduledChargebackAudit, value float64) float64
}

type CapScheduledChargebackAuditAdjuster struct {
	Cap float64
}

var _ ScheduledChargebackAuditFactor = (*CapScheduledChargebackAuditAdjuster)(nil)

func (c *CapScheduledChargebackAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledChargebackAuditAdjuster) Adjust(item *ScheduledChargebackAudit, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedScheduledChargebackAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledChargebackAuditFactor = (*FlaggedScheduledChargebackAuditAdjuster)(nil)

func (f *FlaggedScheduledChargebackAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledChargebackAuditAdjuster) Adjust(item *ScheduledChargebackAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredScheduledChargebackAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledChargebackAuditFactor = (*TieredScheduledChargebackAuditAdjuster)(nil)

func (tscaa *TieredScheduledChargebackAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tscaa.Bounds))
}

func (tscaa *TieredScheduledChargebackAuditAdjuster) Adjust(item *ScheduledChargebackAudit, value float64) float64 {
	for index := range len(tscaa.Bounds) {
		if value <= tscaa.Bounds[index] && index < len(tscaa.Rates) {
			return value * tscaa.Rates[index]
		}
	}
	return value
}

type MinimumScheduledChargebackAuditAdjuster struct {
	Minimum float64
}

var _ ScheduledChargebackAuditFactor = (*MinimumScheduledChargebackAuditAdjuster)(nil)

func (m *MinimumScheduledChargebackAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledChargebackAuditAdjuster) Adjust(item *ScheduledChargebackAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RegionScheduledChargebackAuditAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledChargebackAuditFactor = (*RegionScheduledChargebackAuditAdjuster)(nil)

func (r *RegionScheduledChargebackAuditAdjuster) Describe() string {
	return "by region"
}

func (r *RegionScheduledChargebackAuditAdjuster) Adjust(item *ScheduledChargebackAudit, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ScheduledChargebackAuditEngine runs the scheduled chargeback audit steps in order and keeps a trace of
// each.
type ScheduledChargebackAuditEngine struct {
	Steps   []ScheduledChargebackAuditFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledChargebackAuditEngine) Compute(item *ScheduledChargebackAudit) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledChargebackAuditEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledChargebackAuditEngine) EvaluateAll(items []*ScheduledChargebackAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultScheduledChargebackAuditEngine(flagsValue *flags.Registry) *ScheduledChargebackAuditEngine {
	return &ScheduledChargebackAuditEngine{
		Steps: []ScheduledChargebackAuditFactor{
			&CapScheduledChargebackAuditAdjuster{Cap: 34289.0},
			&FlaggedScheduledChargebackAuditAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-chargeback-audit-regional",
				Percent: -2.1,
			},
			&TieredScheduledChargebackAuditAdjuster{
				Bounds: []float64{3527.0, 5697.0, 7715.0},
				Rates:  []float64{0.88, 0.87, 1.18},
			},
			&MinimumScheduledChargebackAuditAdjuster{Minimum: 24.6},
			&RegionScheduledChargebackAuditAdjuster{Factors: map[string]float64{"south": 1.08, "west": 0.9}},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 58468.9,
	}
}

// ScheduledChargebackAuditView how screens and exports show a scheduled chargeback audit.
type ScheduledChargebackAuditView struct {
	Code         string
	Title        string
	Region       string
	StoreID      string
	CurrencyText string
	Amount       string
	StatusLabel  string
}

func ToScheduledChargebackAuditView(item *ScheduledChargebackAudit) *ScheduledChargebackAuditView {
	return &ScheduledChargebackAuditView{
		Code:         item.Code,
		Title:        item.Title,
		Region:       text.Truncate(item.Region, 64),
		StoreID:      item.StoreID,
		CurrencyText: item.Currency,
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledChargebackAuditViews(items []*ScheduledChargebackAudit) []*ScheduledChargebackAuditView {
	views := []*ScheduledChargebackAuditView{}
	for _, item := range items {
		views = append(views, ToScheduledChargebackAuditView(item))
	}
	return views
}

func SumScheduledChargebackAuditView(view *ScheduledChargebackAuditView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// ScheduledChargebackAuditCoordinator moves scheduled chargeback audits through their life cycle and keeps a
// journal of what it did.
type ScheduledChargebackAuditCoordinator struct {
	Store     ScheduledChargebackAuditStore
	Validator *ScheduledChargebackAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScheduledChargebackAuditEngine
}

func (s *ScheduledChargebackAuditCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledChargebackAuditCoordinator) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled chargeback audit %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledChargebackAuditStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *ScheduledChargebackAuditCoordinator) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled chargeback audit %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledChargebackAuditStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *ScheduledChargebackAuditCoordinator) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scheduled chargeback audit %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScheduledChargebackAuditCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewScheduledChargebackAuditCoordinator(store ScheduledChargebackAuditStore, clockValue clock.Clock, flagsValue *flags.Registry) *ScheduledChargebackAuditCoordinator {
	return &ScheduledChargebackAuditCoordinator{
		Store:     store,
		Validator: DefaultScheduledChargebackAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScheduledChargebackAuditEngine(flagsValue),
	}
}

func ScheduledChargebackAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.83
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ScheduledChargebackAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeScheduledChargebackAuditCode puts a scheduled chargeback audit code in its canonical SCA- form.
func NormalizeScheduledChargebackAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SCA-") {
		return clean
	}
	return fmt.Sprintf("SCA-%v", strings.ReplaceAll(clean, " ", "-"))
}
