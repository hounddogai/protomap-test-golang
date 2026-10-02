// Package variance holds the stylist variance records of clienteling's stylist work, and the rules, stores,
// and calculations around them.
package variance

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

// StylistVarianceStatus where a stylist variance is in its life cycle.
type StylistVarianceStatus string

const (
	StylistVarianceStatusProposed  StylistVarianceStatus = "proposed"
	StylistVarianceStatusApproved  StylistVarianceStatus = "approved"
	StylistVarianceStatusRejected  StylistVarianceStatus = "rejected"
	StylistVarianceStatusWithdrawn StylistVarianceStatus = "withdrawn"
)

// StylistVariance is one stylist variance, with what the planners need to act on it.
type StylistVariance struct {
	Code            string
	Label           string
	Visible         bool
	Name            string
	Reviewer        string
	DurationMinutes int
	ExpiresAt       int
	UpdatedAt       int
	Margin          float64
	OwnerID         string
	PackSize        int
	Status          StylistVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistVariance) IsTerminal() bool {
	switch s.Status {
	case StylistVarianceStatusWithdrawn:
		return true
	}
	return false
}

func (s *StylistVariance) CanMoveTo(next StylistVarianceStatus) bool {
	switch s.Status {
	case StylistVarianceStatusProposed:
		return next == StylistVarianceStatusRejected
	case StylistVarianceStatusApproved:
		switch next {
		case StylistVarianceStatusRejected, StylistVarianceStatusWithdrawn:
			return true
		}
		return false
	case StylistVarianceStatusRejected:
		return next == StylistVarianceStatusWithdrawn
	}
	return false
}

func (s *StylistVariance) MoveTo(next StylistVarianceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist variance %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *StylistVariance) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "stylist variance", s.Code)
}

func (s *StylistVariance) EffectiveValue() float64 {
	return math.Round((float64(s.ExpiresAt)+float64(s.DurationMinutes))*100) / 100
}

func (s *StylistVariance) Copy() *StylistVariance {
	return &StylistVariance{
		Code:            s.Code,
		Label:           s.Label,
		Visible:         s.Visible,
		Name:            s.Name,
		Reviewer:        s.Reviewer,
		DurationMinutes: s.DurationMinutes,
		ExpiresAt:       s.ExpiresAt,
		UpdatedAt:       s.UpdatedAt,
		Margin:          s.Margin,
		OwnerID:         s.OwnerID,
		PackSize:        s.PackSize,
		Status:          s.Status,
	}
}

func (s *StylistVariance) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewStylistVariance starts a stylist variance in status proposed.
func NewStylistVariance(code string, label string) *StylistVariance {
	return &StylistVariance{
		Code:            code,
		Label:           label,
		Visible:         false,
		Name:            "",
		Reviewer:        "",
		DurationMinutes: 0,
		ExpiresAt:       0,
		UpdatedAt:       0,
		Margin:          0.0,
		OwnerID:         "",
		PackSize:        0,
		Status:          StylistVarianceStatusProposed,
	}
}

// StylistVarianceRule is a rule a stylist variance must pass. Check returns its problems, or none.
type StylistVarianceRule interface {
	Check(item *StylistVariance) []string
}

type StylistVarianceRequiredCodeRule struct {
	Message string
}

var _ StylistVarianceRule = (*StylistVarianceRequiredCodeRule)(nil)

