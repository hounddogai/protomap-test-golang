package checkpoint

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AppointmentEstimateStatus where a appointment estimate is in its life cycle.
type AppointmentEstimateStatus string

const (
	AppointmentEstimateStatusOpen     AppointmentEstimateStatus = "open"
	AppointmentEstimateStatusInReview AppointmentEstimateStatus = "in_review"
	AppointmentEstimateStatusResolved AppointmentEstimateStatus = "resolved"
	AppointmentEstimateStatusReopened AppointmentEstimateStatus = "reopened"
	AppointmentEstimateStatusArchived AppointmentEstimateStatus = "archived"
)

// AppointmentEstimate is one appointment estimate, with what the planners need to act on it.
type AppointmentEstimate struct {
	Code         string
	Title        string
	Priority     int
	DiscountRate float64
	PackSize     int
	Attributes   map[string]string
	Retries      int
	PromoCode    string
	Source       string
	Tags         []string
	ReorderPoint int
	Status       AppointmentEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentEstimate) IsTerminal() bool {
	switch a.Status {
	case AppointmentEstimateStatusArchived:
		return true
	}
	return false
}

func (a *AppointmentEstimate) CanMoveTo(next AppointmentEstimateStatus) bool {
	switch a.Status {
	case AppointmentEstimateStatusOpen:
		switch next {
		case AppointmentEstimateStatusResolved:
			return true
		}
		return false
	case AppointmentEstimateStatusInReview:
		return next == AppointmentEstimateStatusReopened || next == AppointmentEstimateStatusArchived
	case AppointmentEstimateStatusResolved:
		switch next {
		case AppointmentEstimateStatusReopened, AppointmentEstimateStatusArchived:
			return true
		}
		return false
	case AppointmentEstimateStatusReopened:
		return next == AppointmentEstimateStatusArchived
	}
	return false
}

func (a *AppointmentEstimate) MoveTo(next AppointmentEstimateStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment estimate %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AppointmentEstimate) Label() string {
	return fmt.Sprintf("%v %v", "appointment estimate", a.Code)
}

