// Package agreement holds the seller tier agreement records of marketplace's seller tier work, and the rules,
// stores, and calculations around them.
package agreement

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

// SellerTierAgreementStatus where a seller tier agreement is in its life cycle.
type SellerTierAgreementStatus string

const (
	SellerTierAgreementStatusPlanned    SellerTierAgreementStatus = "planned"
	SellerTierAgreementStatusScheduled  SellerTierAgreementStatus = "scheduled"
	SellerTierAgreementStatusInProgress SellerTierAgreementStatus = "in_progress"
	SellerTierAgreementStatusCompleted  SellerTierAgreementStatus = "completed"
	SellerTierAgreementStatusCancelled  SellerTierAgreementStatus = "cancelled"
)

// SellerTierAgreement is a seller tier agreement. Its code is unique within a tenant.
type SellerTierAgreement struct {
	Code      string
	Title     string
	Timezone  string
	Ratio     float64
	ExpiresAt int
	Score     float64
	Locale    string
	VendorID  string
	Country   string
	Rate      float64
	Status    SellerTierAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierAgreement) IsTerminal() bool {
	switch s.Status {
	case SellerTierAgreementStatusCancelled:
		return true
	}
	return false
}

func (s *SellerTierAgreement) CanMoveTo(next SellerTierAgreementStatus) bool {
	switch s.Status {
	case SellerTierAgreementStatusPlanned:
		return next == SellerTierAgreementStatusInProgress
	case SellerTierAgreementStatusScheduled:
		switch next {
		case SellerTierAgreementStatusInProgress, SellerTierAgreementStatusCompleted:
			return true
		}
		return false
	case SellerTierAgreementStatusInProgress:
		switch next {
		case SellerTierAgreementStatusCompleted, SellerTierAgreementStatusCancelled:
			return true
		}
		return false
	case SellerTierAgreementStatusCompleted:
		return next == SellerTierAgreementStatusCancelled
	}
	return false
}

func (s *SellerTierAgreement) MoveTo(next SellerTierAgreementStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier agreement %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *SellerTierAgreement) Label() string {
	return fmt.Sprintf("%v %v", "seller tier agreement", s.Code)
}

func (s *SellerTierAgreement) ProjectedTotal() float64 {
	return math.Round((s.Score+s.Ratio)*100) / 100
}

func (s *SellerTierAgreement) Copy() *SellerTierAgreement {
	return &SellerTierAgreement{
		Code:      s.Code,
		Title:     s.Title,
		Timezone:  s.Timezone,
		Ratio:     s.Ratio,
		ExpiresAt: s.ExpiresAt,
		Score:     s.Score,
		Locale:    s.Locale,
		VendorID:  s.VendorID,
		Country:   s.Country,
		Rate:      s.Rate,
		Status:    s.Status,
	}
}

func (s *SellerTierAgreement) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewSellerTierAgreement starts a seller tier agreement in status planned.
func NewSellerTierAgreement(code string, title string) *SellerTierAgreement {
	return &SellerTierAgreement{
		Code:      code,
		Title:     title,
		Timezone:  "",
		Ratio:     0.0,
		ExpiresAt: 0,
		Score:     0.0,
		Locale:    "",
		VendorID:  "",
		Country:   "",
		Rate:      0.0,
		Status:    SellerTierAgreementStatusPlanned,
	}
}

// SellerTierAgreementRule is a rule a seller tier agreement must pass. Check returns its problems, or none.
type SellerTierAgreementRule interface {
	Check(item *SellerTierAgreement) []string
}

type SellerTierAgreementCodeLengthRule struct {
	MaxLength int
}

var _ SellerTierAgreementRule = (*SellerTierAgreementCodeLengthRule)(nil)

func (s *SellerTierAgreementCodeLengthRule) Check(item *SellerTierAgreement) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierAgreementTimezoneLengthRule struct {
	MaxLength int
}

var _ SellerTierAgreementRule = (*SellerTierAgreementTimezoneLengthRule)(nil)

func (s *SellerTierAgreementTimezoneLengthRule) Check(item *SellerTierAgreement) []string {
	size := len(item.Timezone)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierAgreementRequiredTimezoneRule struct {
	Message string
}

var _ SellerTierAgreementRule = (*SellerTierAgreementRequiredTimezoneRule)(nil)

func (s *SellerTierAgreementRequiredTimezoneRule) Check(item *SellerTierAgreement) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierAgreementAllowedVendorIDRule struct {
	Allowed []string
}

var _ SellerTierAgreementRule = (*SellerTierAgreementAllowedVendorIDRule)(nil)

func (s *SellerTierAgreementAllowedVendorIDRule) Check(item *SellerTierAgreement) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.VendorID)) {
		return []string{fmt.Sprintf("vendor id %v is unknown", item.VendorID)}
	}
	return []string{}
}

type SellerTierAgreementExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ SellerTierAgreementRule = (*SellerTierAgreementExpiresAtRangeRule)(nil)

func (s *SellerTierAgreementExpiresAtRangeRule) Check(item *SellerTierAgreement) []string {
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

// SellerTierAgreementValidator runs every rule of a seller tier agreement.
type SellerTierAgreementValidator struct {
	Rules []SellerTierAgreementRule
}

func (s *SellerTierAgreementValidator) Validate(item *SellerTierAgreement) []string {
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

func (s *SellerTierAgreementValidator) RequireValid(item *SellerTierAgreement) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierAgreementValidator) ValidateAll(items []*SellerTierAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierAgreementValidator() *SellerTierAgreementValidator {
	return &SellerTierAgreementValidator{
		Rules: []SellerTierAgreementRule{
			&SellerTierAgreementCodeLengthRule{MaxLength: 32},
			&SellerTierAgreementTimezoneLengthRule{MaxLength: 80},
			&SellerTierAgreementRequiredTimezoneRule{Message: "seller tier agreement needs a value"},
			&SellerTierAgreementAllowedVendorIDRule{Allowed: []string{"weighted", "strict"}},
			&SellerTierAgreementExpiresAtRangeRule{Min: 16, Max: 120},
		},
	}
}

// SellerTierAgreementStore keeps seller tier agreements by code.
type SellerTierAgreementStore interface {
	Find(code string) (*SellerTierAgreement, bool)
	Save(item *SellerTierAgreement)
	Remove(code string) bool
	List() []*SellerTierAgreement
}

// MemorySellerTierAgreementStore keeps records in memory, in the order they were first saved.
type MemorySellerTierAgreementStore struct {
	Items map[string]*SellerTierAgreement
	Order []string
}

var _ SellerTierAgreementStore = (*MemorySellerTierAgreementStore)(nil)

func (m *MemorySellerTierAgreementStore) Find(code string) (*SellerTierAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierAgreementStore) Save(item *SellerTierAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierAgreementStore) Remove(code string) bool {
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

func (m *MemorySellerTierAgreementStore) List() []*SellerTierAgreement {
	out := []*SellerTierAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierAgreementStore() SellerTierAgreementStore {
	return &MemorySellerTierAgreementStore{Items: map[string]*SellerTierAgreement{}, Order: []string{}}
}

// CachedSellerTierAgreementStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierAgreementStore struct {
	Inner  SellerTierAgreementStore
	Cache  *cache.TTLCache[*SellerTierAgreement]
	Hits   int
	Misses int
}

var _ SellerTierAgreementStore = (*CachedSellerTierAgreementStore)(nil)

func (c *CachedSellerTierAgreementStore) Find(code string) (*SellerTierAgreement, bool) {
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

func (c *CachedSellerTierAgreementStore) Save(item *SellerTierAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierAgreementStore) List() []*SellerTierAgreement {
	return c.Inner.List()
}

func NewCachedSellerTierAgreementStore(inner SellerTierAgreementStore, ttl int, clockValue clock.Clock) SellerTierAgreementStore {
	return &CachedSellerTierAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierAgreement](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierAgreementQuery selects seller tier agreements. Empty fields match all.
type SellerTierAgreementQuery struct {
	Locale   string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (s *SellerTierAgreementQuery) Matches(item *SellerTierAgreement) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.Ratio < s.MinRatio {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierAgreementQuery) Apply(items []*SellerTierAgreement) []*SellerTierAgreement {
	matched := collections.Filter(items, func(candidate *SellerTierAgreement) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierAgreements(store SellerTierAgreementStore, query *SellerTierAgreementQuery) []*SellerTierAgreement {
	return query.Apply(store.List())
}

// SellerTierAgreementFactor is one step of the seller tier agreement calculation.
type SellerTierAgreementFactor interface {
	Describe() string
	Adjust(item *SellerTierAgreement, value float64) float64
}

type FlaggedSellerTierAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SellerTierAgreementFactor = (*FlaggedSellerTierAgreementAdjuster)(nil)

func (f *FlaggedSellerTierAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSellerTierAgreementAdjuster) Adjust(item *SellerTierAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SellerTierAgreementRatioOffsetAdjuster struct {
	Weight float64
}

var _ SellerTierAgreementFactor = (*SellerTierAgreementRatioOffsetAdjuster)(nil)

func (s *SellerTierAgreementRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", s.Weight)
}

func (s *SellerTierAgreementRatioOffsetAdjuster) Adjust(item *SellerTierAgreement, value float64) float64 {
	return value + item.Ratio*s.Weight
}

type PercentSellerTierAgreementAdjuster struct {
	Percent float64
}

var _ SellerTierAgreementFactor = (*PercentSellerTierAgreementAdjuster)(nil)

func (p *PercentSellerTierAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierAgreementAdjuster) Adjust(item *SellerTierAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LocaleSellerTierAgreementAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierAgreementFactor = (*LocaleSellerTierAgreementAdjuster)(nil)

func (l *LocaleSellerTierAgreementAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleSellerTierAgreementAdjuster) Adjust(item *SellerTierAgreement, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapSellerTierAgreementAdjuster struct {
	Cap float64
}

var _ SellerTierAgreementFactor = (*CapSellerTierAgreementAdjuster)(nil)

func (c *CapSellerTierAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierAgreementAdjuster) Adjust(item *SellerTierAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumSellerTierAgreementAdjuster struct {
	Minimum float64
}

var _ SellerTierAgreementFactor = (*MinimumSellerTierAgreementAdjuster)(nil)

func (m *MinimumSellerTierAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSellerTierAgreementAdjuster) Adjust(item *SellerTierAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// SellerTierAgreementEngine runs the seller tier agreement steps in order and keeps a trace of each.
type SellerTierAgreementEngine struct {
	Steps   []SellerTierAgreementFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierAgreementEngine) Evaluate(item *SellerTierAgreement) float64 {
	current := item.ProjectedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SellerTierAgreementEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierAgreementEngine) EvaluateAll(items []*SellerTierAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSellerTierAgreementEngine(flagsValue *flags.Registry) *SellerTierAgreementEngine {
	return &SellerTierAgreementEngine{
		Steps: []SellerTierAgreementFactor{
			&FlaggedSellerTierAgreementAdjuster{
				Flags:   flagsValue,
				Flag:    "seller-tier-agreement-legacy",
				Percent: 7.2,
			},
			&SellerTierAgreementRatioOffsetAdjuster{Weight: 0.82},
			&PercentSellerTierAgreementAdjuster{Percent: 7.3},
			&LocaleSellerTierAgreementAdjuster{
				Factors: map[string]float64{"east": 1.1, "north": 1.33, "west": 1.02},
			},
			&CapSellerTierAgreementAdjuster{Cap: 16665.0},
			&MinimumSellerTierAgreementAdjuster{Minimum: 40.1},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 67442.6,
	}
}

// SellerTierAgreementView how screens and exports show a seller tier agreement.
type SellerTierAgreementView struct {
	Code        string
	Title       string
	Timezone    string
	Ratio       string
	ExpiresAt   string
	ScoreText   string
	Locale      string
	VendorID    string
	Country     string
	Rate        string
	StatusLabel string
}

func ToSellerTierAgreementView(item *SellerTierAgreement) *SellerTierAgreementView {
	return &SellerTierAgreementView{
		Code:        item.Code,
		Title:       text.Truncate(item.Title, 64),
		Timezone:    item.Timezone,
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		Locale:      text.Truncate(item.Locale, 40),
		VendorID:    item.VendorID,
		Country:     item.Country,
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSellerTierAgreementViews(items []*SellerTierAgreement) []*SellerTierAgreementView {
	views := []*SellerTierAgreementView{}
	for _, item := range items {
		views = append(views, ToSellerTierAgreementView(item))
	}
	return views
}

func SumSellerTierAgreementView(view *SellerTierAgreementView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedRatio + float64(parsedExpiresAt) + parsedScore, nil
}

// SellerTierAgreementDesk moves seller tier agreements through their life cycle and keeps a journal of what
// it did.
type SellerTierAgreementDesk struct {
	Store     SellerTierAgreementStore
	Validator *SellerTierAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SellerTierAgreementEngine
}

func (s *SellerTierAgreementDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SellerTierAgreementDesk) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier agreement %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SellerTierAgreementStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *SellerTierAgreementDesk) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier agreement %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SellerTierAgreementStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *SellerTierAgreementDesk) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seller tier agreement %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SellerTierAgreementDesk) ReviewStale(cutoff int) int {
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

func NewSellerTierAgreementDesk(store SellerTierAgreementStore, clockValue clock.Clock, flagsValue *flags.Registry) *SellerTierAgreementDesk {
	return &SellerTierAgreementDesk{
		Store:     store,
		Validator: DefaultSellerTierAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSellerTierAgreementEngine(flagsValue),
	}
}

func MergeSellerTierAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func SellerTierAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ProbeSellerTierAgreement runs the default retry policy against a probe that succeeds late.
func ProbeSellerTierAgreement() int {
	policy := retry.DefaultPolicy("seller-tier-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifySellerTierAgreement names the band a seller tier agreement score falls in.
func ClassifySellerTierAgreement(score float64) string {
	if score < 43.7 {
		return "medium"
	}
	if score < 51.7 {
		return "critical"
	}
	if score < 80.3 {
		return "ok"
	}
	return "minimal"
}
