// Package variance holds the manual wishlist variance records of clienteling's wishlist work, and the rules,
// stores, and calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualWishlistVarianceStatus where a manual wishlist variance is in its life cycle.
type ManualWishlistVarianceStatus string

const (
	ManualWishlistVarianceStatusCreated   ManualWishlistVarianceStatus = "created"
	ManualWishlistVarianceStatusValidated ManualWishlistVarianceStatus = "validated"
	ManualWishlistVarianceStatusPublished ManualWishlistVarianceStatus = "published"
	ManualWishlistVarianceStatusRetired   ManualWishlistVarianceStatus = "retired"
)

// ManualWishlistVariance is the record of a manual wishlist variance and its current status.
type ManualWishlistVariance struct {
	Code       string
	Label      string
	Retries    int
	FloorValue float64
	UpdatedAt  int
	Reviewer   string
	Capacity   int
	Brand      string
	StartsAt   int
	Status     ManualWishlistVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualWishlistVariance) IsTerminal() bool {
	switch m.Status {
	case ManualWishlistVarianceStatusRetired:
		return true
	}
	return false
}

func (m *ManualWishlistVariance) CanMoveTo(next ManualWishlistVarianceStatus) bool {
	switch m.Status {
	case ManualWishlistVarianceStatusCreated:
		switch next {
		case ManualWishlistVarianceStatusPublished, ManualWishlistVarianceStatusRetired:
			return true
		}
		return false
	case ManualWishlistVarianceStatusValidated:
		switch next {
		case ManualWishlistVarianceStatusRetired:
			return true
		}
		return false
	case ManualWishlistVarianceStatusPublished:
		switch next {
		case ManualWishlistVarianceStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (m *ManualWishlistVariance) MoveTo(next ManualWishlistVarianceStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual wishlist variance %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (m *ManualWishlistVariance) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "manual wishlist variance", m.Code)
}

func (m *ManualWishlistVariance) EffectiveLoad() float64 {
	return math.Round((float64(m.Retries)-m.FloorValue)*100) / 100
}

func (m *ManualWishlistVariance) Copy() *ManualWishlistVariance {
	return &ManualWishlistVariance{
		Code:       m.Code,
		Label:      m.Label,
		Retries:    m.Retries,
		FloorValue: m.FloorValue,
		UpdatedAt:  m.UpdatedAt,
		Reviewer:   m.Reviewer,
		Capacity:   m.Capacity,
		Brand:      m.Brand,
		StartsAt:   m.StartsAt,
		Status:     m.Status,
	}
}

func (m *ManualWishlistVariance) GroupKey() string {
	return text.Normalize(m.Label)
}

// NewManualWishlistVariance starts a manual wishlist variance in status created.
func NewManualWishlistVariance(code string, label string) *ManualWishlistVariance {
	return &ManualWishlistVariance{
		Code:       code,
		Label:      label,
		Retries:    0,
		FloorValue: 0.0,
		UpdatedAt:  0,
		Reviewer:   "",
		Capacity:   0,
		Brand:      "",
		StartsAt:   0,
		Status:     ManualWishlistVarianceStatusCreated,
	}
}

// ManualWishlistVarianceRule is a rule a manual wishlist variance must pass. Check returns its problems, or
// none.
type ManualWishlistVarianceRule interface {
	Check(item *ManualWishlistVariance) []string
}

type ManualWishlistVarianceRetriesRangeRule struct {
	Min int
	Max int
}

var _ ManualWishlistVarianceRule = (*ManualWishlistVarianceRetriesRangeRule)(nil)

func (m *ManualWishlistVarianceRetriesRangeRule) Check(item *ManualWishlistVariance) []string {
	value := item.Retries
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, m.Max))
	}
	return problems
}

type ManualWishlistVarianceCodeLengthRule struct {
	MaxLength int
}

var _ ManualWishlistVarianceRule = (*ManualWishlistVarianceCodeLengthRule)(nil)

func (m *ManualWishlistVarianceCodeLengthRule) Check(item *ManualWishlistVariance) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualWishlistVarianceUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ ManualWishlistVarianceRule = (*ManualWishlistVarianceUpdatedAtRangeRule)(nil)

func (m *ManualWishlistVarianceUpdatedAtRangeRule) Check(item *ManualWishlistVariance) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, m.Max))
	}
	return problems
}

type ManualWishlistVarianceRequiredCodeRule struct {
	Message string
}

var _ ManualWishlistVarianceRule = (*ManualWishlistVarianceRequiredCodeRule)(nil)

