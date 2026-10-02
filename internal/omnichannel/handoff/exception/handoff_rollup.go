package exception

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffRollupStatus where a handoff rollup is in its life cycle.
type HandoffRollupStatus string

const (
	HandoffRollupStatusCreated   HandoffRollupStatus = "created"
	HandoffRollupStatusValidated HandoffRollupStatus = "validated"
	HandoffRollupStatusPublished HandoffRollupStatus = "published"
	HandoffRollupStatusRetired   HandoffRollupStatus = "retired"
)

// HandoffRollup is a handoff rollup. Its code is unique within a tenant.
type HandoffRollup struct {
	Code        string
	Name        string
	ExternalRef string
	EndsAt      int
	ShelfCode   string
	BasketSize  int
	UpdatedAt   int
	StartsAt    int
	Status      HandoffRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffRollup) IsTerminal() bool {
	switch h.Status {
	case HandoffRollupStatusRetired:
		return true
	}
	return false
}

func (h *HandoffRollup) CanMoveTo(next HandoffRollupStatus) bool {
	switch h.Status {
	case HandoffRollupStatusCreated:
		return next == HandoffRollupStatusPublished || next == HandoffRollupStatusRetired
	case HandoffRollupStatusValidated:
		return next == HandoffRollupStatusRetired
	case HandoffRollupStatusPublished:
		switch next {
		case HandoffRollupStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffRollup) MoveTo(next HandoffRollupStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff rollup %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.EndsAt = int(time.Now().Unix())
	return nil
}

func (h *HandoffRollup) Label() string {
	return fmt.Sprintf("%v %v", "handoff rollup", h.Code)
}

func (h *HandoffRollup) NetVolume() float64 {
	return math.Round(float64(h.StartsAt)*float64(h.UpdatedAt)*100) / 100
}

func (h *HandoffRollup) Copy() *HandoffRollup {
	return &HandoffRollup{
		Code:        h.Code,
		Name:        h.Name,
		ExternalRef: h.ExternalRef,
		EndsAt:      h.EndsAt,
		ShelfCode:   h.ShelfCode,
		BasketSize:  h.BasketSize,
		UpdatedAt:   h.UpdatedAt,
		StartsAt:    h.StartsAt,
		Status:      h.Status,
	}
}

func (h *HandoffRollup) GroupKey() string {
	return text.Normalize(h.Name)
}

// NewHandoffRollup starts a handoff rollup in status created.
func NewHandoffRollup(code string, name string) *HandoffRollup {
	return &HandoffRollup{
		Code:        code,
		Name:        name,
		ExternalRef: "",
		EndsAt:      0,
		ShelfCode:   "",
		BasketSize:  0,
		UpdatedAt:   0,
		StartsAt:    0,
		Status:      HandoffRollupStatusCreated,
	}
}

// HandoffRollupRule is a rule a handoff rollup must pass. Check returns its problems, or none.
type HandoffRollupRule interface {
	Check(item *HandoffRollup) []string
}

type HandoffRollupCodePrefixRule struct {
	Prefix string
}

var _ HandoffRollupRule = (*HandoffRollupCodePrefixRule)(nil)

func (h *HandoffRollupCodePrefixRule) Check(item *HandoffRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

type HandoffRollupRequiredNameRule struct {
	Message string
}

var _ HandoffRollupRule = (*HandoffRollupRequiredNameRule)(nil)

func (h *HandoffRollupRequiredNameRule) Check(item *HandoffRollup) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffRollupRequiredCodeRule struct {
	Message string
}

var _ HandoffRollupRule = (*HandoffRollupRequiredCodeRule)(nil)

func (h *HandoffRollupRequiredCodeRule) Check(item *HandoffRollup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoffRollupValidator runs every rule of a handoff rollup.
type HandoffRollupValidator struct {
	Rules []HandoffRollupRule
}

func (h *HandoffRollupValidator) Validate(item *HandoffRollup) []string {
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

func (h *HandoffRollupValidator) RequireValid(item *HandoffRollup) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffRollupValidator) ValidateAll(items []*HandoffRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffRollupValidator() *HandoffRollupValidator {
	return &HandoffRollupValidator{
		Rules: []HandoffRollupRule{
			&HandoffRollupCodePrefixRule{Prefix: "REF"},
			&HandoffRollupRequiredNameRule{Message: "handoff rollup needs a value"},
			&HandoffRollupRequiredCodeRule{Message: "handoff rollup needs this field"},
		},
	}
}

// HandoffRollupStore keeps handoff rollups by code.
type HandoffRollupStore interface {
	Find(code string) (*HandoffRollup, bool)
	Save(item *HandoffRollup)
	Remove(code string) bool
	List() []*HandoffRollup
}

// MemoryHandoffRollupStore keeps records in memory, in the order they were first saved.
type MemoryHandoffRollupStore struct {
	Items map[string]*HandoffRollup
	Order []string
}

var _ HandoffRollupStore = (*MemoryHandoffRollupStore)(nil)

func (m *MemoryHandoffRollupStore) Find(code string) (*HandoffRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffRollupStore) Save(item *HandoffRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffRollupStore) Remove(code string) bool {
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

func (m *MemoryHandoffRollupStore) List() []*HandoffRollup {
	out := []*HandoffRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffRollupStore() HandoffRollupStore {
	return &MemoryHandoffRollupStore{Items: map[string]*HandoffRollup{}, Order: []string{}}
}

// CachedHandoffRollupStore serves reads from a short-lived cache in front of another store.
type CachedHandoffRollupStore struct {
	Inner  HandoffRollupStore
	Cache  *cache.TTLCache[*HandoffRollup]
	Hits   int
	Misses int
}

var _ HandoffRollupStore = (*CachedHandoffRollupStore)(nil)

func (c *CachedHandoffRollupStore) Find(code string) (*HandoffRollup, bool) {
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

func (c *CachedHandoffRollupStore) Save(item *HandoffRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffRollupStore) List() []*HandoffRollup {
	return c.Inner.List()
}

func NewCachedHandoffRollupStore(inner HandoffRollupStore, ttl int, clockValue clock.Clock) HandoffRollupStore {
	return &CachedHandoffRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffRollup](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffRollupQuery selects handoff rollups. Empty fields match all.
type HandoffRollupQuery struct {
	Name        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (h *HandoffRollupQuery) Matches(item *HandoffRollup) bool {
	if h.Name != "" && text.Normalize(item.Name) != text.Normalize(h.Name) {
		return false
	}
	if item.StartsAt < h.MinStartsAt {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffRollupQuery) Apply(items []*HandoffRollup) []*HandoffRollup {
	matched := collections.Filter(items, func(candidate *HandoffRollup) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffRollups(store HandoffRollupStore, query *HandoffRollupQuery) []*HandoffRollup {
	return query.Apply(store.List())
}

// HandoffRollupStep is one step of the handoff rollup calculation.
type HandoffRollupStep interface {
	Describe() string
	Adjust(item *HandoffRollup, value float64) float64
}

type MinimumHandoffRollupAdjuster struct {
	Minimum float64
}

var _ HandoffRollupStep = (*MinimumHandoffRollupAdjuster)(nil)

func (m *MinimumHandoffRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoffRollupAdjuster) Adjust(item *HandoffRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type HandoffRollupBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ HandoffRollupStep = (*HandoffRollupBasketSizeOffsetAdjuster)(nil)

func (h *HandoffRollupBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", h.Weight)
}

func (h *HandoffRollupBasketSizeOffsetAdjuster) Adjust(item *HandoffRollup, value float64) float64 {
	return value + float64(item.BasketSize)*h.Weight
}

type RoundingHandoffRollupAdjuster struct {
	Step float64
}

var _ HandoffRollupStep = (*RoundingHandoffRollupAdjuster)(nil)

func (r *RoundingHandoffRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoffRollupAdjuster) Adjust(item *HandoffRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapHandoffRollupAdjuster struct {
	Cap float64
}

var _ HandoffRollupStep = (*CapHandoffRollupAdjuster)(nil)

func (c *CapHandoffRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoffRollupAdjuster) Adjust(item *HandoffRollup, value float64) float64 {
	return min(value, c.Cap)
}

type PercentHandoffRollupAdjuster struct {
	Percent float64
}

var _ HandoffRollupStep = (*PercentHandoffRollupAdjuster)(nil)

func (p *PercentHandoffRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoffRollupAdjuster) Adjust(item *HandoffRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredHandoffRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffRollupStep = (*TieredHandoffRollupAdjuster)(nil)

func (thra *TieredHandoffRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thra.Bounds))
}

func (thra *TieredHandoffRollupAdjuster) Adjust(item *HandoffRollup, value float64) float64 {
	for index := range len(thra.Bounds) {
		if value <= thra.Bounds[index] && index < len(thra.Rates) {
			return value * thra.Rates[index]
		}
	}
	return value
}

// HandoffRollupEngine runs the handoff rollup steps in order and keeps a trace of each.
type HandoffRollupEngine struct {
	Steps   []HandoffRollupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffRollupEngine) Evaluate(item *HandoffRollup) float64 {
	current := item.NetVolume()
	h.Trace = []string{}
	for _, step := range h.Steps {
		next := step.Adjust(item, current)
		h.Trace = append(h.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, h.Floor, h.Ceiling)
}

func (h *HandoffRollupEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffRollupEngine) EvaluateAll(items []*HandoffRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Evaluate(item)
	}
	return results
}

func DefaultHandoffRollupEngine() *HandoffRollupEngine {
	return &HandoffRollupEngine{
		Steps: []HandoffRollupStep{
			&MinimumHandoffRollupAdjuster{Minimum: 29.8},
			&HandoffRollupBasketSizeOffsetAdjuster{Weight: 1.51},
			&RoundingHandoffRollupAdjuster{Step: 0.25},
			&CapHandoffRollupAdjuster{Cap: 35052.0},
			&PercentHandoffRollupAdjuster{Percent: -23.0},
			&TieredHandoffRollupAdjuster{
				Bounds: []float64{2673.0, 3485.0, 6499.0},
				Rates:  []float64{1.03, 1.1, 1.2},
			},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 74266.2,
	}
}

// ClassifyHandoffRollup names the band a handoff rollup score falls in.
func ClassifyHandoffRollup(score float64) string {
	if score < 36.2 {
		return "minimal"
	}
	if score < 44.6 {
		return "medium"
	}
	if score < 66.5 {
		return "elevated"
	}
	return "high"
}

func MergeHandoffRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
