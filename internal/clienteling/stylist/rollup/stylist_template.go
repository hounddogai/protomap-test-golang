package rollup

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

// StylistTemplateStatus where a stylist template is in its life cycle.
type StylistTemplateStatus string

const (
	StylistTemplateStatusIdle     StylistTemplateStatus = "idle"
	StylistTemplateStatusWarming  StylistTemplateStatus = "warming"
	StylistTemplateStatusReady    StylistTemplateStatus = "ready"
	StylistTemplateStatusDraining StylistTemplateStatus = "draining"
	StylistTemplateStatusStopped  StylistTemplateStatus = "stopped"
)

// StylistTemplate is one stylist template, with what the planners need to act on it.
type StylistTemplate struct {
	Code         string
	Name         string
	Margin       float64
	ContactEmail string
	Retries      int
	Limit        int
	GraceDays    int
	Status       StylistTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistTemplate) IsTerminal() bool {
	switch s.Status {
	case StylistTemplateStatusStopped:
		return true
	}
	return false
}

func (s *StylistTemplate) CanMoveTo(next StylistTemplateStatus) bool {
	switch s.Status {
	case StylistTemplateStatusIdle:
		return next == StylistTemplateStatusWarming || next == StylistTemplateStatusStopped
	case StylistTemplateStatusWarming:
		switch next {
		case StylistTemplateStatusStopped:
			return true
		}
		return false
	case StylistTemplateStatusReady:
		switch next {
		case StylistTemplateStatusDraining:
			return true
		}
		return false
	case StylistTemplateStatusDraining:
		return next == StylistTemplateStatusStopped
	}
	return false
}

func (s *StylistTemplate) MoveTo(next StylistTemplateStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist template %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistTemplate) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *StylistTemplate) NetExposure() float64 {
	return math.Round(s.Margin*float64(s.Retries)*100) / 100
}

func (s *StylistTemplate) Copy() *StylistTemplate {
	return &StylistTemplate{
		Code:         s.Code,
		Name:         s.Name,
		Margin:       s.Margin,
		ContactEmail: s.ContactEmail,
		Retries:      s.Retries,
		Limit:        s.Limit,
		GraceDays:    s.GraceDays,
		Status:       s.Status,
	}
}

func (s *StylistTemplate) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewStylistTemplate starts a stylist template in status idle.
func NewStylistTemplate(code string, name string) *StylistTemplate {
	return &StylistTemplate{
		Code:         code,
		Name:         name,
		Margin:       0.0,
		ContactEmail: "",
		Retries:      0,
		Limit:        0,
		GraceDays:    0,
		Status:       StylistTemplateStatusIdle,
	}
}

// StylistTemplateRule is a rule a stylist template must pass. Check returns its problems, or none.
type StylistTemplateRule interface {
	Check(item *StylistTemplate) []string
}

type StylistTemplateNameLengthRule struct {
	MaxLength int
}

var _ StylistTemplateRule = (*StylistTemplateNameLengthRule)(nil)

func (s *StylistTemplateNameLengthRule) Check(item *StylistTemplate) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistTemplateLimitRangeRule struct {
	Min int
	Max int
}

var _ StylistTemplateRule = (*StylistTemplateLimitRangeRule)(nil)

