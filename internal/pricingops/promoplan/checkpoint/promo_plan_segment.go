package checkpoint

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

// PromoPlanSegmentStatus where a promo plan segment is in its life cycle.
type PromoPlanSegmentStatus string

const (
	PromoPlanSegmentStatusRequested PromoPlanSegmentStatus = "requested"
	PromoPlanSegmentStatusGranted   PromoPlanSegmentStatus = "granted"
	PromoPlanSegmentStatusRevoked   PromoPlanSegmentStatus = "revoked"
	PromoPlanSegmentStatusExpired   PromoPlanSegmentStatus = "expired"
)

// PromoPlanSegment is a promo plan segment. Its code is unique within a tenant.
type PromoPlanSegment struct {
	Code       string
	Title      string
	Aisle      string
	Locale     string
	Ceiling    float64
	MarginRate float64
	StoreID    string
	CreatedAt  int
	BatchSize  int
	Score      float64
	Status     PromoPlanSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanSegment) IsTerminal() bool {
	switch p.Status {
	case PromoPlanSegmentStatusExpired:
		return true
	}
	return false
}

func (p *PromoPlanSegment) CanMoveTo(next PromoPlanSegmentStatus) bool {
	switch p.Status {
	case PromoPlanSegmentStatusRequested:
		return next == PromoPlanSegmentStatusGranted
	case PromoPlanSegmentStatusGranted:
		switch next {
		case PromoPlanSegmentStatusRevoked, PromoPlanSegmentStatusExpired:
			return true
		}
		return false
	case PromoPlanSegmentStatusRevoked:
		return next == PromoPlanSegmentStatusExpired
	}
	return false
}

func (p *PromoPlanSegment) MoveTo(next PromoPlanSegmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan segment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PromoPlanSegment) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Title)
}

func (p *PromoPlanSegment) NetExposure() float64 {
	return math.Round((float64(p.CreatedAt)-p.Ceiling)*100) / 100
}

func (p *PromoPlanSegment) Copy() *PromoPlanSegment {
	return &PromoPlanSegment{
		Code:       p.Code,
		Title:      p.Title,
		Aisle:      p.Aisle,
		Locale:     p.Locale,
		Ceiling:    p.Ceiling,
		MarginRate: p.MarginRate,
		StoreID:    p.StoreID,
		CreatedAt:  p.CreatedAt,
		BatchSize:  p.BatchSize,
		Score:      p.Score,
		Status:     p.Status,
	}
}

func (p *PromoPlanSegment) GroupKey() string {
	return text.Normalize(p.Locale)
}

// NewPromoPlanSegment starts a promo plan segment in status requested.
func NewPromoPlanSegment(code string, title string) *PromoPlanSegment {
	return &PromoPlanSegment{
		Code:       code,
		Title:      title,
		Aisle:      "",
		Locale:     "",
		Ceiling:    0.0,
		MarginRate: 0.0,
		StoreID:    "",
		CreatedAt:  0,
		BatchSize:  0,
		Score:      0.0,
		Status:     PromoPlanSegmentStatusRequested,
	}
}

// PromoPlanSegmentRule is a rule a promo plan segment must pass. Check returns its problems, or none.
type PromoPlanSegmentRule interface {
	Check(item *PromoPlanSegment) []string
}

type PromoPlanSegmentRequiredCodeRule struct {
	Message string
}

var _ PromoPlanSegmentRule = (*PromoPlanSegmentRequiredCodeRule)(nil)

func (p *PromoPlanSegmentRequiredCodeRule) Check(item *PromoPlanSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanSegmentBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ PromoPlanSegmentRule = (*PromoPlanSegmentBatchSizeRangeRule)(nil)

func (p *PromoPlanSegmentBatchSizeRangeRule) Check(item *PromoPlanSegment) []string {
	value := item.BatchSize
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, p.Max))
	}
	return problems
}

type PromoPlanSegmentRequiredTitleRule struct {
	Message string
}

var _ PromoPlanSegmentRule = (*PromoPlanSegmentRequiredTitleRule)(nil)

