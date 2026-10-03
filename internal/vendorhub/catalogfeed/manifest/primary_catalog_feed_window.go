package manifest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryCatalogFeedWindowStatus where a primary catalog feed window is in its life cycle.
type PrimaryCatalogFeedWindowStatus string

const (
	PrimaryCatalogFeedWindowStatusOpen     PrimaryCatalogFeedWindowStatus = "open"
	PrimaryCatalogFeedWindowStatusInReview PrimaryCatalogFeedWindowStatus = "in_review"
	PrimaryCatalogFeedWindowStatusResolved PrimaryCatalogFeedWindowStatus = "resolved"
	PrimaryCatalogFeedWindowStatusReopened PrimaryCatalogFeedWindowStatus = "reopened"
	PrimaryCatalogFeedWindowStatusArchived PrimaryCatalogFeedWindowStatus = "archived"
)

// PrimaryCatalogFeedWindow is the record of a primary catalog feed window and its current status.
type PrimaryCatalogFeedWindow struct {
	Code      string
	Label     string
	Source    string
	ExpiresAt int
	PromoCode string
	Weight    float64
	Priority  int
	Segment   string
	UpdatedAt int
	Status    PrimaryCatalogFeedWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryCatalogFeedWindow) IsTerminal() bool {
	switch p.Status {
	case PrimaryCatalogFeedWindowStatusArchived:
		return true
	}
	return false
}

func (p *PrimaryCatalogFeedWindow) CanMoveTo(next PrimaryCatalogFeedWindowStatus) bool {
	switch p.Status {
	case PrimaryCatalogFeedWindowStatusOpen:
		switch next {
		case PrimaryCatalogFeedWindowStatusInReview, PrimaryCatalogFeedWindowStatusResolved:
			return true
		}
		return false
	case PrimaryCatalogFeedWindowStatusInReview:
		switch next {
		case PrimaryCatalogFeedWindowStatusReopened, PrimaryCatalogFeedWindowStatusArchived:
			return true
		}
		return false
	case PrimaryCatalogFeedWindowStatusResolved:
		switch next {
		case PrimaryCatalogFeedWindowStatusReopened, PrimaryCatalogFeedWindowStatusArchived:
			return true
		}
		return false
	case PrimaryCatalogFeedWindowStatusReopened:
		return next == PrimaryCatalogFeedWindowStatusArchived
	}
	return false
}

func (p *PrimaryCatalogFeedWindow) MoveTo(next PrimaryCatalogFeedWindowStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary catalog feed window %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryCatalogFeedWindow) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "primary catalog feed window", p.Code)
}

func (p *PrimaryCatalogFeedWindow) AdjustedValue() float64 {
	return math.Round((float64(p.ExpiresAt)+float64(p.UpdatedAt))*100) / 100
}

func (p *PrimaryCatalogFeedWindow) Copy() *PrimaryCatalogFeedWindow {
	return &PrimaryCatalogFeedWindow{
		Code:      p.Code,
		Label:     p.Label,
		Source:    p.Source,
		ExpiresAt: p.ExpiresAt,
		PromoCode: p.PromoCode,
		Weight:    p.Weight,
		Priority:  p.Priority,
		Segment:   p.Segment,
		UpdatedAt: p.UpdatedAt,
		Status:    p.Status,
	}
}

func (p *PrimaryCatalogFeedWindow) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPrimaryCatalogFeedWindow starts a primary catalog feed window in status open.
func NewPrimaryCatalogFeedWindow(code string, label string) *PrimaryCatalogFeedWindow {
	return &PrimaryCatalogFeedWindow{
		Code:      code,
		Label:     label,
		Source:    "",
		ExpiresAt: 0,
		PromoCode: "",
		Weight:    0.0,
		Priority:  0,
		Segment:   "",
		UpdatedAt: 0,
		Status:    PrimaryCatalogFeedWindowStatusOpen,
	}
}

// PrimaryCatalogFeedWindowRule is a rule a primary catalog feed window must pass. Check returns its problems,
// or none.
type PrimaryCatalogFeedWindowRule interface {
	Check(item *PrimaryCatalogFeedWindow) []string
}