func (s *StylistTemplateLimitRangeRule) Check(item *StylistTemplate) []string {
	value := item.Limit
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StylistTemplateGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ StylistTemplateRule = (*StylistTemplateGraceDaysRangeRule)(nil)

func (s *StylistTemplateGraceDaysRangeRule) Check(item *StylistTemplate) []string {
	value := item.GraceDays
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StylistTemplateRequiredNameRule struct {
	Message string
}

var _ StylistTemplateRule = (*StylistTemplateRequiredNameRule)(nil)

func (s *StylistTemplateRequiredNameRule) Check(item *StylistTemplate) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// StylistTemplateValidator runs every rule of a stylist template.
type StylistTemplateValidator struct {
	Rules []StylistTemplateRule
}

func (s *StylistTemplateValidator) Validate(item *StylistTemplate) []string {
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

func (s *StylistTemplateValidator) RequireValid(item *StylistTemplate) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistTemplateValidator) ValidateAll(items []*StylistTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistTemplateValidator() *StylistTemplateValidator {
	return &StylistTemplateValidator{
		Rules: []StylistTemplateRule{
			&StylistTemplateNameLengthRule{MaxLength: 64},
			&StylistTemplateLimitRangeRule{Min: 32, Max: 64},
			&StylistTemplateGraceDaysRangeRule{Min: 16, Max: 32},
			&StylistTemplateRequiredNameRule{Message: "stylist template needs an entry"},
		},
	}
}

// StylistTemplateStore keeps stylist templates by code.
type StylistTemplateStore interface {
	Find(code string) (*StylistTemplate, bool)
	Save(item *StylistTemplate)
	Remove(code string) bool
	List() []*StylistTemplate
}

// MemoryStylistTemplateStore keeps records in memory, in the order they were first saved.
type MemoryStylistTemplateStore struct {
	Items map[string]*StylistTemplate
	Order []string
}

var _ StylistTemplateStore = (*MemoryStylistTemplateStore)(nil)

func (m *MemoryStylistTemplateStore) Find(code string) (*StylistTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistTemplateStore) Save(item *StylistTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistTemplateStore) Remove(code string) bool {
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

func (m *MemoryStylistTemplateStore) List() []*StylistTemplate {
	out := []*StylistTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistTemplateStore() StylistTemplateStore {
	return &MemoryStylistTemplateStore{Items: map[string]*StylistTemplate{}, Order: []string{}}
}

// CachedStylistTemplateStore serves reads from a short-lived cache in front of another store.
type CachedStylistTemplateStore struct {
	Inner  StylistTemplateStore
	Cache  *cache.TTLCache[*StylistTemplate]
	Hits   int
	Misses int
}

var _ StylistTemplateStore = (*CachedStylistTemplateStore)(nil)

func (c *CachedStylistTemplateStore) Find(code string) (*StylistTemplate, bool) {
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

func (c *CachedStylistTemplateStore) Save(item *StylistTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistTemplateStore) List() []*StylistTemplate {
	return c.Inner.List()
}

func NewCachedStylistTemplateStore(inner StylistTemplateStore, ttl int, clockValue clock.Clock) StylistTemplateStore {
	return &CachedStylistTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistTemplate](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistTemplateQuery selects stylist templates. Empty fields match all.
type StylistTemplateQuery struct {
	Name       string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (s *StylistTemplateQuery) Matches(item *StylistTemplate) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Retries < s.MinRetries {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistTemplateQuery) Apply(items []*StylistTemplate) []*StylistTemplate {
	matched := collections.Filter(items, func(candidate *StylistTemplate) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistTemplates(store StylistTemplateStore, query *StylistTemplateQuery) []*StylistTemplate {
	return query.Apply(store.List())
}

// StylistTemplateFactor is one step of the stylist template calculation.
type StylistTemplateFactor interface {
	Describe() string
	Adjust(item *StylistTemplate, value float64) float64
}

type RoundingStylistTemplateAdjuster struct {
	Step float64
}

var _ StylistTemplateFactor = (*RoundingStylistTemplateAdjuster)(nil)

func (r *RoundingStylistTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStylistTemplateAdjuster) Adjust(item *StylistTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedStylistTemplateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistTemplateFactor = (*FlaggedStylistTemplateAdjuster)(nil)

func (f *FlaggedStylistTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistTemplateAdjuster) Adjust(item *StylistTemplate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentStylistTemplateAdjuster struct {
	Percent float64
}

var _ StylistTemplateFactor = (*PercentStylistTemplateAdjuster)(nil)

func (p *PercentStylistTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStylistTemplateAdjuster) Adjust(item *StylistTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumStylistTemplateAdjuster struct {
	Minimum float64
}

var _ StylistTemplateFactor = (*MinimumStylistTemplateAdjuster)(nil)

func (m *MinimumStylistTemplateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStylistTemplateAdjuster) Adjust(item *StylistTemplate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type NameStylistTemplateAdjuster struct {
	Factors map[string]float64
}

var _ StylistTemplateFactor = (*NameStylistTemplateAdjuster)(nil)

func (n *NameStylistTemplateAdjuster) Describe() string {
	return "by name"
}

func (n *NameStylistTemplateAdjuster) Adjust(item *StylistTemplate, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// StylistTemplateEngine runs the stylist template steps in order and keeps a trace of each.
type StylistTemplateEngine struct {
	Steps   []StylistTemplateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistTemplateEngine) Compute(item *StylistTemplate) float64 {
	current := item.NetExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StylistTemplateEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistTemplateEngine) EvaluateAll(items []*StylistTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStylistTemplateEngine(flagsValue *flags.Registry) *StylistTemplateEngine {
	return &StylistTemplateEngine{
		Steps: []StylistTemplateFactor{
			&RoundingStylistTemplateAdjuster{Step: 0.1},
			&FlaggedStylistTemplateAdjuster{Flags: flagsValue, Flag: "stylist-template-manual", Percent: -2.0},
			&PercentStylistTemplateAdjuster{Percent: 6.8},
			&MinimumStylistTemplateAdjuster{Minimum: 48.0},
			&NameStylistTemplateAdjuster{
				Factors: map[string]float64{"online": 0.9, "central": 0.91, "retail": 1.33},
			},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 1866.1,
	}
}

// StylistTemplateView how screens and exports show a stylist template.
type StylistTemplateView struct {
	Code         string
	Name         string
	Margin       string
	ContactEmail string
	RetriesText  string
	Limit        string
	GraceDays    string
	StatusLabel  string
}

func ToStylistTemplateView(item *StylistTemplate) *StylistTemplateView {
	return &StylistTemplateView{
		Code:         item.Code,
		Name:         item.Name,
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		ContactEmail: item.ContactEmail,
		RetriesText:  strconv.Itoa(item.Retries),
		Limit:        strconv.Itoa(item.Limit),
		GraceDays:    strconv.Itoa(item.GraceDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStylistTemplateViews(items []*StylistTemplate) []*StylistTemplateView {
	views := []*StylistTemplateView{}
	for _, item := range items {
		views = append(views, ToStylistTemplateView(item))
	}
	return views
}

func SumStylistTemplateView(view *StylistTemplateView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedMargin + float64(parsedRetries) + float64(parsedLimit), nil
}

// StylistTemplateService moves stylist templates through their life cycle and keeps a journal of what it did.
type StylistTemplateService struct {
	Store     StylistTemplateStore
	Validator *StylistTemplateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StylistTemplateEngine
}

func (s *StylistTemplateService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StylistTemplateService) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist template %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StylistTemplateStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *StylistTemplateService) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist template %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StylistTemplateStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *StylistTemplateService) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("stylist template %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StylistTemplateService) ReviewStale(cutoff int) int {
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

func NewStylistTemplateService(store StylistTemplateStore, clockValue clock.Clock, flagsValue *flags.Registry) *StylistTemplateService {
	return &StylistTemplateService{
		Store:     store,
		Validator: DefaultStylistTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStylistTemplateEngine(flagsValue),
	}
}

// ClassifyStylistTemplate names the band a stylist template score falls in.
func ClassifyStylistTemplate(score float64) string {
	if score < 10.0 {
		return "elevated"
	}
	if score < 11.7 {
		return "ok"
	}
	if score < 14.8 {
		return "watch"
	}
	if score < 99.6 {
		return "low"
	}
	return "critical"
}

// StylistTemplateBudgetFit counts how many amounts fit in a budget of 1774.0, in order.
func StylistTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1774.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func StylistTemplateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.33
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func StylistTemplateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
