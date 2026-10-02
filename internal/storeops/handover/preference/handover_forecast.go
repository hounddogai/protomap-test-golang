package preference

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

// HandoverForecastStatus where a handover forecast is in its life cycle.
type HandoverForecastStatus string

const (
	HandoverForecastStatusCreated   HandoverForecastStatus = "created"
	HandoverForecastStatusValidated HandoverForecastStatus = "validated"
	HandoverForecastStatusPublished HandoverForecastStatus = "published"
	HandoverForecastStatusRetired   HandoverForecastStatus = "retired"
)

// HandoverForecast is a handover forecast. Its code is unique within a tenant.
type HandoverForecast struct {
	Code       string
	Label      string
	Attributes map[string]string
	Brand      string
	Retries    int
	Status     HandoverForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverForecast) IsTerminal() bool {
	switch h.Status {
	case HandoverForecastStatusRetired:
		return true
	}
	return false
}

func (h *HandoverForecast) CanMoveTo(next HandoverForecastStatus) bool {
	switch h.Status {
	case HandoverForecastStatusCreated:
		return next == HandoverForecastStatusValidated || next == HandoverForecastStatusPublished
	case HandoverForecastStatusValidated:
		switch next {
		case HandoverForecastStatusRetired:
			return true
		}
		return false
	case HandoverForecastStatusPublished:
		switch next {
		case HandoverForecastStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverForecast) MoveTo(next HandoverForecastStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover forecast %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoverForecast) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", h.Code, h.Label)
}

func (h *HandoverForecast) Attribute(key string, fallback string) string {
	found, ok := h.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (h *HandoverForecast) MeasuredValue() float64 {
	return float64(h.Retries)
}

func (h *HandoverForecast) Copy() *HandoverForecast {
	return &HandoverForecast{
		Code:       h.Code,
		Label:      h.Label,
		Attributes: h.Attributes,
		Brand:      h.Brand,
		Retries:    h.Retries,
		Status:     h.Status,
	}
}

func (h *HandoverForecast) GroupKey() string {
	return text.Normalize(h.Label)
}

// NewHandoverForecast starts a handover forecast in status created.
func NewHandoverForecast(code string, label string) *HandoverForecast {
	return &HandoverForecast{
		Code:       code,
		Label:      label,
		Attributes: map[string]string{},
		Brand:      "",
		Retries:    0,
		Status:     HandoverForecastStatusCreated,
	}
}

// HandoverForecastRule is a rule a handover forecast must pass. Check returns its problems, or none.
type HandoverForecastRule interface {
	Check(item *HandoverForecast) []string
}

type HandoverForecastAllowedLabelRule struct {
	Allowed []string
}

var _ HandoverForecastRule = (*HandoverForecastAllowedLabelRule)(nil)

func (h *HandoverForecastAllowedLabelRule) Check(item *HandoverForecast) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is out of range", item.Label)}
	}
	return []string{}
}

type HandoverForecastLabelLengthRule struct {
	MaxLength int
}

var _ HandoverForecastRule = (*HandoverForecastLabelLengthRule)(nil)