func (s *StylistVarianceRequiredCodeRule) Check(item *StylistVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistVarianceRequiredLabelRule struct {
	Message string
}

var _ StylistVarianceRule = (*StylistVarianceRequiredLabelRule)(nil)

func (s *StylistVarianceRequiredLabelRule) Check(item *StylistVariance) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistVarianceRequiredNameRule struct {
	Message string
}

var _ StylistVarianceRule = (*StylistVarianceRequiredNameRule)(nil)

func (s *StylistVarianceRequiredNameRule) Check(item *StylistVariance) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// StylistVarianceValidator runs every rule of a stylist variance.
type StylistVarianceValidator struct {
	Rules []StylistVarianceRule
}

func (s *StylistVarianceValidator) Validate(item *StylistVariance) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *StylistVarianceValidator) RequireValid(item *StylistVariance) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistVarianceValidator) ValidateAll(items []*StylistVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistVarianceValidator() *StylistVarianceValidator {
	return &StylistVarianceValidator{
		Rules: []StylistVarianceRule{
			&StylistVarianceRequiredCodeRule{Message: "stylist variance needs a value"},
			&StylistVarianceRequiredLabelRule{Message: "stylist variance needs a value"},
			&StylistVarianceRequiredNameRule{Message: "stylist variance needs a value"},
		},
	}
}

// StylistVarianceStore keeps stylist variances by code.
type StylistVarianceStore interface {
	Find(code string) (*StylistVariance, bool)
	Save(item *StylistVariance)
	Remove(code string) bool
	List() []*StylistVariance
}

// MemoryStylistVarianceStore keeps records in memory, in the order they were first saved.
type MemoryStylistVarianceStore struct {
	Items map[string]*StylistVariance
	Order []string
}

var _ StylistVarianceStore = (*MemoryStylistVarianceStore)(nil)

func (m *MemoryStylistVarianceStore) Find(code string) (*StylistVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistVarianceStore) Save(item *StylistVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistVarianceStore) Remove(code string) bool {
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

func (m *MemoryStylistVarianceStore) List() []*StylistVariance {
	out := []*StylistVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistVarianceStore() StylistVarianceStore {
	return &MemoryStylistVarianceStore{Items: map[string]*StylistVariance{}, Order: []string{}}
}

// CachedStylistVarianceStore serves reads from a short-lived cache in front of another store.
type CachedStylistVarianceStore struct {
	Inner  StylistVarianceStore
	Cache  *cache.TTLCache[*StylistVariance]
	Hits   int
	Misses int
}

var _ StylistVarianceStore = (*CachedStylistVarianceStore)(nil)

func (c *CachedStylistVarianceStore) Find(code string) (*StylistVariance, bool) {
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

func (c *CachedStylistVarianceStore) Save(item *StylistVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistVarianceStore) List() []*StylistVariance {
	return c.Inner.List()
}

func NewCachedStylistVarianceStore(inner StylistVarianceStore, ttl int, clockValue clock.Clock) StylistVarianceStore {
	return &CachedStylistVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistVariance](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistVarianceQuery selects stylist variances. Empty fields match all.
type StylistVarianceQuery struct {
	Label              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (s *StylistVarianceQuery) Matches(item *StylistVariance) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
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

func (s *StylistVarianceQuery) Apply(items []*StylistVariance) []*StylistVariance {
	matched := collections.Filter(items, func(candidate *StylistVariance) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistVariances(store StylistVarianceStore, query *StylistVarianceQuery) []*StylistVariance {
	return query.Apply(store.List())
}

// StylistVarianceModifier is one step of the stylist variance calculation.
type StylistVarianceModifier interface {
	Describe() string
	Adjust(item *StylistVariance, value float64) float64
}

type TieredStylistVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StylistVarianceModifier = (*TieredStylistVarianceAdjuster)(nil)

func (tsva *TieredStylistVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsva.Bounds))
}

func (tsva *TieredStylistVarianceAdjuster) Adjust(item *StylistVariance, value float64) float64 {
	for index := range len(tsva.Bounds) {
		if value <= tsva.Bounds[index] && index < len(tsva.Rates) {
			return value * tsva.Rates[index]
		}
	}
	return value
}

type StylistVariancePackSizeOffsetAdjuster struct {
	Weight float64
}

var _ StylistVarianceModifier = (*StylistVariancePackSizeOffsetAdjuster)(nil)

func (s *StylistVariancePackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", s.Weight)
}

func (s *StylistVariancePackSizeOffsetAdjuster) Adjust(item *StylistVariance, value float64) float64 {
	return value + float64(item.PackSize)*s.Weight
}

type PercentStylistVarianceAdjuster struct {
	Percent float64
}

var _ StylistVarianceModifier = (*PercentStylistVarianceAdjuster)(nil)

func (p *PercentStylistVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStylistVarianceAdjuster) Adjust(item *StylistVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumStylistVarianceAdjuster struct {
	Minimum float64
}

var _ StylistVarianceModifier = (*MinimumStylistVarianceAdjuster)(nil)

func (m *MinimumStylistVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStylistVarianceAdjuster) Adjust(item *StylistVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelStylistVarianceAdjuster struct {
	Factors map[string]float64
}

var _ StylistVarianceModifier = (*LabelStylistVarianceAdjuster)(nil)

func (l *LabelStylistVarianceAdjuster) Describe() string {
	return "by label"
}

func (l *LabelStylistVarianceAdjuster) Adjust(item *StylistVariance, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapStylistVarianceAdjuster struct {
	Cap float64
}

var _ StylistVarianceModifier = (*CapStylistVarianceAdjuster)(nil)

func (c *CapStylistVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStylistVarianceAdjuster) Adjust(item *StylistVariance, value float64) float64 {
	return min(value, c.Cap)
}

// StylistVarianceEngine runs the stylist variance steps in order and keeps a trace of each.
type StylistVarianceEngine struct {
	Steps   []StylistVarianceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistVarianceEngine) Evaluate(item *StylistVariance) float64 {
	current := item.EffectiveValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *StylistVarianceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistVarianceEngine) EvaluateAll(items []*StylistVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultStylistVarianceEngine() *StylistVarianceEngine {
	return &StylistVarianceEngine{
		Steps: []StylistVarianceModifier{
			&TieredStylistVarianceAdjuster{
				Bounds: []float64{5563.0, 6400.0, 9019.0},
				Rates:  []float64{0.96, 0.82, 1.13},
			},
			&StylistVariancePackSizeOffsetAdjuster{Weight: 0.41},
			&PercentStylistVarianceAdjuster{Percent: 17.4},
			&MinimumStylistVarianceAdjuster{Minimum: 46.8},
			&LabelStylistVarianceAdjuster{Factors: map[string]float64{"west": 0.92}},
			&CapStylistVarianceAdjuster{Cap: 27102.0},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 26610.9,
	}
}

// StylistVarianceView how screens and exports show a stylist variance.
type StylistVarianceView struct {
	Code            string
	Label           string
	Visible         string
	NameText        string
	ReviewerText    string
	DurationMinutes string
	ExpiresAtText   string
	UpdatedAt       string
	MarginText      string
	OwnerID         string
	PackSize        string
	StatusLabel     string
}

func ToStylistVarianceView(item *StylistVariance) *StylistVarianceView {
	return &StylistVarianceView{
		Code:            item.Code,
		Label:           item.Label,
		Visible:         fmt.Sprintf("%v", item.Visible),
		NameText:        item.Name,
		ReviewerText:    item.Reviewer,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		ExpiresAtText:   strconv.Itoa(item.ExpiresAt),
		UpdatedAt:       strconv.Itoa(item.UpdatedAt),
		MarginText:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		OwnerID:         item.OwnerID,
		PackSize:        strconv.Itoa(item.PackSize),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToStylistVarianceViews(items []*StylistVariance) []*StylistVarianceView {
	views := []*StylistVarianceView{}
	for _, item := range items {
		views = append(views, ToStylistVarianceView(item))
	}
	return views
}

func SumStylistVarianceView(view *StylistVarianceView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedDurationMinutes) + float64(parsedExpiresAt) + float64(parsedUpdatedAt), nil
}

// StylistVarianceDesk moves stylist variances through their life cycle and keeps a journal of what it did.
type StylistVarianceDesk struct {
	Store     StylistVarianceStore
	Validator *StylistVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StylistVarianceEngine
}

func (s *StylistVarianceDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StylistVarianceDesk) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist variance %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StylistVarianceStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (s *StylistVarianceDesk) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist variance %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StylistVarianceStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (s *StylistVarianceDesk) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("stylist variance %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StylistVarianceDesk) ReviewStale(cutoff int) int {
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

func NewStylistVarianceDesk(store StylistVarianceStore, clockValue clock.Clock) *StylistVarianceDesk {
	return &StylistVarianceDesk{
		Store:     store,
		Validator: DefaultStylistVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStylistVarianceEngine(),
	}
}

func StylistVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeStylistVariance runs the default retry policy against a probe that succeeds late.
func ProbeStylistVariance() int {
	policy := retry.DefaultPolicy("stylist-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeStylistVarianceCode puts a stylist variance code in its canonical SV- form.
func NormalizeStylistVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SV-") {
		return clean
	}
	return fmt.Sprintf("SV-%v", strings.ReplaceAll(clean, " ", "-"))
}

func StylistVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.4
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