type PrimaryCatalogFeedWindowSourceLengthRule struct {
	MaxLength int
}

var _ PrimaryCatalogFeedWindowRule = (*PrimaryCatalogFeedWindowSourceLengthRule)(nil)

func (p *PrimaryCatalogFeedWindowSourceLengthRule) Check(item *PrimaryCatalogFeedWindow) []string {
	size := len(item.Source)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryCatalogFeedWindowWeightRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryCatalogFeedWindowRule = (*PrimaryCatalogFeedWindowWeightRangeRule)(nil)

func (p *PrimaryCatalogFeedWindowWeightRangeRule) Check(item *PrimaryCatalogFeedWindow) []string {
	value := item.Weight
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryCatalogFeedWindowPriorityRangeRule struct {
	Min int
	Max int
}

var _ PrimaryCatalogFeedWindowRule = (*PrimaryCatalogFeedWindowPriorityRangeRule)(nil)

func (p *PrimaryCatalogFeedWindowPriorityRangeRule) Check(item *PrimaryCatalogFeedWindow) []string {
	value := item.Priority
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryCatalogFeedWindowUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ PrimaryCatalogFeedWindowRule = (*PrimaryCatalogFeedWindowUpdatedAtRangeRule)(nil)

func (p *PrimaryCatalogFeedWindowUpdatedAtRangeRule) Check(item *PrimaryCatalogFeedWindow) []string {
	value := item.UpdatedAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryCatalogFeedWindowRequiredLabelRule struct {
	Message string
}

var _ PrimaryCatalogFeedWindowRule = (*PrimaryCatalogFeedWindowRequiredLabelRule)(nil)

func (p *PrimaryCatalogFeedWindowRequiredLabelRule) Check(item *PrimaryCatalogFeedWindow) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryCatalogFeedWindowPromoCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryCatalogFeedWindowRule = (*PrimaryCatalogFeedWindowPromoCodeLengthRule)(nil)

func (p *PrimaryCatalogFeedWindowPromoCodeLengthRule) Check(item *PrimaryCatalogFeedWindow) []string {
	size := len(item.PromoCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PrimaryCatalogFeedWindowValidator runs every rule of a primary catalog feed window.
type PrimaryCatalogFeedWindowValidator struct {
	Rules []PrimaryCatalogFeedWindowRule
}

func (p *PrimaryCatalogFeedWindowValidator) Validate(item *PrimaryCatalogFeedWindow) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryCatalogFeedWindowValidator) RequireValid(item *PrimaryCatalogFeedWindow) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryCatalogFeedWindowValidator) ValidateAll(items []*PrimaryCatalogFeedWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryCatalogFeedWindowValidator() *PrimaryCatalogFeedWindowValidator {
	return &PrimaryCatalogFeedWindowValidator{
		Rules: []PrimaryCatalogFeedWindowRule{
			&PrimaryCatalogFeedWindowSourceLengthRule{MaxLength: 32},
			&PrimaryCatalogFeedWindowWeightRangeRule{Min: 5.3, Max: 1889.6},
			&PrimaryCatalogFeedWindowPriorityRangeRule{Min: 255, Max: 3600},
			&PrimaryCatalogFeedWindowUpdatedAtRangeRule{Min: 32, Max: 64},
			&PrimaryCatalogFeedWindowRequiredLabelRule{Message: "primary catalog feed window needs this field"},
			&PrimaryCatalogFeedWindowPromoCodeLengthRule{MaxLength: 64},
		},
	}
}

// PrimaryCatalogFeedWindowStore keeps primary catalog feed windows by code.
type PrimaryCatalogFeedWindowStore interface {
	Find(code string) (*PrimaryCatalogFeedWindow, bool)
	Save(item *PrimaryCatalogFeedWindow)
	Remove(code string) bool
	List() []*PrimaryCatalogFeedWindow
}

// MemoryPrimaryCatalogFeedWindowStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryCatalogFeedWindowStore struct {
	Items map[string]*PrimaryCatalogFeedWindow
	Order []string
}

var _ PrimaryCatalogFeedWindowStore = (*MemoryPrimaryCatalogFeedWindowStore)(nil)

func (m *MemoryPrimaryCatalogFeedWindowStore) Find(code string) (*PrimaryCatalogFeedWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryCatalogFeedWindowStore) Save(item *PrimaryCatalogFeedWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryCatalogFeedWindowStore) Remove(code string) bool {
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

func (m *MemoryPrimaryCatalogFeedWindowStore) List() []*PrimaryCatalogFeedWindow {
	out := []*PrimaryCatalogFeedWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryCatalogFeedWindowStore() PrimaryCatalogFeedWindowStore {
	return &MemoryPrimaryCatalogFeedWindowStore{
		Items: map[string]*PrimaryCatalogFeedWindow{},
		Order: []string{},
	}
}

// CachedPrimaryCatalogFeedWindowStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryCatalogFeedWindowStore struct {
	Inner  PrimaryCatalogFeedWindowStore
	Cache  *cache.TTLCache[*PrimaryCatalogFeedWindow]
	Hits   int
	Misses int
}

var _ PrimaryCatalogFeedWindowStore = (*CachedPrimaryCatalogFeedWindowStore)(nil)

func (c *CachedPrimaryCatalogFeedWindowStore) Find(code string) (*PrimaryCatalogFeedWindow, bool) {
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

func (c *CachedPrimaryCatalogFeedWindowStore) Save(item *PrimaryCatalogFeedWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryCatalogFeedWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryCatalogFeedWindowStore) List() []*PrimaryCatalogFeedWindow {
	return c.Inner.List()
}

func NewCachedPrimaryCatalogFeedWindowStore(inner PrimaryCatalogFeedWindowStore, ttl int, clockValue clock.Clock) PrimaryCatalogFeedWindowStore {
	return &CachedPrimaryCatalogFeedWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryCatalogFeedWindow](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryCatalogFeedWindowQuery selects primary catalog feed windows. Empty fields match all.
type PrimaryCatalogFeedWindowQuery struct {
	Source       string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (p *PrimaryCatalogFeedWindowQuery) Matches(item *PrimaryCatalogFeedWindow) bool {
	if p.Source != "" && text.Normalize(item.Source) != text.Normalize(p.Source) {
		return false
	}
	if item.UpdatedAt < p.MinUpdatedAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryCatalogFeedWindowQuery) Apply(items []*PrimaryCatalogFeedWindow) []*PrimaryCatalogFeedWindow {
	matched := collections.Filter(items, func(candidate *PrimaryCatalogFeedWindow) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryCatalogFeedWindows(store PrimaryCatalogFeedWindowStore, query *PrimaryCatalogFeedWindowQuery) []*PrimaryCatalogFeedWindow {
	return query.Apply(store.List())
}

// PrimaryCatalogFeedWindowStep is one step of the primary catalog feed window calculation.
type PrimaryCatalogFeedWindowStep interface {
	Describe() string
	Adjust(item *PrimaryCatalogFeedWindow, value float64) float64
}

type PercentPrimaryCatalogFeedWindowAdjuster struct {
	Percent float64
}

var _ PrimaryCatalogFeedWindowStep = (*PercentPrimaryCatalogFeedWindowAdjuster)(nil)

func (p *PercentPrimaryCatalogFeedWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryCatalogFeedWindowAdjuster) Adjust(item *PrimaryCatalogFeedWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SourcePrimaryCatalogFeedWindowAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryCatalogFeedWindowStep = (*SourcePrimaryCatalogFeedWindowAdjuster)(nil)

func (s *SourcePrimaryCatalogFeedWindowAdjuster) Describe() string {
	return "by source"
}

func (s *SourcePrimaryCatalogFeedWindowAdjuster) Adjust(item *PrimaryCatalogFeedWindow, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumPrimaryCatalogFeedWindowAdjuster struct {
	Minimum float64
}

var _ PrimaryCatalogFeedWindowStep = (*MinimumPrimaryCatalogFeedWindowAdjuster)(nil)

func (m *MinimumPrimaryCatalogFeedWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPrimaryCatalogFeedWindowAdjuster) Adjust(item *PrimaryCatalogFeedWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PrimaryCatalogFeedWindowEngine runs the primary catalog feed window steps in order and keeps a trace of
// each.
type PrimaryCatalogFeedWindowEngine struct {
	Steps   []PrimaryCatalogFeedWindowStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryCatalogFeedWindowEngine) Run(item *PrimaryCatalogFeedWindow) float64 {
	current := item.AdjustedValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryCatalogFeedWindowEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryCatalogFeedWindowEngine) EvaluateAll(items []*PrimaryCatalogFeedWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPrimaryCatalogFeedWindowEngine() *PrimaryCatalogFeedWindowEngine {
	return &PrimaryCatalogFeedWindowEngine{
		Steps: []PrimaryCatalogFeedWindowStep{
			&PercentPrimaryCatalogFeedWindowAdjuster{Percent: -24.2},
			&SourcePrimaryCatalogFeedWindowAdjuster{Factors: map[string]float64{"west": 1.31}},
			&MinimumPrimaryCatalogFeedWindowAdjuster{Minimum: 25.2},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 96324.9,
	}
}

// PrimaryCatalogFeedWindowView how screens and exports show a primary catalog feed window.
type PrimaryCatalogFeedWindowView struct {
	CodeText      string
	Label         string
	Source        string
	ExpiresAtText string
	PromoCode     string
	Weight        string
	Priority      string
	SegmentText   string
	UpdatedAtText string
	StatusLabel   string
}

func ToPrimaryCatalogFeedWindowView(item *PrimaryCatalogFeedWindow) *PrimaryCatalogFeedWindowView {
	return &PrimaryCatalogFeedWindowView{
		CodeText:      text.Truncate(item.Code, 80),
		Label:         item.Label,
		Source:        text.Truncate(item.Source, 80),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		PromoCode:     item.PromoCode,
		Weight:        strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Priority:      strconv.Itoa(item.Priority),
		SegmentText:   item.Segment,
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryCatalogFeedWindowViews(items []*PrimaryCatalogFeedWindow) []*PrimaryCatalogFeedWindowView {
	views := []*PrimaryCatalogFeedWindowView{}
	for _, item := range items {
		views = append(views, ToPrimaryCatalogFeedWindowView(item))
	}
	return views
}

func SumPrimaryCatalogFeedWindowView(view *PrimaryCatalogFeedWindowView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedExpiresAt) + parsedWeight + float64(parsedPriority), nil
}

// PrimaryCatalogFeedWindowWorkflow moves primary catalog feed windows through their life cycle and keeps a
// journal of what it did.
type PrimaryCatalogFeedWindowWorkflow struct {
	Store     PrimaryCatalogFeedWindowStore
	Validator *PrimaryCatalogFeedWindowValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PrimaryCatalogFeedWindowEngine
}

func (p *PrimaryCatalogFeedWindowWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryCatalogFeedWindowWorkflow) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary catalog feed window %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryCatalogFeedWindowStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (p *PrimaryCatalogFeedWindowWorkflow) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary catalog feed window %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryCatalogFeedWindowStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (p *PrimaryCatalogFeedWindowWorkflow) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("primary catalog feed window %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PrimaryCatalogFeedWindowWorkflow) Audit(cutoff int) int {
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

func NewPrimaryCatalogFeedWindowWorkflow(store PrimaryCatalogFeedWindowStore, clockValue clock.Clock) *PrimaryCatalogFeedWindowWorkflow {
	return &PrimaryCatalogFeedWindowWorkflow{
		Store:     store,
		Validator: DefaultPrimaryCatalogFeedWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPrimaryCatalogFeedWindowEngine(),
	}
}

// NormalizePrimaryCatalogFeedWindowCode puts a primary catalog feed window code in its canonical PCFW- form.
func NormalizePrimaryCatalogFeedWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PCFW-") {
		return clean
	}
	return fmt.Sprintf("PCFW-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PrimaryCatalogFeedWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
