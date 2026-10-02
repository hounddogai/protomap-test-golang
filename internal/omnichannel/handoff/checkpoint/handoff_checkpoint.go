// Package checkpoint holds the handoff checkpoint records of omnichannel's handoff work, and the rules,
// stores, and calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffCheckpointStatus where a handoff checkpoint is in its life cycle.
type HandoffCheckpointStatus string

const (
	HandoffCheckpointStatusOpen     HandoffCheckpointStatus = "open"
	HandoffCheckpointStatusInReview HandoffCheckpointStatus = "in_review"
	HandoffCheckpointStatusResolved HandoffCheckpointStatus = "resolved"
	HandoffCheckpointStatusReopened HandoffCheckpointStatus = "reopened"
	HandoffCheckpointStatusArchived HandoffCheckpointStatus = "archived"
)

// HandoffCheckpoint is one handoff checkpoint, with what the planners need to act on it.
type HandoffCheckpoint struct {
	Code      string
	Title     string
	BatchSize int
	Source    string
	Notes     string
	SKU       string
	Unit      string
	Reviewer  string
	Status    HandoffCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffCheckpoint) IsTerminal() bool {
	switch h.Status {
	case HandoffCheckpointStatusArchived:
		return true
	}
	return false
}

func (h *HandoffCheckpoint) CanMoveTo(next HandoffCheckpointStatus) bool {
	switch h.Status {
	case HandoffCheckpointStatusOpen:
		return next == HandoffCheckpointStatusReopened || next == HandoffCheckpointStatusArchived
	case HandoffCheckpointStatusInReview:
		switch next {
		case HandoffCheckpointStatusReopened:
			return true
		}
		return false
	case HandoffCheckpointStatusResolved:
		switch next {
		case HandoffCheckpointStatusReopened:
			return true
		}
		return false
	case HandoffCheckpointStatusReopened:
		switch next {
		case HandoffCheckpointStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffCheckpoint) MoveTo(next HandoffCheckpointStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff checkpoint %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoffCheckpoint) Label() string {
	return fmt.Sprintf("%v (%v)", h.Code, h.Title)
}

func (h *HandoffCheckpoint) MeasuredValue() float64 {
	return float64(h.BatchSize)
}

func (h *HandoffCheckpoint) Copy() *HandoffCheckpoint {
	return &HandoffCheckpoint{
		Code:      h.Code,
		Title:     h.Title,
		BatchSize: h.BatchSize,
		Source:    h.Source,
		Notes:     h.Notes,
		SKU:       h.SKU,
		Unit:      h.Unit,
		Reviewer:  h.Reviewer,
		Status:    h.Status,
	}
}

func (h *HandoffCheckpoint) GroupKey() string {
	return text.Normalize(h.Source)
}

// NewHandoffCheckpoint starts a handoff checkpoint in status open.
func NewHandoffCheckpoint(code string, title string) *HandoffCheckpoint {
	return &HandoffCheckpoint{
		Code:      code,
		Title:     title,
		BatchSize: 0,
		Source:    "",
		Notes:     "",
		SKU:       "",
		Unit:      "",
		Reviewer:  "",
		Status:    HandoffCheckpointStatusOpen,
	}
}

// HandoffCheckpointRule is a rule a handoff checkpoint must pass. Check returns its problems, or none.
type HandoffCheckpointRule interface {
	Check(item *HandoffCheckpoint) []string
}

type HandoffCheckpointBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ HandoffCheckpointRule = (*HandoffCheckpointBatchSizeRangeRule)(nil)

func (h *HandoffCheckpointBatchSizeRangeRule) Check(item *HandoffCheckpoint) []string {
	value := item.BatchSize
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoffCheckpointRequiredSourceRule struct {
	Message string
}

var _ HandoffCheckpointRule = (*HandoffCheckpointRequiredSourceRule)(nil)

func (h *HandoffCheckpointRequiredSourceRule) Check(item *HandoffCheckpoint) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ HandoffCheckpointRule = (*HandoffCheckpointCodeLengthRule)(nil)

func (h *HandoffCheckpointCodeLengthRule) Check(item *HandoffCheckpoint) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffCheckpointCodePrefixRule struct {
	Prefix string
}

var _ HandoffCheckpointRule = (*HandoffCheckpointCodePrefixRule)(nil)

func (h *HandoffCheckpointCodePrefixRule) Check(item *HandoffCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

// HandoffCheckpointValidator runs every rule of a handoff checkpoint.
type HandoffCheckpointValidator struct {
	Rules []HandoffCheckpointRule
}

func (h *HandoffCheckpointValidator) Validate(item *HandoffCheckpoint) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffCheckpointValidator) RequireValid(item *HandoffCheckpoint) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffCheckpointValidator) ValidateAll(items []*HandoffCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffCheckpointValidator() *HandoffCheckpointValidator {
	return &HandoffCheckpointValidator{
		Rules: []HandoffCheckpointRule{
			&HandoffCheckpointBatchSizeRangeRule{Min: 16, Max: 120},
			&HandoffCheckpointRequiredSourceRule{Message: "handoff checkpoint needs an entry"},
			&HandoffCheckpointCodeLengthRule{MaxLength: 80},
			&HandoffCheckpointCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// HandoffCheckpointStore keeps handoff checkpoints by code.
type HandoffCheckpointStore interface {
	Find(code string) (*HandoffCheckpoint, bool)
	Save(item *HandoffCheckpoint)
	Remove(code string) bool
	List() []*HandoffCheckpoint
}

// MemoryHandoffCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryHandoffCheckpointStore struct {
	Items map[string]*HandoffCheckpoint
	Order []string
}

var _ HandoffCheckpointStore = (*MemoryHandoffCheckpointStore)(nil)

func (m *MemoryHandoffCheckpointStore) Find(code string) (*HandoffCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffCheckpointStore) Save(item *HandoffCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffCheckpointStore) Remove(code string) bool {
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

func (m *MemoryHandoffCheckpointStore) List() []*HandoffCheckpoint {
	out := []*HandoffCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffCheckpointStore() HandoffCheckpointStore {
	return &MemoryHandoffCheckpointStore{Items: map[string]*HandoffCheckpoint{}, Order: []string{}}
}

// CachedHandoffCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedHandoffCheckpointStore struct {
	Inner  HandoffCheckpointStore
	Cache  *cache.TTLCache[*HandoffCheckpoint]
	Hits   int
	Misses int
}

var _ HandoffCheckpointStore = (*CachedHandoffCheckpointStore)(nil)

func (c *CachedHandoffCheckpointStore) Find(code string) (*HandoffCheckpoint, bool) {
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

func (c *CachedHandoffCheckpointStore) Save(item *HandoffCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffCheckpointStore) List() []*HandoffCheckpoint {
	return c.Inner.List()
}

func NewCachedHandoffCheckpointStore(inner HandoffCheckpointStore, ttl int, clockValue clock.Clock) HandoffCheckpointStore {
	return &CachedHandoffCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffCheckpoint](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffCheckpointQuery selects handoff checkpoints. Empty fields match all.
type HandoffCheckpointQuery struct {
	Source       string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (h *HandoffCheckpointQuery) Matches(item *HandoffCheckpoint) bool {
	if h.Source != "" && text.Normalize(item.Source) != text.Normalize(h.Source) {
		return false
	}
	if item.BatchSize < h.MinBatchSize {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffCheckpointQuery) Apply(items []*HandoffCheckpoint) []*HandoffCheckpoint {
	matched := collections.Filter(items, func(candidate *HandoffCheckpoint) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffCheckpoints(store HandoffCheckpointStore, query *HandoffCheckpointQuery) []*HandoffCheckpoint {
	return query.Apply(store.List())
}

// HandoffCheckpointFactor is one step of the handoff checkpoint calculation.
type HandoffCheckpointFactor interface {
	Describe() string
	Adjust(item *HandoffCheckpoint, value float64) float64
}

type SourceHandoffCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ HandoffCheckpointFactor = (*SourceHandoffCheckpointAdjuster)(nil)

func (s *SourceHandoffCheckpointAdjuster) Describe() string {
	return "by source"
}

func (s *SourceHandoffCheckpointAdjuster) Adjust(item *HandoffCheckpoint, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type HandoffCheckpointBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ HandoffCheckpointFactor = (*HandoffCheckpointBatchSizeOffsetAdjuster)(nil)

func (h *HandoffCheckpointBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", h.Weight)
}

func (h *HandoffCheckpointBatchSizeOffsetAdjuster) Adjust(item *HandoffCheckpoint, value float64) float64 {
	return value + float64(item.BatchSize)*h.Weight
}

type PercentHandoffCheckpointAdjuster struct {
	Percent float64
}

var _ HandoffCheckpointFactor = (*PercentHandoffCheckpointAdjuster)(nil)

func (p *PercentHandoffCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoffCheckpointAdjuster) Adjust(item *HandoffCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredHandoffCheckpointAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffCheckpointFactor = (*TieredHandoffCheckpointAdjuster)(nil)

func (thca *TieredHandoffCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thca.Bounds))
}

func (thca *TieredHandoffCheckpointAdjuster) Adjust(item *HandoffCheckpoint, value float64) float64 {
	for index := range len(thca.Bounds) {
		if value <= thca.Bounds[index] && index < len(thca.Rates) {
			return value * thca.Rates[index]
		}
	}
	return value
}

// HandoffCheckpointEngine runs the handoff checkpoint steps in order and keeps a trace of each.
type HandoffCheckpointEngine struct {
	Steps   []HandoffCheckpointFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffCheckpointEngine) Evaluate(item *HandoffCheckpoint) float64 {
	current := item.MeasuredValue()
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

func (h *HandoffCheckpointEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffCheckpointEngine) EvaluateAll(items []*HandoffCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Evaluate(item)
	}
	return results
}

func DefaultHandoffCheckpointEngine() *HandoffCheckpointEngine {
	return &HandoffCheckpointEngine{
		Steps: []HandoffCheckpointFactor{
			&SourceHandoffCheckpointAdjuster{
				Factors: map[string]float64{"east": 0.74, "south": 0.89, "online": 0.81},
			},
			&HandoffCheckpointBatchSizeOffsetAdjuster{Weight: 0.37},
			&PercentHandoffCheckpointAdjuster{Percent: 16.4},
			&TieredHandoffCheckpointAdjuster{
				Bounds: []float64{192.0, 5014.0, 6693.0},
				Rates:  []float64{1.05, 1.06, 1.12},
			},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 13867.6,
	}
}

// HandoffCheckpointView how screens and exports show a handoff checkpoint.
type HandoffCheckpointView struct {
	Code          string
	Title         string
	BatchSizeText string
	Source        string
	Notes         string
	SKU           string
	Unit          string
	Reviewer      string
	StatusLabel   string
}

func ToHandoffCheckpointView(item *HandoffCheckpoint) *HandoffCheckpointView {
	return &HandoffCheckpointView{
		Code:          text.Truncate(item.Code, 40),
		Title:         item.Title,
		BatchSizeText: strconv.Itoa(item.BatchSize),
		Source:        item.Source,
		Notes:         item.Notes,
		SKU:           item.SKU,
		Unit:          item.Unit,
		Reviewer:      item.Reviewer,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffCheckpointViews(items []*HandoffCheckpoint) []*HandoffCheckpointView {
	views := []*HandoffCheckpointView{}
	for _, item := range items {
		views = append(views, ToHandoffCheckpointView(item))
	}
	return views
}

func SumHandoffCheckpointView(view *HandoffCheckpointView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedBatchSize), nil
}

// HandoffCheckpointService moves handoff checkpoints through their life cycle and keeps a journal of what it
// did.
type HandoffCheckpointService struct {
	Store     HandoffCheckpointStore
	Validator *HandoffCheckpointValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoffCheckpointEngine
}

func (h *HandoffCheckpointService) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoffCheckpointService) Submit(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff checkpoint %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoffCheckpointStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (h *HandoffCheckpointService) Retire(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoffCheckpointStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (h *HandoffCheckpointService) Estimate(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handoff checkpoint %v not found", code)
	}
	result := h.Engine.Evaluate(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoffCheckpointService) Scan(cutoff int) int {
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

func NewHandoffCheckpointService(store HandoffCheckpointStore, clockValue clock.Clock) *HandoffCheckpointService {
	return &HandoffCheckpointService{
		Store:     store,
		Validator: DefaultHandoffCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoffCheckpointEngine(),
	}
}

// ProbeHandoffCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeHandoffCheckpoint() int {
	policy := retry.DefaultPolicy("handoff-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeHandoffCheckpointCode puts a handoff checkpoint code in its canonical HC- form.
func NormalizeHandoffCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HC-") {
		return clean
	}
	return fmt.Sprintf("HC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func HandoffCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func HandoffCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.23
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