func (p *PromoPlanSegmentRequiredTitleRule) Check(item *PromoPlanSegment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanSegmentCodePrefixRule struct {
	Prefix string
}

var _ PromoPlanSegmentRule = (*PromoPlanSegmentCodePrefixRule)(nil)

func (p *PromoPlanSegmentCodePrefixRule) Check(item *PromoPlanSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PromoPlanSegmentValidator runs every rule of a promo plan segment.
type PromoPlanSegmentValidator struct {
	Rules []PromoPlanSegmentRule
}

func (p *PromoPlanSegmentValidator) Validate(item *PromoPlanSegment) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PromoPlanSegmentValidator) RequireValid(item *PromoPlanSegment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanSegmentValidator) ValidateAll(items []*PromoPlanSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanSegmentValidator() *PromoPlanSegmentValidator {
	return &PromoPlanSegmentValidator{
		Rules: []PromoPlanSegmentRule{
			&PromoPlanSegmentRequiredCodeRule{Message: "promo plan segment needs this field"},
			&PromoPlanSegmentBatchSizeRangeRule{Min: 64, Max: 64},
			&PromoPlanSegmentRequiredTitleRule{Message: "promo plan segment needs a value"},
			&PromoPlanSegmentCodePrefixRule{Prefix: "Q"},
		},
	}
}

// PromoPlanSegmentStore keeps promo plan segments by code.
type PromoPlanSegmentStore interface {
	Find(code string) (*PromoPlanSegment, bool)
	Save(item *PromoPlanSegment)
	Remove(code string) bool
	List() []*PromoPlanSegment
}

// MemoryPromoPlanSegmentStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanSegmentStore struct {
	Items map[string]*PromoPlanSegment
	Order []string
}

var _ PromoPlanSegmentStore = (*MemoryPromoPlanSegmentStore)(nil)

func (m *MemoryPromoPlanSegmentStore) Find(code string) (*PromoPlanSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanSegmentStore) Save(item *PromoPlanSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanSegmentStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanSegmentStore) List() []*PromoPlanSegment {
	out := []*PromoPlanSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanSegmentStore() PromoPlanSegmentStore {
	return &MemoryPromoPlanSegmentStore{Items: map[string]*PromoPlanSegment{}, Order: []string{}}
}

// CachedPromoPlanSegmentStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanSegmentStore struct {
	Inner  PromoPlanSegmentStore
	Cache  *cache.TTLCache[*PromoPlanSegment]
	Hits   int
	Misses int
}

var _ PromoPlanSegmentStore = (*CachedPromoPlanSegmentStore)(nil)

func (c *CachedPromoPlanSegmentStore) Find(code string) (*PromoPlanSegment, bool) {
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

func (c *CachedPromoPlanSegmentStore) Save(item *PromoPlanSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanSegmentStore) List() []*PromoPlanSegment {
	return c.Inner.List()
}

func NewCachedPromoPlanSegmentStore(inner PromoPlanSegmentStore, ttl int, clockValue clock.Clock) PromoPlanSegmentStore {
	return &CachedPromoPlanSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanSegment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanSegmentQuery selects promo plan segments. Empty fields match all.
type PromoPlanSegmentQuery struct {
	Locale        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (p *PromoPlanSegmentQuery) Matches(item *PromoPlanSegment) bool {
	if p.Locale != "" && text.Normalize(item.Locale) != text.Normalize(p.Locale) {
		return false
	}
	if item.MarginRate < p.MinMarginRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanSegmentQuery) Apply(items []*PromoPlanSegment) []*PromoPlanSegment {
	matched := collections.Filter(items, func(candidate *PromoPlanSegment) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanSegments(store PromoPlanSegmentStore, query *PromoPlanSegmentQuery) []*PromoPlanSegment {
	return query.Apply(store.List())
}

// PromoPlanSegmentAdjuster is one step of the promo plan segment calculation.
type PromoPlanSegmentAdjuster interface {
	Describe() string
	Adjust(item *PromoPlanSegment, value float64) float64
}

type PercentPromoPlanSegmentAdjuster struct {
	Percent float64
}

var _ PromoPlanSegmentAdjuster = (*PercentPromoPlanSegmentAdjuster)(nil)

func (p *PercentPromoPlanSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPromoPlanSegmentAdjuster) Adjust(item *PromoPlanSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingPromoPlanSegmentAdjuster struct {
	Step float64
}

var _ PromoPlanSegmentAdjuster = (*RoundingPromoPlanSegmentAdjuster)(nil)

func (r *RoundingPromoPlanSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPromoPlanSegmentAdjuster) Adjust(item *PromoPlanSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LocalePromoPlanSegmentAdjuster struct {
	Factors map[string]float64
}

var _ PromoPlanSegmentAdjuster = (*LocalePromoPlanSegmentAdjuster)(nil)

func (l *LocalePromoPlanSegmentAdjuster) Describe() string {
	return "by locale"
}

func (l *LocalePromoPlanSegmentAdjuster) Adjust(item *PromoPlanSegment, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredPromoPlanSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PromoPlanSegmentAdjuster = (*TieredPromoPlanSegmentAdjuster)(nil)

func (tppsa *TieredPromoPlanSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tppsa.Bounds))
}

func (tppsa *TieredPromoPlanSegmentAdjuster) Adjust(item *PromoPlanSegment, value float64) float64 {
	for index := range len(tppsa.Bounds) {
		if value <= tppsa.Bounds[index] && index < len(tppsa.Rates) {
			return value * tppsa.Rates[index]
		}
	}
	return value
}

// PromoPlanSegmentEngine runs the promo plan segment steps in order and keeps a trace of each.
type PromoPlanSegmentEngine struct {
	Steps   []PromoPlanSegmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanSegmentEngine) Price(item *PromoPlanSegment) float64 {
	current := item.NetExposure()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PromoPlanSegmentEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanSegmentEngine) EvaluateAll(items []*PromoPlanSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPromoPlanSegmentEngine() *PromoPlanSegmentEngine {
	return &PromoPlanSegmentEngine{
		Steps: []PromoPlanSegmentAdjuster{
			&PercentPromoPlanSegmentAdjuster{Percent: 5.1},
			&RoundingPromoPlanSegmentAdjuster{Step: 5.0},
			&LocalePromoPlanSegmentAdjuster{Factors: map[string]float64{"south": 1.29, "retail": 1.37}},
			&TieredPromoPlanSegmentAdjuster{
				Bounds: []float64{1338.0, 1548.0, 5554.0, 7647.0},
				Rates:  []float64{1.13, 1.06, 0.97, 0.95},
			},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 99337.5,
	}
}

// PromoPlanSegmentView how screens and exports show a promo plan segment.
type PromoPlanSegmentView struct {
	Code           string
	TitleText      string
	AisleText      string
	LocaleText     string
	Ceiling        string
	MarginRateText string
	StoreID        string
	CreatedAt      string
	BatchSize      string
	Score          string
	StatusLabel    string
}

func ToPromoPlanSegmentView(item *PromoPlanSegment) *PromoPlanSegmentView {
	return &PromoPlanSegmentView{
		Code:           item.Code,
		TitleText:      item.Title,
		AisleText:      text.Truncate(item.Aisle, 120),
		LocaleText:     item.Locale,
		Ceiling:        strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StoreID:        item.StoreID,
		CreatedAt:      strconv.Itoa(item.CreatedAt),
		BatchSize:      strconv.Itoa(item.BatchSize),
		Score:          strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanSegmentViews(items []*PromoPlanSegment) []*PromoPlanSegmentView {
	views := []*PromoPlanSegmentView{}
	for _, item := range items {
		views = append(views, ToPromoPlanSegmentView(item))
	}
	return views
}

func SumPromoPlanSegmentView(view *PromoPlanSegmentView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedCeiling + parsedMarginRate + float64(parsedCreatedAt), nil
}

// PromoPlanSegmentService moves promo plan segments through their life cycle and keeps a journal of what it
// did.
type PromoPlanSegmentService struct {
	Store     PromoPlanSegmentStore
	Validator *PromoPlanSegmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PromoPlanSegmentEngine
}

func (p *PromoPlanSegmentService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PromoPlanSegmentService) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan segment %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PromoPlanSegmentStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PromoPlanSegmentService) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan segment %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PromoPlanSegmentStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PromoPlanSegmentService) Quote(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("promo plan segment %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PromoPlanSegmentService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewPromoPlanSegmentService(store PromoPlanSegmentStore, clockValue clock.Clock) *PromoPlanSegmentService {
	return &PromoPlanSegmentService{
		Store:     store,
		Validator: DefaultPromoPlanSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPromoPlanSegmentEngine(),
	}
}

func PromoPlanSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.48
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PromoPlanSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// NormalizePromoPlanSegmentCode puts a promo plan segment code in its canonical PPS- form.
func NormalizePromoPlanSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PPS-") {
		return clean
	}
	return fmt.Sprintf("PPS-%v", strings.ReplaceAll(clean, " ", "-"))
}