func (h *HandoverForecastLabelLengthRule) Check(item *HandoverForecast) []string {
	size := len(item.Label)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverForecastRequiredLabelRule struct {
	Message string
}

var _ HandoverForecastRule = (*HandoverForecastRequiredLabelRule)(nil)

func (h *HandoverForecastRequiredLabelRule) Check(item *HandoverForecast) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverForecastRequiredBrandRule struct {
	Message string
}

var _ HandoverForecastRule = (*HandoverForecastRequiredBrandRule)(nil)

func (h *HandoverForecastRequiredBrandRule) Check(item *HandoverForecast) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverForecastBrandLengthRule struct {
	MaxLength int
}

var _ HandoverForecastRule = (*HandoverForecastBrandLengthRule)(nil)

func (h *HandoverForecastBrandLengthRule) Check(item *HandoverForecast) []string {
	size := len(item.Brand)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

// HandoverForecastValidator runs every rule of a handover forecast.
type HandoverForecastValidator struct {
	Rules []HandoverForecastRule
}

func (h *HandoverForecastValidator) Validate(item *HandoverForecast) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoverForecastValidator) RequireValid(item *HandoverForecast) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverForecastValidator) ValidateAll(items []*HandoverForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverForecastValidator() *HandoverForecastValidator {
	return &HandoverForecastValidator{
		Rules: []HandoverForecastRule{
			&HandoverForecastAllowedLabelRule{Allowed: []string{}},
			&HandoverForecastLabelLengthRule{MaxLength: 64},
			&HandoverForecastRequiredLabelRule{Message: "handover forecast needs this field"},
			&HandoverForecastRequiredBrandRule{Message: "handover forecast needs a value"},
			&HandoverForecastBrandLengthRule{MaxLength: 86400},
		},
	}
}

// HandoverForecastStore keeps handover forecasts by code.
type HandoverForecastStore interface {
	Find(code string) (*HandoverForecast, bool)
	Save(item *HandoverForecast)
	Remove(code string) bool
	List() []*HandoverForecast
}

// MemoryHandoverForecastStore keeps records in memory, in the order they were first saved.
type MemoryHandoverForecastStore struct {
	Items map[string]*HandoverForecast
	Order []string
}

var _ HandoverForecastStore = (*MemoryHandoverForecastStore)(nil)

func (m *MemoryHandoverForecastStore) Find(code string) (*HandoverForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverForecastStore) Save(item *HandoverForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverForecastStore) Remove(code string) bool {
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

func (m *MemoryHandoverForecastStore) List() []*HandoverForecast {
	out := []*HandoverForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverForecastStore() HandoverForecastStore {
	return &MemoryHandoverForecastStore{Items: map[string]*HandoverForecast{}, Order: []string{}}
}

// CachedHandoverForecastStore serves reads from a short-lived cache in front of another store.
type CachedHandoverForecastStore struct {
	Inner  HandoverForecastStore
	Cache  *cache.TTLCache[*HandoverForecast]
	Hits   int
	Misses int
}

var _ HandoverForecastStore = (*CachedHandoverForecastStore)(nil)

func (c *CachedHandoverForecastStore) Find(code string) (*HandoverForecast, bool) {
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

func (c *CachedHandoverForecastStore) Save(item *HandoverForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverForecastStore) List() []*HandoverForecast {
	return c.Inner.List()
}

func NewCachedHandoverForecastStore(inner HandoverForecastStore, ttl int, clockValue clock.Clock) HandoverForecastStore {
	return &CachedHandoverForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverForecast](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverForecastQuery selects handover forecasts. Empty fields match all.
type HandoverForecastQuery struct {
	Label      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (h *HandoverForecastQuery) Matches(item *HandoverForecast) bool {
	if h.Label != "" && text.Normalize(item.Label) != text.Normalize(h.Label) {
		return false
	}
	if item.Retries < h.MinRetries {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverForecastQuery) Apply(items []*HandoverForecast) []*HandoverForecast {
	matched := collections.Filter(items, func(candidate *HandoverForecast) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverForecasts(store HandoverForecastStore, query *HandoverForecastQuery) []*HandoverForecast {
	return query.Apply(store.List())
}

// HandoverForecastAdjuster is one step of the handover forecast calculation.
type HandoverForecastAdjuster interface {
	Describe() string
	Adjust(item *HandoverForecast, value float64) float64
}

type HandoverForecastRetriesOffsetAdjuster struct {
	Weight float64
}

var _ HandoverForecastAdjuster = (*HandoverForecastRetriesOffsetAdjuster)(nil)

func (h *HandoverForecastRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", h.Weight)
}

func (h *HandoverForecastRetriesOffsetAdjuster) Adjust(item *HandoverForecast, value float64) float64 {
	return value + float64(item.Retries)*h.Weight
}

type TieredHandoverForecastAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoverForecastAdjuster = (*TieredHandoverForecastAdjuster)(nil)

func (thfa *TieredHandoverForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thfa.Bounds))
}

func (thfa *TieredHandoverForecastAdjuster) Adjust(item *HandoverForecast, value float64) float64 {
	for index := range len(thfa.Bounds) {
		if value <= thfa.Bounds[index] && index < len(thfa.Rates) {
			return value * thfa.Rates[index]
		}
	}
	return value
}

type CapHandoverForecastAdjuster struct {
	Cap float64
}

var _ HandoverForecastAdjuster = (*CapHandoverForecastAdjuster)(nil)

func (c *CapHandoverForecastAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoverForecastAdjuster) Adjust(item *HandoverForecast, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumHandoverForecastAdjuster struct {
	Minimum float64
}

var _ HandoverForecastAdjuster = (*MinimumHandoverForecastAdjuster)(nil)

func (m *MinimumHandoverForecastAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoverForecastAdjuster) Adjust(item *HandoverForecast, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingHandoverForecastAdjuster struct {
	Step float64
}

var _ HandoverForecastAdjuster = (*RoundingHandoverForecastAdjuster)(nil)

func (r *RoundingHandoverForecastAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoverForecastAdjuster) Adjust(item *HandoverForecast, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedHandoverForecastAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoverForecastAdjuster = (*FlaggedHandoverForecastAdjuster)(nil)

func (f *FlaggedHandoverForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoverForecastAdjuster) Adjust(item *HandoverForecast, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// HandoverForecastEngine runs the handover forecast steps in order and keeps a trace of each.
type HandoverForecastEngine struct {
	Steps   []HandoverForecastAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverForecastEngine) Evaluate(item *HandoverForecast) float64 {
	current := item.MeasuredValue()
	h.Trace = []string{}
	for _, step := range h.Steps {
		next := step.Adjust(item, current)
		h.Trace = append(h.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, h.Floor, h.Ceiling)
}

func (h *HandoverForecastEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverForecastEngine) EvaluateAll(items []*HandoverForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Evaluate(item)
	}
	return results
}

func DefaultHandoverForecastEngine(flagsValue *flags.Registry) *HandoverForecastEngine {
	return &HandoverForecastEngine{
		Steps: []HandoverForecastAdjuster{
			&HandoverForecastRetriesOffsetAdjuster{Weight: 1.31},
			&TieredHandoverForecastAdjuster{Bounds: []float64{9181.0, 9707.0}, Rates: []float64{1.06, 1.01}},
			&CapHandoverForecastAdjuster{Cap: 31804.0},
			&MinimumHandoverForecastAdjuster{Minimum: 6.8},
			&RoundingHandoverForecastAdjuster{Step: 0.05},
			&FlaggedHandoverForecastAdjuster{Flags: flagsValue, Flag: "handover-forecast-batched", Percent: 8.5},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 78019.6,
	}
}

// HandoverForecastView how screens and exports show a handover forecast.
type HandoverForecastView struct {
	Code        string
	Label       string
	Brand       string
	Retries     string
	StatusLabel string
}

func ToHandoverForecastView(item *HandoverForecast) *HandoverForecastView {
	return &HandoverForecastView{
		Code:        item.Code,
		Label:       item.Label,
		Brand:       item.Brand,
		Retries:     strconv.Itoa(item.Retries),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverForecastViews(items []*HandoverForecast) []*HandoverForecastView {
	views := []*HandoverForecastView{}
	for _, item := range items {
		views = append(views, ToHandoverForecastView(item))
	}
	return views
}

func SumHandoverForecastView(view *HandoverForecastView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedRetries), nil
}

// HandoverForecastCoordinator moves handover forecasts through their life cycle and keeps a journal of what
// it did.
type HandoverForecastCoordinator struct {
	Store     HandoverForecastStore
	Validator *HandoverForecastValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoverForecastEngine
}

func (h *HandoverForecastCoordinator) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoverForecastCoordinator) Start(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover forecast %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoverForecastStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (h *HandoverForecastCoordinator) Complete(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover forecast %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoverForecastStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (h *HandoverForecastCoordinator) Evaluate(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handover forecast %v not found", code)
	}
	result := h.Engine.Evaluate(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoverForecastCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := h.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		h.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewHandoverForecastCoordinator(store HandoverForecastStore, clockValue clock.Clock, flagsValue *flags.Registry) *HandoverForecastCoordinator {
	return &HandoverForecastCoordinator{
		Store:     store,
		Validator: DefaultHandoverForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoverForecastEngine(flagsValue),
	}
}

func HandoverForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.62
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeHandoverForecastCode puts a handover forecast code in its canonical HF- form.
func NormalizeHandoverForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HF-") {
		return clean
	}
	return fmt.Sprintf("HF-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyHandoverForecast names the band a handover forecast score falls in.
func ClassifyHandoverForecast(score float64) string {
	if score < 79.3 {
		return "high"
	}
	if score < 87.3 {
		return "medium"
	}
	return "ok"
}

// ProbeHandoverForecast runs the default retry policy against a probe that succeeds late.
func ProbeHandoverForecast() int {
	policy := retry.DefaultPolicy("handover-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
