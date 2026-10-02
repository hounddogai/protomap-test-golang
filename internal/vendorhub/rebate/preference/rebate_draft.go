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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RebateDraftStatus where a rebate draft is in its life cycle.
type RebateDraftStatus string

const (
	RebateDraftStatusNew     RebateDraftStatus = "new"
	RebateDraftStatusQueued  RebateDraftStatus = "queued"
	RebateDraftStatusRunning RebateDraftStatus = "running"
	RebateDraftStatusDone    RebateDraftStatus = "done"
	RebateDraftStatusFailed  RebateDraftStatus = "failed"
)

// RebateDraft is the record of a rebate draft and its current status.
type RebateDraft struct {
	Code            string
	Label           string
	Description     string
	DurationMinutes int
	ListPrice       float64
	Brand           string
	BasketSize      int
	Archived        bool
	ContactEmail    string
	DiscountRate    float64
	Status          RebateDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateDraft) IsTerminal() bool {
	switch r.Status {
	case RebateDraftStatusFailed:
		return true
	}
	return false
}

func (r *RebateDraft) CanMoveTo(next RebateDraftStatus) bool {
	switch r.Status {
	case RebateDraftStatusNew:
		return next == RebateDraftStatusQueued
	case RebateDraftStatusQueued:
		switch next {
		case RebateDraftStatusDone:
			return true
		}
		return false
	case RebateDraftStatusRunning:
		return next == RebateDraftStatusDone || next == RebateDraftStatusFailed
	case RebateDraftStatusDone:
		return next == RebateDraftStatusFailed
	}
	return false
}

func (r *RebateDraft) MoveTo(next RebateDraftStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate draft %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateDraft) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Label)
}

func (r *RebateDraft) WeightedLoad() float64 {
	return math.Round((r.DiscountRate+float64(r.BasketSize))*100) / 100
}

func (r *RebateDraft) Copy() *RebateDraft {
	return &RebateDraft{
		Code:            r.Code,
		Label:           r.Label,
		Description:     r.Description,
		DurationMinutes: r.DurationMinutes,
		ListPrice:       r.ListPrice,
		Brand:           r.Brand,
		BasketSize:      r.BasketSize,
		Archived:        r.Archived,
		ContactEmail:    r.ContactEmail,
		DiscountRate:    r.DiscountRate,
		Status:          r.Status,
	}
}

func (r *RebateDraft) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRebateDraft starts a rebate draft in status new.
func NewRebateDraft(code string, label string) *RebateDraft {
	return &RebateDraft{
		Code:            code,
		Label:           label,
		Description:     "",
		DurationMinutes: 0,
		ListPrice:       0.0,
		Brand:           "",
		BasketSize:      0,
		Archived:        false,
		ContactEmail:    "",
		DiscountRate:    0.0,
		Status:          RebateDraftStatusNew,
	}
}

// RebateDraftRule is a rule a rebate draft must pass. Check returns its problems, or none.
type RebateDraftRule interface {
	Check(item *RebateDraft) []string
}

type RebateDraftLabelLengthRule struct {
	MaxLength int
}

var _ RebateDraftRule = (*RebateDraftLabelLengthRule)(nil)

func (r *RebateDraftLabelLengthRule) Check(item *RebateDraft) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateDraftRequiredDescriptionRule struct {
	Message string
}

var _ RebateDraftRule = (*RebateDraftRequiredDescriptionRule)(nil)

func (r *RebateDraftRequiredDescriptionRule) Check(item *RebateDraft) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateDraftDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ RebateDraftRule = (*RebateDraftDurationMinutesRangeRule)(nil)

