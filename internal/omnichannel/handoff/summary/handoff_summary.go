// Package summary holds the handoff summary records of omnichannel's handoff work, and the rules, stores, and
// calculations around them.
package summary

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

// HandoffSummaryStatus where a handoff summary is in its life cycle.
type HandoffSummaryStatus string

const (
	HandoffSummaryStatusRequested HandoffSummaryStatus = "requested"
	HandoffSummaryStatusGranted   HandoffSummaryStatus = "granted"
	HandoffSummaryStatusRevoked   HandoffSummaryStatus = "revoked"
	HandoffSummaryStatusExpired   HandoffSummaryStatus = "expired"
)

// HandoffSummary is a handoff summary as the handoff team keeps it.
type HandoffSummary struct {
	Code        string
	Label       string
	Pinned      bool
	Description string
	Revision    int
	Rate        float64
	StartsAt    int
	ShelfCode   string
	Attributes  map[string]string
	Status      HandoffSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffSummary) IsTerminal() bool {
	switch h.Status {
	case HandoffSummaryStatusExpired:
		return true
	}
	return false
}

func (h *HandoffSummary) CanMoveTo(next HandoffSummaryStatus) bool {
	switch h.Status {
	case HandoffSummaryStatusRequested:
		return next == HandoffSummaryStatusExpired
	case HandoffSummaryStatusGranted:
		return next == HandoffSummaryStatusRevoked || next == HandoffSummaryStatusExpired
	case HandoffSummaryStatusRevoked:
		return next == HandoffSummaryStatusExpired
	}
	return false
}

func (h *HandoffSummary) MoveTo(next HandoffSummaryStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff summary %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.StartsAt = int(time.Now().Unix())
	h.Revision += 1
	return nil
}

func (h *HandoffSummary) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "handoff summary", h.Code)
}