func (m *ManualWishlistVarianceRequiredCodeRule) Check(item *ManualWishlistVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualWishlistVarianceAllowedCodeRule struct {
	Allowed []string
}

var _ ManualWishlistVarianceRule = (*ManualWishlistVarianceAllowedCodeRule)(nil)

func (m *ManualWishlistVarianceAllowedCodeRule) Check(item *ManualWishlistVariance) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

type ManualWishlistVarianceRequiredLabelRule struct {
	Message string
}

var _ ManualWishlistVarianceRule = (*ManualWishlistVarianceRequiredLabelRule)(nil)

func (m *ManualWishlistVarianceRequiredLabelRule) Check(item *ManualWishlistVariance) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualWishlistVarianceValidator runs every rule of a manual wishlist variance.
type ManualWishlistVarianceValidator struct {
	Rules []ManualWishlistVarianceRule
}

func (m *ManualWishlistVarianceValidator) Validate(item *ManualWishlistVariance) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *ManualWishlistVarianceValidator) RequireValid(item *ManualWishlistVariance) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualWishlistVarianceValidator) ValidateAll(items []*ManualWishlistVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualWishlistVarianceValidator() *ManualWishlistVarianceValidator {
	return &ManualWishlistVarianceValidator{
		Rules: []ManualWishlistVarianceRule{
			&ManualWishlistVarianceRetriesRangeRule{Min: 120, Max: 3600},
			&ManualWishlistVarianceCodeLengthRule{MaxLength: 80},
			&ManualWishlistVarianceUpdatedAtRangeRule{Min: 64, Max: 120},
			&ManualWishlistVarianceRequiredCodeRule{Message: "manual wishlist variance needs this field"},
			&ManualWishlistVarianceAllowedCodeRule{Allowed: []string{"lenient"}},
			&ManualWishlistVarianceRequiredLabelRule{Message: "manual wishlist variance needs this field"},
		},
	}
}

// ManualWishlistVarianceStore keeps manual wishlist variances by code.
type ManualWishlistVarianceStore interface {
	Find(code string) (*ManualWishlistVariance, bool)
	Save(item *ManualWishlistVariance)
	Remove(code string) bool
	List() []*ManualWishlistVariance
}

// MemoryManualWishlistVarianceStore keeps records in memory, in the order they were first saved.
type MemoryManualWishlistVarianceStore struct {
	Items map[string]*ManualWishlistVariance
	Order []string
}

var _ ManualWishlistVarianceStore = (*MemoryManualWishlistVarianceStore)(nil)

func (m *MemoryManualWishlistVarianceStore) Find(code string) (*ManualWishlistVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualWishlistVarianceStore) Save(item *ManualWishlistVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualWishlistVarianceStore) Remove(code string) bool {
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

func (m *MemoryManualWishlistVarianceStore) List() []*ManualWishlistVariance {
	out := []*ManualWishlistVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualWishlistVarianceStore() ManualWishlistVarianceStore {
	return &MemoryManualWishlistVarianceStore{Items: map[string]*ManualWishlistVariance{}, Order: []string{}}
}

// CachedManualWishlistVarianceStore serves reads from a short-lived cache in front of another store.
type CachedManualWishlistVarianceStore struct {
	Inner  ManualWishlistVarianceStore
	Cache  *cache.TTLCache[*ManualWishlistVariance]
	Hits   int
	Misses int
}

var _ ManualWishlistVarianceStore = (*CachedManualWishlistVarianceStore)(nil)

func (c *CachedManualWishlistVarianceStore) Find(code string) (*ManualWishlistVariance, bool) {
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

func (c *CachedManualWishlistVarianceStore) Save(item *ManualWishlistVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualWishlistVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualWishlistVarianceStore) List() []*ManualWishlistVariance {
	return c.Inner.List()
}

func NewCachedManualWishlistVarianceStore(inner ManualWishlistVarianceStore, ttl int, clockValue clock.Clock) ManualWishlistVarianceStore {
	return &CachedManualWishlistVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualWishlistVariance](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualWishlistVarianceQuery selects manual wishlist variances. Empty fields match all.
type ManualWishlistVarianceQuery struct {
	Label        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (m *ManualWishlistVarianceQuery) Matches(item *ManualWishlistVariance) bool {
	if m.Label != "" && text.Normalize(item.Label) != text.Normalize(m.Label) {
		return false
	}
	if item.UpdatedAt < m.MinUpdatedAt {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualWishlistVarianceQuery) Apply(items []*ManualWishlistVariance) []*ManualWishlistVariance {
	matched := collections.Filter(items, func(candidate *ManualWishlistVariance) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualWishlistVariances(store ManualWishlistVarianceStore, query *ManualWishlistVarianceQuery) []*ManualWishlistVariance {
	return query.Apply(store.List())
}

// ManualWishlistVarianceFactor is one step of the manual wishlist variance calculation.
type ManualWishlistVarianceFactor interface {
	Describe() string
	Adjust(item *ManualWishlistVariance, value float64) float64
}

type FlaggedManualWishlistVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualWishlistVarianceFactor = (*FlaggedManualWishlistVarianceAdjuster)(nil)

func (f *FlaggedManualWishlistVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualWishlistVarianceAdjuster) Adjust(item *ManualWishlistVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingManualWishlistVarianceAdjuster struct {
	Step float64
}

var _ ManualWishlistVarianceFactor = (*RoundingManualWishlistVarianceAdjuster)(nil)

func (r *RoundingManualWishlistVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualWishlistVarianceAdjuster) Adjust(item *ManualWishlistVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumManualWishlistVarianceAdjuster struct {
	Minimum float64
}

var _ ManualWishlistVarianceFactor = (*MinimumManualWishlistVarianceAdjuster)(nil)

func (m *MinimumManualWishlistVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumManualWishlistVarianceAdjuster) Adjust(item *ManualWishlistVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ManualWishlistVarianceRetriesOffsetAdjuster struct {
	Weight float64
}

var _ ManualWishlistVarianceFactor = (*ManualWishlistVarianceRetriesOffsetAdjuster)(nil)

func (m *ManualWishlistVarianceRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", m.Weight)
}

func (m *ManualWishlistVarianceRetriesOffsetAdjuster) Adjust(item *ManualWishlistVariance, value float64) float64 {
	return value + float64(item.Retries)*m.Weight
}

type LabelManualWishlistVarianceAdjuster struct {
	Factors map[string]float64
}

var _ ManualWishlistVarianceFactor = (*LabelManualWishlistVarianceAdjuster)(nil)

func (l *LabelManualWishlistVarianceAdjuster) Describe() string {
	return "by label"
}

func (l *LabelManualWishlistVarianceAdjuster) Adjust(item *ManualWishlistVariance, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentManualWishlistVarianceAdjuster struct {
	Percent float64
}

var _ ManualWishlistVarianceFactor = (*PercentManualWishlistVarianceAdjuster)(nil)

func (p *PercentManualWishlistVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualWishlistVarianceAdjuster) Adjust(item *ManualWishlistVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ManualWishlistVarianceEngine runs the manual wishlist variance steps in order and keeps a trace of each.
type ManualWishlistVarianceEngine struct {
	Steps   []ManualWishlistVarianceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualWishlistVarianceEngine) Compute(item *ManualWishlistVariance) float64 {
	current := item.EffectiveLoad()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualWishlistVarianceEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualWishlistVarianceEngine) EvaluateAll(items []*ManualWishlistVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Compute(item)
	}
	return results
}

func DefaultManualWishlistVarianceEngine(flagsValue *flags.Registry) *ManualWishlistVarianceEngine {
	return &ManualWishlistVarianceEngine{
		Steps: []ManualWishlistVarianceFactor{
			&FlaggedManualWishlistVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-wishlist-variance-capped",
				Percent: 9.4,
			},
			&RoundingManualWishlistVarianceAdjuster{Step: 0.5},
			&MinimumManualWishlistVarianceAdjuster{Minimum: 3.4},
			&ManualWishlistVarianceRetriesOffsetAdjuster{Weight: 0.08},
			&LabelManualWishlistVarianceAdjuster{Factors: map[string]float64{"central": 1.18}},
			&PercentManualWishlistVarianceAdjuster{Percent: -10.7},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 25154.6,
	}
}

// ManualWishlistVarianceView how screens and exports show a manual wishlist variance.
type ManualWishlistVarianceView struct {
	Code         string
	Label        string
	Retries      string
	FloorValue   string
	UpdatedAt    string
	ReviewerText string
	Capacity     string
	Brand        string
	StartsAtText string
	StatusLabel  string
}

func ToManualWishlistVarianceView(item *ManualWishlistVariance) *ManualWishlistVarianceView {
	return &ManualWishlistVarianceView{
		Code:         text.Truncate(item.Code, 64),
		Label:        item.Label,
		Retries:      strconv.Itoa(item.Retries),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		ReviewerText: item.Reviewer,
		Capacity:     strconv.Itoa(item.Capacity),
		Brand:        item.Brand,
		StartsAtText: strconv.Itoa(item.StartsAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToManualWishlistVarianceViews(items []*ManualWishlistVariance) []*ManualWishlistVarianceView {
	views := []*ManualWishlistVarianceView{}
	for _, item := range items {
		views = append(views, ToManualWishlistVarianceView(item))
	}
	return views
}

func SumManualWishlistVarianceView(view *ManualWishlistVarianceView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedRetries) + parsedFloorValue + float64(parsedUpdatedAt), nil
}

// ManualWishlistVarianceService moves manual wishlist variances through their life cycle and keeps a journal
// of what it did.
type ManualWishlistVarianceService struct {
	Store     ManualWishlistVarianceStore
	Validator *ManualWishlistVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualWishlistVarianceEngine
}

func (m *ManualWishlistVarianceService) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualWishlistVarianceService) Open(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual wishlist variance %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualWishlistVarianceStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (m *ManualWishlistVarianceService) Finish(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual wishlist variance %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualWishlistVarianceStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (m *ManualWishlistVarianceService) Quote(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual wishlist variance %v not found", code)
	}
	result := m.Engine.Compute(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualWishlistVarianceService) Audit(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualWishlistVarianceService(store ManualWishlistVarianceStore, clockValue clock.Clock, flagsValue *flags.Registry) *ManualWishlistVarianceService {
	return &ManualWishlistVarianceService{
		Store:     store,
		Validator: DefaultManualWishlistVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualWishlistVarianceEngine(flagsValue),
	}
}

func ManualWishlistVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ProbeManualWishlistVariance runs the default retry policy against a probe that succeeds late.
func ProbeManualWishlistVariance() int {
	policy := retry.DefaultPolicy("manual-wishlist-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