func (r *RebateDraftDurationMinutesRangeRule) Check(item *RebateDraft) []string {
	value := item.DurationMinutes
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RebateDraftValidator runs every rule of a rebate draft.
type RebateDraftValidator struct {
	Rules []RebateDraftRule
}

func (r *RebateDraftValidator) Validate(item *RebateDraft) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RebateDraftValidator) RequireValid(item *RebateDraft) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateDraftValidator) ValidateAll(items []*RebateDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateDraftValidator() *RebateDraftValidator {
	return &RebateDraftValidator{
		Rules: []RebateDraftRule{
			&RebateDraftLabelLengthRule{MaxLength: 3600},
			&RebateDraftRequiredDescriptionRule{Message: "rebate draft needs an entry"},
			&RebateDraftDurationMinutesRangeRule{Min: 16, Max: 86400},
		},
	}
}

// RebateDraftStore keeps rebate drafts by code.
type RebateDraftStore interface {
	Find(code string) (*RebateDraft, bool)
	Save(item *RebateDraft)
	Remove(code string) bool
	List() []*RebateDraft
}

// MemoryRebateDraftStore keeps records in memory, in the order they were first saved.
type MemoryRebateDraftStore struct {
	Items map[string]*RebateDraft
	Order []string
}

var _ RebateDraftStore = (*MemoryRebateDraftStore)(nil)

func (m *MemoryRebateDraftStore) Find(code string) (*RebateDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateDraftStore) Save(item *RebateDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateDraftStore) Remove(code string) bool {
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

func (m *MemoryRebateDraftStore) List() []*RebateDraft {
	out := []*RebateDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateDraftStore() RebateDraftStore {
	return &MemoryRebateDraftStore{Items: map[string]*RebateDraft{}, Order: []string{}}
}

// CachedRebateDraftStore serves reads from a short-lived cache in front of another store.
type CachedRebateDraftStore struct {
	Inner  RebateDraftStore
	Cache  *cache.TTLCache[*RebateDraft]
	Hits   int
	Misses int
}

var _ RebateDraftStore = (*CachedRebateDraftStore)(nil)

func (c *CachedRebateDraftStore) Find(code string) (*RebateDraft, bool) {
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

func (c *CachedRebateDraftStore) Save(item *RebateDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateDraftStore) List() []*RebateDraft {
	return c.Inner.List()
}

func NewCachedRebateDraftStore(inner RebateDraftStore, ttl int, clockValue clock.Clock) RebateDraftStore {
	return &CachedRebateDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateDraft](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateDraftQuery selects rebate drafts. Empty fields match all.
type RebateDraftQuery struct {
	Label              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (r *RebateDraftQuery) Matches(item *RebateDraft) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.DurationMinutes < r.MinDurationMinutes {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateDraftQuery) Apply(items []*RebateDraft) []*RebateDraft {
	matched := collections.Filter(items, func(candidate *RebateDraft) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateDrafts(store RebateDraftStore, query *RebateDraftQuery) []*RebateDraft {
	return query.Apply(store.List())
}

// RebateDraftModifier is one step of the rebate draft calculation.
type RebateDraftModifier interface {
	Describe() string
	Adjust(item *RebateDraft, value float64) float64
}

type RebateDraftDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ RebateDraftModifier = (*RebateDraftDurationMinutesOffsetAdjuster)(nil)

func (r *RebateDraftDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", r.Weight)
}

func (r *RebateDraftDurationMinutesOffsetAdjuster) Adjust(item *RebateDraft, value float64) float64 {
	return value + float64(item.DurationMinutes)*r.Weight
}

type CapRebateDraftAdjuster struct {
	Cap float64
}

var _ RebateDraftModifier = (*CapRebateDraftAdjuster)(nil)

func (c *CapRebateDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebateDraftAdjuster) Adjust(item *RebateDraft, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumRebateDraftAdjuster struct {
	Minimum float64
}

var _ RebateDraftModifier = (*MinimumRebateDraftAdjuster)(nil)

func (m *MinimumRebateDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRebateDraftAdjuster) Adjust(item *RebateDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// RebateDraftEngine runs the rebate draft steps in order and keeps a trace of each.
type RebateDraftEngine struct {
	Steps   []RebateDraftModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateDraftEngine) Evaluate(item *RebateDraft) float64 {
	current := item.WeightedLoad()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RebateDraftEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateDraftEngine) EvaluateAll(items []*RebateDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRebateDraftEngine() *RebateDraftEngine {
	return &RebateDraftEngine{
		Steps: []RebateDraftModifier{
			&RebateDraftDurationMinutesOffsetAdjuster{Weight: 1.85},
			&CapRebateDraftAdjuster{Cap: 49271.0},
			&MinimumRebateDraftAdjuster{Minimum: 41.8},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 86202.5,
	}
}

// RebateDraftView how screens and exports show a rebate draft.
type RebateDraftView struct {
	Code            string
	Label           string
	Description     string
	DurationMinutes string
	ListPrice       string
	Brand           string
	BasketSize      string
	ArchivedText    string
	ContactEmail    string
	DiscountRate    string
	StatusLabel     string
}

func ToRebateDraftView(item *RebateDraft) *RebateDraftView {
	return &RebateDraftView{
		Code:            item.Code,
		Label:           item.Label,
		Description:     item.Description,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		ListPrice:       strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Brand:           text.Truncate(item.Brand, 40),
		BasketSize:      strconv.Itoa(item.BasketSize),
		ArchivedText:    fmt.Sprintf("%v", item.Archived),
		ContactEmail:    item.ContactEmail,
		DiscountRate:    strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToRebateDraftViews(items []*RebateDraft) []*RebateDraftView {
	views := []*RebateDraftView{}
	for _, item := range items {
		views = append(views, ToRebateDraftView(item))
	}
	return views
}

func SumRebateDraftView(view *RebateDraftView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedListPrice + float64(parsedBasketSize), nil
}

// RebateDraftManager moves rebate drafts through their life cycle and keeps a journal of what it did.
type RebateDraftManager struct {
	Store     RebateDraftStore
	Validator *RebateDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RebateDraftEngine
}

func (r *RebateDraftManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateDraftManager) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate draft %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateDraftStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (r *RebateDraftManager) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate draft %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateDraftStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (r *RebateDraftManager) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rebate draft %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RebateDraftManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRebateDraftManager(store RebateDraftStore, clockValue clock.Clock) *RebateDraftManager {
	return &RebateDraftManager{
		Store:     store,
		Validator: DefaultRebateDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRebateDraftEngine(),
	}
}

func MergeRebateDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyRebateDraft names the band a rebate draft score falls in.
func ClassifyRebateDraft(score float64) string {
	if score < 41.9 {
		return "elevated"
	}
	if score < 80.9 {
		return "minimal"
	}
	return "medium"
}