func (h *HandoffSummary) Attribute(key string, fallback string) string {
	found, ok := h.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (h *HandoffSummary) WeightedVolume() float64 {
	return math.Round(float64(h.StartsAt)*h.Rate*100) / 100
}

func (h *HandoffSummary) Copy() *HandoffSummary {
	return &HandoffSummary{
		Code:        h.Code,
		Label:       h.Label,
		Pinned:      h.Pinned,
		Description: h.Description,
		Revision:    h.Revision,
		Rate:        h.Rate,
		StartsAt:    h.StartsAt,
		ShelfCode:   h.ShelfCode,
		Attributes:  h.Attributes,
		Status:      h.Status,
	}
}

func (h *HandoffSummary) GroupKey() string {
	return text.Normalize(h.Label)
}

// NewHandoffSummary starts a handoff summary in status requested.
func NewHandoffSummary(code string, label string) *HandoffSummary {
	return &HandoffSummary{
		Code:        code,
		Label:       label,
		Pinned:      false,
		Description: "",
		Revision:    0,
		Rate:        0.0,
		StartsAt:    0,
		ShelfCode:   "",
		Attributes:  map[string]string{},
		Status:      HandoffSummaryStatusRequested,
	}
}

// HandoffSummaryRule is a rule a handoff summary must pass. Check returns its problems, or none.
type HandoffSummaryRule interface {
	Check(item *HandoffSummary) []string
}

type HandoffSummaryRequiredLabelRule struct {
	Message string
}

var _ HandoffSummaryRule = (*HandoffSummaryRequiredLabelRule)(nil)

func (h *HandoffSummaryRequiredLabelRule) Check(item *HandoffSummary) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffSummaryRequiredShelfCodeRule struct {
	Message string
}

var _ HandoffSummaryRule = (*HandoffSummaryRequiredShelfCodeRule)(nil)

func (h *HandoffSummaryRequiredShelfCodeRule) Check(item *HandoffSummary) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffSummaryRequiredDescriptionRule struct {
	Message string
}

var _ HandoffSummaryRule = (*HandoffSummaryRequiredDescriptionRule)(nil)

func (h *HandoffSummaryRequiredDescriptionRule) Check(item *HandoffSummary) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoffSummaryValidator runs every rule of a handoff summary.
type HandoffSummaryValidator struct {
	Rules []HandoffSummaryRule
}

func (h *HandoffSummaryValidator) Validate(item *HandoffSummary) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffSummaryValidator) RequireValid(item *HandoffSummary) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffSummaryValidator) ValidateAll(items []*HandoffSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffSummaryValidator() *HandoffSummaryValidator {
	return &HandoffSummaryValidator{
		Rules: []HandoffSummaryRule{
			&HandoffSummaryRequiredLabelRule{Message: "handoff summary needs a value"},
			&HandoffSummaryRequiredShelfCodeRule{Message: "handoff summary needs a value"},
			&HandoffSummaryRequiredDescriptionRule{Message: "handoff summary needs this field"},
		},
	}
}

// HandoffSummaryStore keeps handoff summaries by code.
type HandoffSummaryStore interface {
	Find(code string) (*HandoffSummary, bool)
	Save(item *HandoffSummary)
	Remove(code string) bool
	List() []*HandoffSummary
}

// MemoryHandoffSummaryStore keeps records in memory, in the order they were first saved.
type MemoryHandoffSummaryStore struct {
	Items map[string]*HandoffSummary
	Order []string
}

var _ HandoffSummaryStore = (*MemoryHandoffSummaryStore)(nil)

func (m *MemoryHandoffSummaryStore) Find(code string) (*HandoffSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffSummaryStore) Save(item *HandoffSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffSummaryStore) Remove(code string) bool {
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

func (m *MemoryHandoffSummaryStore) List() []*HandoffSummary {
	out := []*HandoffSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffSummaryStore() HandoffSummaryStore {
	return &MemoryHandoffSummaryStore{Items: map[string]*HandoffSummary{}, Order: []string{}}
}

// CachedHandoffSummaryStore serves reads from a short-lived cache in front of another store.
type CachedHandoffSummaryStore struct {
	Inner  HandoffSummaryStore
	Cache  *cache.TTLCache[*HandoffSummary]
	Hits   int
	Misses int
}

var _ HandoffSummaryStore = (*CachedHandoffSummaryStore)(nil)

func (c *CachedHandoffSummaryStore) Find(code string) (*HandoffSummary, bool) {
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

func (c *CachedHandoffSummaryStore) Save(item *HandoffSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffSummaryStore) List() []*HandoffSummary {
	return c.Inner.List()
}

func NewCachedHandoffSummaryStore(inner HandoffSummaryStore, ttl int, clockValue clock.Clock) HandoffSummaryStore {
	return &CachedHandoffSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffSummary](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffSummaryQuery selects handoff summaries. Empty fields match all.
type HandoffSummaryQuery struct {
	Label    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (h *HandoffSummaryQuery) Matches(item *HandoffSummary) bool {
	if h.Label != "" && text.Normalize(item.Label) != text.Normalize(h.Label) {
		return false
	}
	if item.Rate < h.MinRate {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffSummaryQuery) Apply(items []*HandoffSummary) []*HandoffSummary {
	matched := collections.Filter(items, func(candidate *HandoffSummary) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffSummaries(store HandoffSummaryStore, query *HandoffSummaryQuery) []*HandoffSummary {
	return query.Apply(store.List())
}

// HandoffSummaryAdjuster is one step of the handoff summary calculation.
type HandoffSummaryAdjuster interface {
	Describe() string
	Adjust(item *HandoffSummary, value float64) float64
}

type MinimumHandoffSummaryAdjuster struct {
	Minimum float64
}

var _ HandoffSummaryAdjuster = (*MinimumHandoffSummaryAdjuster)(nil)

func (m *MinimumHandoffSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoffSummaryAdjuster) Adjust(item *HandoffSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingHandoffSummaryAdjuster struct {
	Step float64
}

var _ HandoffSummaryAdjuster = (*RoundingHandoffSummaryAdjuster)(nil)

func (r *RoundingHandoffSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoffSummaryAdjuster) Adjust(item *HandoffSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredHandoffSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffSummaryAdjuster = (*TieredHandoffSummaryAdjuster)(nil)

func (thsa *TieredHandoffSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thsa.Bounds))
}

func (thsa *TieredHandoffSummaryAdjuster) Adjust(item *HandoffSummary, value float64) float64 {
	for index := range len(thsa.Bounds) {
		if value <= thsa.Bounds[index] && index < len(thsa.Rates) {
			return value * thsa.Rates[index]
		}
	}
	return value
}

type PercentHandoffSummaryAdjuster struct {
	Percent float64
}

var _ HandoffSummaryAdjuster = (*PercentHandoffSummaryAdjuster)(nil)

func (p *PercentHandoffSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoffSummaryAdjuster) Adjust(item *HandoffSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type HandoffSummaryStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ HandoffSummaryAdjuster = (*HandoffSummaryStartsAtOffsetAdjuster)(nil)

func (h *HandoffSummaryStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", h.Weight)
}

func (h *HandoffSummaryStartsAtOffsetAdjuster) Adjust(item *HandoffSummary, value float64) float64 {
	return value + float64(item.StartsAt)*h.Weight
}

// HandoffSummaryEngine runs the handoff summary steps in order and keeps a trace of each.
type HandoffSummaryEngine struct {
	Steps   []HandoffSummaryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffSummaryEngine) Price(item *HandoffSummary) float64 {
	current := item.WeightedVolume()
	h.Trace = []string{}
	for index := range len(h.Steps) {
		step := h.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			h.Trace = append(h.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < h.Floor {
		return h.Floor
	}
	if current > h.Ceiling {
		return h.Ceiling
	}
	return current
}

func (h *HandoffSummaryEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffSummaryEngine) EvaluateAll(items []*HandoffSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Price(item)
	}
	return results
}

func DefaultHandoffSummaryEngine() *HandoffSummaryEngine {
	return &HandoffSummaryEngine{
		Steps: []HandoffSummaryAdjuster{
			&MinimumHandoffSummaryAdjuster{Minimum: 30.8},
			&RoundingHandoffSummaryAdjuster{Step: 5.0},
			&TieredHandoffSummaryAdjuster{Bounds: []float64{6243.0, 6276.0}, Rates: []float64{0.89, 1.11}},
			&PercentHandoffSummaryAdjuster{Percent: 23.4},
			&HandoffSummaryStartsAtOffsetAdjuster{Weight: 0.93},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 80562.9,
	}
}

// HandoffSummaryView how screens and exports show a handoff summary.
type HandoffSummaryView struct {
	Code            string
	Label           string
	Pinned          string
	DescriptionText string
	Revision        string
	Rate            string
	StartsAtText    string
	ShelfCode       string
	StatusLabel     string
}

func ToHandoffSummaryView(item *HandoffSummary) *HandoffSummaryView {
	return &HandoffSummaryView{
		Code:            text.Truncate(item.Code, 120),
		Label:           text.Truncate(item.Label, 64),
		Pinned:          fmt.Sprintf("%v", item.Pinned),
		DescriptionText: item.Description,
		Revision:        strconv.Itoa(item.Revision),
		Rate:            strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StartsAtText:    strconv.Itoa(item.StartsAt),
		ShelfCode:       item.ShelfCode,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffSummaryViews(items []*HandoffSummary) []*HandoffSummaryView {
	views := []*HandoffSummaryView{}
	for _, item := range items {
		views = append(views, ToHandoffSummaryView(item))
	}
	return views
}

func SumHandoffSummaryView(view *HandoffSummaryView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedRevision) + parsedRate + float64(parsedStartsAt), nil
}

// HandoffSummaryDesk moves handoff summaries through their life cycle and keeps a journal of what it did.
type HandoffSummaryDesk struct {
	Store     HandoffSummaryStore
	Validator *HandoffSummaryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoffSummaryEngine
}

func (h *HandoffSummaryDesk) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoffSummaryDesk) Advance(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff summary %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoffSummaryStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (h *HandoffSummaryDesk) Retire(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff summary %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoffSummaryStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (h *HandoffSummaryDesk) Quote(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handoff summary %v not found", code)
	}
	result := h.Engine.Price(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoffSummaryDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewHandoffSummaryDesk(store HandoffSummaryStore, clockValue clock.Clock) *HandoffSummaryDesk {
	return &HandoffSummaryDesk{
		Store:     store,
		Validator: DefaultHandoffSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoffSummaryEngine(),
	}
}

func HandoffSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyHandoffSummary names the band a handoff summary score falls in.
func ClassifyHandoffSummary(score float64) string {
	if score < 26.1 {
		return "high"
	}
	if score < 49.1 {
		return "low"
	}
	if score < 84.6 {
		return "medium"
	}
	return "minimal"
}
