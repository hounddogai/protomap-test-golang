package batch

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

// HandoverBaselineStatus where a handover baseline is in its life cycle.
type HandoverBaselineStatus string

const (
	HandoverBaselineStatusCreated   HandoverBaselineStatus = "created"
	HandoverBaselineStatusValidated HandoverBaselineStatus = "validated"
	HandoverBaselineStatusPublished HandoverBaselineStatus = "published"
	HandoverBaselineStatusRetired   HandoverBaselineStatus = "retired"
)

// HandoverBaseline is one handover baseline, with what the planners need to act on it.
type HandoverBaseline struct {
	Code       string
	Name       string
	Minimum    float64
	Score      float64
	Tags       []string
	GraceDays  int
	Capacity   int
	OwnerID    string
	Region     string
	BasketSize int
	ExpiresAt  int
	Status     HandoverBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverBaseline) IsTerminal() bool {
	switch h.Status {
	case HandoverBaselineStatusRetired:
		return true
	}
	return false
}

func (h *HandoverBaseline) CanMoveTo(next HandoverBaselineStatus) bool {
	switch h.Status {
	case HandoverBaselineStatusCreated:
		switch next {
		case HandoverBaselineStatusPublished, HandoverBaselineStatusRetired:
			return true
		}
		return false
	case HandoverBaselineStatusValidated:
		switch next {
		case HandoverBaselineStatusRetired:
			return true
		}
		return false
	case HandoverBaselineStatusPublished:
		switch next {
		case HandoverBaselineStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverBaseline) MoveTo(next HandoverBaselineStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover baseline %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (h *HandoverBaseline) Label() string {
	return fmt.Sprintf("%v: %v", h.Code, h.Name)
}

func (h *HandoverBaseline) HasTag(tag string) bool {
	for _, candidate := range h.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (h *HandoverBaseline) WeightedTotal() float64 {
	return math.Round((float64(h.Capacity)-float64(h.BasketSize))*100) / 100
}

func (h *HandoverBaseline) Copy() *HandoverBaseline {
	return &HandoverBaseline{
		Code:       h.Code,
		Name:       h.Name,
		Minimum:    h.Minimum,
		Score:      h.Score,
		Tags:       h.Tags,
		GraceDays:  h.GraceDays,
		Capacity:   h.Capacity,
		OwnerID:    h.OwnerID,
		Region:     h.Region,
		BasketSize: h.BasketSize,
		ExpiresAt:  h.ExpiresAt,
		Status:     h.Status,
	}
}

func (h *HandoverBaseline) GroupKey() string {
	return text.Normalize(h.Region)
}

// NewHandoverBaseline starts a handover baseline in status created.
func NewHandoverBaseline(code string, name string) *HandoverBaseline {
	return &HandoverBaseline{
		Code:       code,
		Name:       name,
		Minimum:    0.0,
		Score:      0.0,
		Tags:       []string{},
		GraceDays:  0,
		Capacity:   0,
		OwnerID:    "",
		Region:     "",
		BasketSize: 0,
		ExpiresAt:  0,
		Status:     HandoverBaselineStatusCreated,
	}
}

// HandoverBaselineRule is a rule a handover baseline must pass. Check returns its problems, or none.
type HandoverBaselineRule interface {
	Check(item *HandoverBaseline) []string
}

type HandoverBaselineMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ HandoverBaselineRule = (*HandoverBaselineMinimumRangeRule)(nil)

func (h *HandoverBaselineMinimumRangeRule) Check(item *HandoverBaseline) []string {
	value := item.Minimum
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, h.Max))
	}
	return problems
}

type HandoverBaselineGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ HandoverBaselineRule = (*HandoverBaselineGraceDaysRangeRule)(nil)

func (h *HandoverBaselineGraceDaysRangeRule) Check(item *HandoverBaseline) []string {
	value := item.GraceDays
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoverBaselineRequiredCodeRule struct {
	Message string
}

var _ HandoverBaselineRule = (*HandoverBaselineRequiredCodeRule)(nil)

func (h *HandoverBaselineRequiredCodeRule) Check(item *HandoverBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverBaselineRegionLengthRule struct {
	MaxLength int
}

var _ HandoverBaselineRule = (*HandoverBaselineRegionLengthRule)(nil)

func (h *HandoverBaselineRegionLengthRule) Check(item *HandoverBaseline) []string {
	size := len(item.Region)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverBaselineCodeLengthRule struct {
	MaxLength int
}

var _ HandoverBaselineRule = (*HandoverBaselineCodeLengthRule)(nil)

func (h *HandoverBaselineCodeLengthRule) Check(item *HandoverBaseline) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

// HandoverBaselineValidator runs every rule of a handover baseline.
type HandoverBaselineValidator struct {
	Rules []HandoverBaselineRule
}

func (h *HandoverBaselineValidator) Validate(item *HandoverBaseline) []string {
	problems := []string{}
	for _, rule := range h.Rules {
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

func (h *HandoverBaselineValidator) RequireValid(item *HandoverBaseline) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverBaselineValidator) ValidateAll(items []*HandoverBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverBaselineValidator() *HandoverBaselineValidator {
	return &HandoverBaselineValidator{
		Rules: []HandoverBaselineRule{
			&HandoverBaselineMinimumRangeRule{Min: 7.6, Max: 3207.6},
			&HandoverBaselineGraceDaysRangeRule{Min: 1000, Max: 1000},
			&HandoverBaselineRequiredCodeRule{Message: "handover baseline needs an entry"},
			&HandoverBaselineRegionLengthRule{MaxLength: 16},
			&HandoverBaselineCodeLengthRule{MaxLength: 86400},
		},
	}
}

// HandoverBaselineStore keeps handover baselines by code.
type HandoverBaselineStore interface {
	Find(code string) (*HandoverBaseline, bool)
	Save(item *HandoverBaseline)
	Remove(code string) bool
	List() []*HandoverBaseline
}

// MemoryHandoverBaselineStore keeps records in memory, in the order they were first saved.
type MemoryHandoverBaselineStore struct {
	Items map[string]*HandoverBaseline
	Order []string
}

var _ HandoverBaselineStore = (*MemoryHandoverBaselineStore)(nil)

func (m *MemoryHandoverBaselineStore) Find(code string) (*HandoverBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverBaselineStore) Save(item *HandoverBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverBaselineStore) Remove(code string) bool {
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

func (m *MemoryHandoverBaselineStore) List() []*HandoverBaseline {
	out := []*HandoverBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverBaselineStore() HandoverBaselineStore {
	return &MemoryHandoverBaselineStore{Items: map[string]*HandoverBaseline{}, Order: []string{}}
}

// CachedHandoverBaselineStore serves reads from a short-lived cache in front of another store.
type CachedHandoverBaselineStore struct {
	Inner  HandoverBaselineStore
	Cache  *cache.TTLCache[*HandoverBaseline]
	Hits   int
	Misses int
}

var _ HandoverBaselineStore = (*CachedHandoverBaselineStore)(nil)

func (c *CachedHandoverBaselineStore) Find(code string) (*HandoverBaseline, bool) {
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

func (c *CachedHandoverBaselineStore) Save(item *HandoverBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverBaselineStore) List() []*HandoverBaseline {
	return c.Inner.List()
}

func NewCachedHandoverBaselineStore(inner HandoverBaselineStore, ttl int, clockValue clock.Clock) HandoverBaselineStore {
	return &CachedHandoverBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverBaseline](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverBaselineQuery selects handover baselines. Empty fields match all.
type HandoverBaselineQuery struct {
	Region       string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (h *HandoverBaselineQuery) Matches(item *HandoverBaseline) bool {
	if h.Region != "" && text.Normalize(item.Region) != text.Normalize(h.Region) {
		return false
	}
	if item.GraceDays < h.MinGraceDays {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverBaselineQuery) Apply(items []*HandoverBaseline) []*HandoverBaseline {
	matched := collections.Filter(items, func(candidate *HandoverBaseline) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverBaselines(store HandoverBaselineStore, query *HandoverBaselineQuery) []*HandoverBaseline {
	return query.Apply(store.List())
}

// HandoverBaselineAdjuster is one step of the handover baseline calculation.
type HandoverBaselineAdjuster interface {
	Describe() string
	Adjust(item *HandoverBaseline, value float64) float64
}

type HandoverBaselineExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ HandoverBaselineAdjuster = (*HandoverBaselineExpiresAtOffsetAdjuster)(nil)

func (h *HandoverBaselineExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", h.Weight)
}

func (h *HandoverBaselineExpiresAtOffsetAdjuster) Adjust(item *HandoverBaseline, value float64) float64 {
	return value + float64(item.ExpiresAt)*h.Weight
}

type CapHandoverBaselineAdjuster struct {
	Cap float64
}

var _ HandoverBaselineAdjuster = (*CapHandoverBaselineAdjuster)(nil)

func (c *CapHandoverBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoverBaselineAdjuster) Adjust(item *HandoverBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type PercentHandoverBaselineAdjuster struct {
	Percent float64
}

var _ HandoverBaselineAdjuster = (*PercentHandoverBaselineAdjuster)(nil)

func (p *PercentHandoverBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoverBaselineAdjuster) Adjust(item *HandoverBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredHandoverBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoverBaselineAdjuster = (*TieredHandoverBaselineAdjuster)(nil)

func (thba *TieredHandoverBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thba.Bounds))
}

func (thba *TieredHandoverBaselineAdjuster) Adjust(item *HandoverBaseline, value float64) float64 {
	for index := range len(thba.Bounds) {
		if value <= thba.Bounds[index] && index < len(thba.Rates) {
			return value * thba.Rates[index]
		}
	}
	return value
}

// HandoverBaselineEngine runs the handover baseline steps in order and keeps a trace of each.
type HandoverBaselineEngine struct {
	Steps   []HandoverBaselineAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverBaselineEngine) Compute(item *HandoverBaseline) float64 {
	current := item.WeightedTotal()
	h.Trace = []string{}
	for _, step := range h.Steps {
		next := step.Adjust(item, current)
		h.Trace = append(h.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, h.Floor, h.Ceiling)
}

func (h *HandoverBaselineEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverBaselineEngine) EvaluateAll(items []*HandoverBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Compute(item)
	}
	return results
}

func DefaultHandoverBaselineEngine() *HandoverBaselineEngine {
	return &HandoverBaselineEngine{
		Steps: []HandoverBaselineAdjuster{
			&HandoverBaselineExpiresAtOffsetAdjuster{Weight: 0.47},
			&CapHandoverBaselineAdjuster{Cap: 44123.0},
			&PercentHandoverBaselineAdjuster{Percent: 10.2},
			&TieredHandoverBaselineAdjuster{
				Bounds: []float64{5720.0, 6369.0, 7256.0},
				Rates:  []float64{1.0, 0.82, 0.86},
			},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 6433.2,
	}
}

// HandoverBaselineView how screens and exports show a handover baseline.
type HandoverBaselineView struct {
	Code          string
	Name          string
	MinimumText   string
	Score         string
	GraceDays     string
	Capacity      string
	OwnerIDText   string
	Region        string
	BasketSize    string
	ExpiresAtText string
	StatusLabel   string
}

func ToHandoverBaselineView(item *HandoverBaseline) *HandoverBaselineView {
	return &HandoverBaselineView{
		Code:          text.Truncate(item.Code, 64),
		Name:          item.Name,
		MinimumText:   strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		GraceDays:     strconv.Itoa(item.GraceDays),
		Capacity:      strconv.Itoa(item.Capacity),
		OwnerIDText:   item.OwnerID,
		Region:        item.Region,
		BasketSize:    strconv.Itoa(item.BasketSize),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverBaselineViews(items []*HandoverBaseline) []*HandoverBaselineView {
	views := []*HandoverBaselineView{}
	for _, item := range items {
		views = append(views, ToHandoverBaselineView(item))
	}
	return views
}

func SumHandoverBaselineView(view *HandoverBaselineView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return parsedMinimum + parsedScore + float64(parsedGraceDays), nil
}

// HandoverBaselineCoordinator moves handover baselines through their life cycle and keeps a journal of what
// it did.
type HandoverBaselineCoordinator struct {
	Store     HandoverBaselineStore
	Validator *HandoverBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoverBaselineEngine
}

func (h *HandoverBaselineCoordinator) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoverBaselineCoordinator) Open(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover baseline %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoverBaselineStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (h *HandoverBaselineCoordinator) Settle(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover baseline %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoverBaselineStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (h *HandoverBaselineCoordinator) Estimate(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handover baseline %v not found", code)
	}
	result := h.Engine.Compute(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoverBaselineCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewHandoverBaselineCoordinator(store HandoverBaselineStore, clockValue clock.Clock) *HandoverBaselineCoordinator {
	return &HandoverBaselineCoordinator{
		Store:     store,
		Validator: DefaultHandoverBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoverBaselineEngine(),
	}
}

func HandoverBaselineWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.75
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeHandoverBaselineCode puts a handover baseline code in its canonical HB- form.
func NormalizeHandoverBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HB-") {
		return clean
	}
	return fmt.Sprintf("HB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func HandoverBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

func HandoverBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
