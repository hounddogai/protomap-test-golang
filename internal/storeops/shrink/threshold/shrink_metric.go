package threshold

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

// ShrinkMetricStatus where a shrink metric is in its life cycle.
type ShrinkMetricStatus string

const (
	ShrinkMetricStatusIdle     ShrinkMetricStatus = "idle"
	ShrinkMetricStatusWarming  ShrinkMetricStatus = "warming"
	ShrinkMetricStatusReady    ShrinkMetricStatus = "ready"
	ShrinkMetricStatusDraining ShrinkMetricStatus = "draining"
	ShrinkMetricStatusStopped  ShrinkMetricStatus = "stopped"
)

// ShrinkMetric is the record of a shrink metric and its current status.
type ShrinkMetric struct {
	Code            string
	Name            string
	ExpiresAt       int
	Revision        int
	Rate            float64
	DurationMinutes int
	StoreID         string
	ShelfCode       string
	SKU             string
	Status          ShrinkMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkMetric) IsTerminal() bool {
	switch s.Status {
	case ShrinkMetricStatusStopped:
		return true
	}
	return false
}

func (s *ShrinkMetric) CanMoveTo(next ShrinkMetricStatus) bool {
	switch s.Status {
	case ShrinkMetricStatusIdle:
		return next == ShrinkMetricStatusStopped
	case ShrinkMetricStatusWarming:
		return next == ShrinkMetricStatusDraining || next == ShrinkMetricStatusStopped
	case ShrinkMetricStatusReady:
		switch next {
		case ShrinkMetricStatusDraining:
			return true
		}
		return false
	case ShrinkMetricStatusDraining:
		return next == ShrinkMetricStatusStopped
	}
	return false
}

func (s *ShrinkMetric) MoveTo(next ShrinkMetricStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink metric %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	s.Revision += 1
	return nil
}

func (s *ShrinkMetric) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Name)
}

func (s *ShrinkMetric) AdjustedLoad() float64 {
	return math.Round((float64(s.Revision)+float64(s.DurationMinutes))*100) / 100
}

func (s *ShrinkMetric) Copy() *ShrinkMetric {
	return &ShrinkMetric{
		Code:            s.Code,
		Name:            s.Name,
		ExpiresAt:       s.ExpiresAt,
		Revision:        s.Revision,
		Rate:            s.Rate,
		DurationMinutes: s.DurationMinutes,
		StoreID:         s.StoreID,
		ShelfCode:       s.ShelfCode,
		SKU:             s.SKU,
		Status:          s.Status,
	}
}

func (s *ShrinkMetric) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShrinkMetric starts a shrink metric in status idle.
func NewShrinkMetric(code string, name string) *ShrinkMetric {
	return &ShrinkMetric{
		Code:            code,
		Name:            name,
		ExpiresAt:       0,
		Revision:        0,
		Rate:            0.0,
		DurationMinutes: 0,
		StoreID:         "",
		ShelfCode:       "",
		SKU:             "",
		Status:          ShrinkMetricStatusIdle,
	}
}

// ShrinkMetricRule is a rule a shrink metric must pass. Check returns its problems, or none.
type ShrinkMetricRule interface {
	Check(item *ShrinkMetric) []string
}

type ShrinkMetricRequiredShelfCodeRule struct {
	Message string
}

var _ ShrinkMetricRule = (*ShrinkMetricRequiredShelfCodeRule)(nil)

func (s *ShrinkMetricRequiredShelfCodeRule) Check(item *ShrinkMetric) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkMetricCodePrefixRule struct {
	Prefix string
}

var _ ShrinkMetricRule = (*ShrinkMetricCodePrefixRule)(nil)

func (s *ShrinkMetricCodePrefixRule) Check(item *ShrinkMetric) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShrinkMetricShelfCodeLengthRule struct {
	MaxLength int
}

var _ ShrinkMetricRule = (*ShrinkMetricShelfCodeLengthRule)(nil)