func (a *AppointmentEstimate) HasTag(tag string) bool {
	for _, candidate := range a.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (a *AppointmentEstimate) Attribute(key string, fallback string) string {
	found, ok := a.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (a *AppointmentEstimate) WeightedVolume() float64 {
	return math.Round((a.DiscountRate-float64(a.PackSize))*100) / 100
}

func (a *AppointmentEstimate) Copy() *AppointmentEstimate {
	return &AppointmentEstimate{
		Code:         a.Code,
		Title:        a.Title,
		Priority:     a.Priority,
		DiscountRate: a.DiscountRate,
		PackSize:     a.PackSize,
		Attributes:   a.Attributes,
		Retries:      a.Retries,
		PromoCode:    a.PromoCode,
		Source:       a.Source,
		Tags:         a.Tags,
		ReorderPoint: a.ReorderPoint,
		Status:       a.Status,
	}
}

func (a *AppointmentEstimate) GroupKey() string {
	return text.Normalize(a.Source)
}

// NewAppointmentEstimate starts a appointment estimate in status open.
func NewAppointmentEstimate(code string, title string) *AppointmentEstimate {
	return &AppointmentEstimate{
		Code:         code,
		Title:        title,
		Priority:     0,
		DiscountRate: 0.0,
		PackSize:     0,
		Attributes:   map[string]string{},
		Retries:      0,
		PromoCode:    "",
		Source:       "",
		Tags:         []string{},
		ReorderPoint: 0,
		Status:       AppointmentEstimateStatusOpen,
	}
}

// AppointmentEstimateRule is a rule a appointment estimate must pass. Check returns its problems, or none.
type AppointmentEstimateRule interface {
	Check(item *AppointmentEstimate) []string
}

type AppointmentEstimateRequiredCodeRule struct {
	Message string
}

var _ AppointmentEstimateRule = (*AppointmentEstimateRequiredCodeRule)(nil)

func (a *AppointmentEstimateRequiredCodeRule) Check(item *AppointmentEstimate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentEstimateRequiredTitleRule struct {
	Message string
}

var _ AppointmentEstimateRule = (*AppointmentEstimateRequiredTitleRule)(nil)

func (a *AppointmentEstimateRequiredTitleRule) Check(item *AppointmentEstimate) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentEstimateRequiredPromoCodeRule struct {
	Message string
}

var _ AppointmentEstimateRule = (*AppointmentEstimateRequiredPromoCodeRule)(nil)

func (a *AppointmentEstimateRequiredPromoCodeRule) Check(item *AppointmentEstimate) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AppointmentEstimateValidator runs every rule of a appointment estimate.
type AppointmentEstimateValidator struct {
	Rules []AppointmentEstimateRule
}

func (a *AppointmentEstimateValidator) Validate(item *AppointmentEstimate) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AppointmentEstimateValidator) RequireValid(item *AppointmentEstimate) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentEstimateValidator) ValidateAll(items []*AppointmentEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentEstimateValidator() *AppointmentEstimateValidator {
	return &AppointmentEstimateValidator{
		Rules: []AppointmentEstimateRule{
			&AppointmentEstimateRequiredCodeRule{Message: "appointment estimate needs a value"},
			&AppointmentEstimateRequiredTitleRule{Message: "appointment estimate needs this field"},
			&AppointmentEstimateRequiredPromoCodeRule{Message: "appointment estimate needs this field"},
		},
	}
}

// AppointmentEstimateStore keeps appointment estimates by code.
type AppointmentEstimateStore interface {
	Find(code string) (*AppointmentEstimate, bool)
	Save(item *AppointmentEstimate)
	Remove(code string) bool
	List() []*AppointmentEstimate
}

// MemoryAppointmentEstimateStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentEstimateStore struct {
	Items map[string]*AppointmentEstimate
	Order []string
}

var _ AppointmentEstimateStore = (*MemoryAppointmentEstimateStore)(nil)

func (m *MemoryAppointmentEstimateStore) Find(code string) (*AppointmentEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentEstimateStore) Save(item *AppointmentEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentEstimateStore) Remove(code string) bool {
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

func (m *MemoryAppointmentEstimateStore) List() []*AppointmentEstimate {
	out := []*AppointmentEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentEstimateStore() AppointmentEstimateStore {
	return &MemoryAppointmentEstimateStore{Items: map[string]*AppointmentEstimate{}, Order: []string{}}
}

// CachedAppointmentEstimateStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentEstimateStore struct {
	Inner  AppointmentEstimateStore
	Cache  *cache.TTLCache[*AppointmentEstimate]
	Hits   int
	Misses int
}

var _ AppointmentEstimateStore = (*CachedAppointmentEstimateStore)(nil)

func (c *CachedAppointmentEstimateStore) Find(code string) (*AppointmentEstimate, bool) {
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

func (c *CachedAppointmentEstimateStore) Save(item *AppointmentEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentEstimateStore) List() []*AppointmentEstimate {
	return c.Inner.List()
}

func NewCachedAppointmentEstimateStore(inner AppointmentEstimateStore, ttl int, clockValue clock.Clock) AppointmentEstimateStore {
	return &CachedAppointmentEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentEstimate](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentEstimateQuery selects appointment estimates. Empty fields match all.
type AppointmentEstimateQuery struct {
	Source      string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (a *AppointmentEstimateQuery) Matches(item *AppointmentEstimate) bool {
	if a.Source != "" && text.Normalize(item.Source) != text.Normalize(a.Source) {
		return false
	}
	if item.PackSize < a.MinPackSize {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentEstimateQuery) Apply(items []*AppointmentEstimate) []*AppointmentEstimate {
	matched := collections.Filter(items, func(candidate *AppointmentEstimate) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentEstimates(store AppointmentEstimateStore, query *AppointmentEstimateQuery) []*AppointmentEstimate {
	return query.Apply(store.List())
}

// AppointmentEstimateFactor is one step of the appointment estimate calculation.
type AppointmentEstimateFactor interface {
	Describe() string
	Adjust(item *AppointmentEstimate, value float64) float64
}

type TieredAppointmentEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AppointmentEstimateFactor = (*TieredAppointmentEstimateAdjuster)(nil)

func (taea *TieredAppointmentEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(taea.Bounds))
}

func (taea *TieredAppointmentEstimateAdjuster) Adjust(item *AppointmentEstimate, value float64) float64 {
	for index := range len(taea.Bounds) {
		if value <= taea.Bounds[index] && index < len(taea.Rates) {
			return value * taea.Rates[index]
		}
	}
	return value
}

type CapAppointmentEstimateAdjuster struct {
	Cap float64
}

var _ AppointmentEstimateFactor = (*CapAppointmentEstimateAdjuster)(nil)

func (c *CapAppointmentEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAppointmentEstimateAdjuster) Adjust(item *AppointmentEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type AppointmentEstimatePackSizeOffsetAdjuster struct {
	Weight float64
}

var _ AppointmentEstimateFactor = (*AppointmentEstimatePackSizeOffsetAdjuster)(nil)

func (a *AppointmentEstimatePackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", a.Weight)
}

func (a *AppointmentEstimatePackSizeOffsetAdjuster) Adjust(item *AppointmentEstimate, value float64) float64 {
	return value + float64(item.PackSize)*a.Weight
}

type SourceAppointmentEstimateAdjuster struct {
	Factors map[string]float64
}

var _ AppointmentEstimateFactor = (*SourceAppointmentEstimateAdjuster)(nil)

func (s *SourceAppointmentEstimateAdjuster) Describe() string {
	return "by source"
}

func (s *SourceAppointmentEstimateAdjuster) Adjust(item *AppointmentEstimate, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AppointmentEstimateEngine runs the appointment estimate steps in order and keeps a trace of each.
type AppointmentEstimateEngine struct {
	Steps   []AppointmentEstimateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentEstimateEngine) Evaluate(item *AppointmentEstimate) float64 {
	current := item.WeightedVolume()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AppointmentEstimateEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentEstimateEngine) EvaluateAll(items []*AppointmentEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAppointmentEstimateEngine() *AppointmentEstimateEngine {
	return &AppointmentEstimateEngine{
		Steps: []AppointmentEstimateFactor{
			&TieredAppointmentEstimateAdjuster{Bounds: []float64{3872.0, 8629.0}, Rates: []float64{0.9, 1.12}},
			&CapAppointmentEstimateAdjuster{Cap: 10753.0},
			&AppointmentEstimatePackSizeOffsetAdjuster{Weight: 1.62},
			&SourceAppointmentEstimateAdjuster{Factors: map[string]float64{"north": 0.79}},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 81253.1,
	}
}

// AppointmentEstimateView how screens and exports show a appointment estimate.
type AppointmentEstimateView struct {
	CodeText     string
	Title        string
	PriorityText string
	DiscountRate string
	PackSizeText string
	Retries      string
	PromoCode    string
	Source       string
	ReorderPoint string
	StatusLabel  string
}

func ToAppointmentEstimateView(item *AppointmentEstimate) *AppointmentEstimateView {
	return &AppointmentEstimateView{
		CodeText:     item.Code,
		Title:        text.Truncate(item.Title, 64),
		PriorityText: strconv.Itoa(item.Priority),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		PackSizeText: strconv.Itoa(item.PackSize),
		Retries:      strconv.Itoa(item.Retries),
		PromoCode:    text.Truncate(item.PromoCode, 64),
		Source:       item.Source,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentEstimateViews(items []*AppointmentEstimate) []*AppointmentEstimateView {
	views := []*AppointmentEstimateView{}
	for _, item := range items {
		views = append(views, ToAppointmentEstimateView(item))
	}
	return views
}

func SumAppointmentEstimateView(view *AppointmentEstimateView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedPriority) + parsedDiscountRate + float64(parsedPackSize), nil
}

// AppointmentEstimateService moves appointment estimates through their life cycle and keeps a journal of what
// it did.
type AppointmentEstimateService struct {
	Store     AppointmentEstimateStore
	Validator *AppointmentEstimateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AppointmentEstimateEngine
}

func (a *AppointmentEstimateService) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AppointmentEstimateService) Advance(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment estimate %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AppointmentEstimateStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (a *AppointmentEstimateService) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment estimate %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AppointmentEstimateStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (a *AppointmentEstimateService) Estimate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("appointment estimate %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AppointmentEstimateService) Scan(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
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

func NewAppointmentEstimateService(store AppointmentEstimateStore, clockValue clock.Clock) *AppointmentEstimateService {
	return &AppointmentEstimateService{
		Store:     store,
		Validator: DefaultAppointmentEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAppointmentEstimateEngine(),
	}
}

// AppointmentEstimateBudgetFit counts how many amounts fit in a budget of 92357.0, in order.
func AppointmentEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 92357.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyAppointmentEstimate names the band a appointment estimate score falls in.
func ClassifyAppointmentEstimate(score float64) string {
	if score < 39.5 {
		return "high"
	}
	if score < 61.0 {
		return "ok"
	}
	return "critical"
}

// NormalizeAppointmentEstimateCode puts a appointment estimate code in its canonical AE- form.
func NormalizeAppointmentEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AE-") {
		return clean
	}
	return fmt.Sprintf("AE-%v", strings.ReplaceAll(clean, " ", "-"))
}