func (s *ShrinkMetricShelfCodeLengthRule) Check(item *ShrinkMetric) []string {
	size := len(item.ShelfCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkMetricRequiredCodeRule struct {
	Message string
}

var _ ShrinkMetricRule = (*ShrinkMetricRequiredCodeRule)(nil)

func (s *ShrinkMetricRequiredCodeRule) Check(item *ShrinkMetric) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkMetricRevisionRangeRule struct {
	Min int
	Max int
}

var _ ShrinkMetricRule = (*ShrinkMetricRevisionRangeRule)(nil)

func (s *ShrinkMetricRevisionRangeRule) Check(item *ShrinkMetric) []string {
	value := item.Revision
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShrinkMetricExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ ShrinkMetricRule = (*ShrinkMetricExpiresAtRangeRule)(nil)

func (s *ShrinkMetricExpiresAtRangeRule) Check(item *ShrinkMetric) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, s.Max))
	}
	return problems
}

// ShrinkMetricValidator runs every rule of a shrink metric.
type ShrinkMetricValidator struct {
	Rules []ShrinkMetricRule
}

func (s *ShrinkMetricValidator) Validate(item *ShrinkMetric) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShrinkMetricValidator) RequireValid(item *ShrinkMetric) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkMetricValidator) ValidateAll(items []*ShrinkMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkMetricValidator() *ShrinkMetricValidator {
	return &ShrinkMetricValidator{
		Rules: []ShrinkMetricRule{
			&ShrinkMetricRequiredShelfCodeRule{Message: "shrink metric needs a value"},
			&ShrinkMetricCodePrefixRule{Prefix: "OPS"},
			&ShrinkMetricShelfCodeLengthRule{MaxLength: 86400},
			&ShrinkMetricRequiredCodeRule{Message: "shrink metric needs an entry"},
			&ShrinkMetricRevisionRangeRule{Min: 16, Max: 120},
			&ShrinkMetricExpiresAtRangeRule{Min: 80, Max: 120},
		},
	}
}

// ShrinkMetricStore keeps shrink metrics by code.
type ShrinkMetricStore interface {
	Find(code string) (*ShrinkMetric, bool)
	Save(item *ShrinkMetric)
	Remove(code string) bool
	List() []*ShrinkMetric
}

// MemoryShrinkMetricStore keeps records in memory, in the order they were first saved.
type MemoryShrinkMetricStore struct {
	Items map[string]*ShrinkMetric
	Order []string
}

var _ ShrinkMetricStore = (*MemoryShrinkMetricStore)(nil)

func (m *MemoryShrinkMetricStore) Find(code string) (*ShrinkMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkMetricStore) Save(item *ShrinkMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkMetricStore) Remove(code string) bool {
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

func (m *MemoryShrinkMetricStore) List() []*ShrinkMetric {
	out := []*ShrinkMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkMetricStore() ShrinkMetricStore {
	return &MemoryShrinkMetricStore{Items: map[string]*ShrinkMetric{}, Order: []string{}}
}

// CachedShrinkMetricStore serves reads from a short-lived cache in front of another store.
type CachedShrinkMetricStore struct {
	Inner  ShrinkMetricStore
	Cache  *cache.TTLCache[*ShrinkMetric]
	Hits   int
	Misses int
}

var _ ShrinkMetricStore = (*CachedShrinkMetricStore)(nil)

func (c *CachedShrinkMetricStore) Find(code string) (*ShrinkMetric, bool) {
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

func (c *CachedShrinkMetricStore) Save(item *ShrinkMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkMetricStore) List() []*ShrinkMetric {
	return c.Inner.List()
}

func NewCachedShrinkMetricStore(inner ShrinkMetricStore, ttl int, clockValue clock.Clock) ShrinkMetricStore {
	return &CachedShrinkMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkMetric](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkMetricQuery selects shrink metrics. Empty fields match all.
type ShrinkMetricQuery struct {
	Name               string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (s *ShrinkMetricQuery) Matches(item *ShrinkMetric) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.DurationMinutes < s.MinDurationMinutes {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkMetricQuery) Apply(items []*ShrinkMetric) []*ShrinkMetric {
	matched := collections.Filter(items, func(candidate *ShrinkMetric) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkMetrics(store ShrinkMetricStore, query *ShrinkMetricQuery) []*ShrinkMetric {
	return query.Apply(store.List())
}

// ShrinkMetricStep is one step of the shrink metric calculation.
type ShrinkMetricStep interface {
	Describe() string
	Adjust(item *ShrinkMetric, value float64) float64
}

type NameShrinkMetricAdjuster struct {
	Factors map[string]float64
}

var _ ShrinkMetricStep = (*NameShrinkMetricAdjuster)(nil)

func (n *NameShrinkMetricAdjuster) Describe() string {
	return "by name"
}

func (n *NameShrinkMetricAdjuster) Adjust(item *ShrinkMetric, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingShrinkMetricAdjuster struct {
	Step float64
}

var _ ShrinkMetricStep = (*RoundingShrinkMetricAdjuster)(nil)

func (r *RoundingShrinkMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShrinkMetricAdjuster) Adjust(item *ShrinkMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ShrinkMetricRateOffsetAdjuster struct {
	Weight float64
}

var _ ShrinkMetricStep = (*ShrinkMetricRateOffsetAdjuster)(nil)

func (s *ShrinkMetricRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", s.Weight)
}

func (s *ShrinkMetricRateOffsetAdjuster) Adjust(item *ShrinkMetric, value float64) float64 {
	return value + item.Rate*s.Weight
}

type CapShrinkMetricAdjuster struct {
	Cap float64
}

var _ ShrinkMetricStep = (*CapShrinkMetricAdjuster)(nil)

func (c *CapShrinkMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShrinkMetricAdjuster) Adjust(item *ShrinkMetric, value float64) float64 {
	return min(value, c.Cap)
}

// ShrinkMetricEngine runs the shrink metric steps in order and keeps a trace of each.
type ShrinkMetricEngine struct {
	Steps   []ShrinkMetricStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkMetricEngine) Evaluate(item *ShrinkMetric) float64 {
	current := item.AdjustedLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShrinkMetricEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkMetricEngine) EvaluateAll(items []*ShrinkMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultShrinkMetricEngine() *ShrinkMetricEngine {
	return &ShrinkMetricEngine{
		Steps: []ShrinkMetricStep{
			&NameShrinkMetricAdjuster{Factors: map[string]float64{"central": 1.15, "retail": 0.86}},
			&RoundingShrinkMetricAdjuster{Step: 1.0},
			&ShrinkMetricRateOffsetAdjuster{Weight: 1.07},
			&CapShrinkMetricAdjuster{Cap: 7419.0},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 33048.1,
	}
}

// ShrinkMetricView how screens and exports show a shrink metric.
type ShrinkMetricView struct {
	Code            string
	Name            string
	ExpiresAtText   string
	RevisionText    string
	RateText        string
	DurationMinutes string
	StoreIDText     string
	ShelfCode       string
	SKU             string
	StatusLabel     string
}

func ToShrinkMetricView(item *ShrinkMetric) *ShrinkMetricView {
	return &ShrinkMetricView{
		Code:            item.Code,
		Name:            item.Name,
		ExpiresAtText:   strconv.Itoa(item.ExpiresAt),
		RevisionText:    strconv.Itoa(item.Revision),
		RateText:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		StoreIDText:     item.StoreID,
		ShelfCode:       item.ShelfCode,
		SKU:             item.SKU,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToShrinkMetricViews(items []*ShrinkMetric) []*ShrinkMetricView {
	views := []*ShrinkMetricView{}
	for _, item := range items {
		views = append(views, ToShrinkMetricView(item))
	}
	return views
}

func SumShrinkMetricView(view *ShrinkMetricView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedRevision) + parsedRate, nil
}

// ShrinkMetricWorkflow moves shrink metrics through their life cycle and keeps a journal of what it did.
type ShrinkMetricWorkflow struct {
	Store     ShrinkMetricStore
	Validator *ShrinkMetricValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShrinkMetricEngine
}

func (s *ShrinkMetricWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShrinkMetricWorkflow) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink metric %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShrinkMetricStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ShrinkMetricWorkflow) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink metric %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShrinkMetricStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ShrinkMetricWorkflow) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shrink metric %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShrinkMetricWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewShrinkMetricWorkflow(store ShrinkMetricStore, clockValue clock.Clock) *ShrinkMetricWorkflow {
	return &ShrinkMetricWorkflow{
		Store:     store,
		Validator: DefaultShrinkMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShrinkMetricEngine(),
	}
}

func MergeShrinkMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ShrinkMetricBudgetFit counts how many amounts fit in a budget of 23526.0, in order.
func ShrinkMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 23526.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeShrinkMetric runs the default retry policy against a probe that succeeds late.
func ProbeShrinkMetric() int {
	policy := retry.DefaultPolicy("shrink-metric")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
