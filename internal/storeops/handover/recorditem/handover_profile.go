package recorditem

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoverProfileStatus where a handover profile is in its life cycle.
type HandoverProfileStatus string

const (
	HandoverProfileStatusDraft     HandoverProfileStatus = "draft"
	HandoverProfileStatusPending   HandoverProfileStatus = "pending"
	HandoverProfileStatusActive    HandoverProfileStatus = "active"
	HandoverProfileStatusSuspended HandoverProfileStatus = "suspended"
	HandoverProfileStatusClosed    HandoverProfileStatus = "closed"
)

// HandoverProfile is a handover profile as the handover team keeps it.
type HandoverProfile struct {
	Code       string
	Title      string
	StartsAt   int
	UnitPrice  float64
	BasketSize int
	Region     string
	Status     HandoverProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverProfile) IsTerminal() bool {
	switch h.Status {
	case HandoverProfileStatusClosed:
		return true
	}
	return false
}

func (h *HandoverProfile) CanMoveTo(next HandoverProfileStatus) bool {
	switch h.Status {
	case HandoverProfileStatusDraft:
		return next == HandoverProfileStatusClosed
	case HandoverProfileStatusPending:
		switch next {
		case HandoverProfileStatusSuspended, HandoverProfileStatusClosed:
			return true
		}
		return false
	case HandoverProfileStatusActive:
		return next == HandoverProfileStatusSuspended || next == HandoverProfileStatusClosed
	case HandoverProfileStatusSuspended:
		return next == HandoverProfileStatusClosed
	}
	return false
}

func (h *HandoverProfile) MoveTo(next HandoverProfileStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover profile %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.StartsAt = int(time.Now().Unix())
	return nil
}

func (h *HandoverProfile) Label() string {
	return fmt.Sprintf("%v (%v)", h.Code, h.Title)
}

func (h *HandoverProfile) WeightedTotal() float64 {
	return math.Round(float64(h.BasketSize)*float64(h.StartsAt)*100) / 100
}

func (h *HandoverProfile) Copy() *HandoverProfile {
	return &HandoverProfile{
		Code:       h.Code,
		Title:      h.Title,
		StartsAt:   h.StartsAt,
		UnitPrice:  h.UnitPrice,
		BasketSize: h.BasketSize,
		Region:     h.Region,
		Status:     h.Status,
	}
}

func (h *HandoverProfile) GroupKey() string {
	return text.Normalize(h.Region)
}

// NewHandoverProfile starts a handover profile in status draft.
func NewHandoverProfile(code string, title string) *HandoverProfile {
	return &HandoverProfile{
		Code:       code,
		Title:      title,
		StartsAt:   0,
		UnitPrice:  0.0,
		BasketSize: 0,
		Region:     "",
		Status:     HandoverProfileStatusDraft,
	}
}

// HandoverProfileRule is a rule a handover profile must pass. Check returns its problems, or none.
type HandoverProfileRule interface {
	Check(item *HandoverProfile) []string
}

type HandoverProfileRegionLengthRule struct {
	MaxLength int
}

var _ HandoverProfileRule = (*HandoverProfileRegionLengthRule)(nil)

func (h *HandoverProfileRegionLengthRule) Check(item *HandoverProfile) []string {
	size := len(item.Region)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverProfileRequiredCodeRule struct {
	Message string
}

var _ HandoverProfileRule = (*HandoverProfileRequiredCodeRule)(nil)

func (h *HandoverProfileRequiredCodeRule) Check(item *HandoverProfile) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverProfileUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ HandoverProfileRule = (*HandoverProfileUnitPriceRangeRule)(nil)

func (h *HandoverProfileUnitPriceRangeRule) Check(item *HandoverProfile) []string {
	value := item.UnitPrice
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

// HandoverProfileValidator runs every rule of a handover profile.
type HandoverProfileValidator struct {
	Rules []HandoverProfileRule
}

func (h *HandoverProfileValidator) Validate(item *HandoverProfile) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoverProfileValidator) RequireValid(item *HandoverProfile) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverProfileValidator) ValidateAll(items []*HandoverProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverProfileValidator() *HandoverProfileValidator {
	return &HandoverProfileValidator{
		Rules: []HandoverProfileRule{
			&HandoverProfileRegionLengthRule{MaxLength: 64},
			&HandoverProfileRequiredCodeRule{Message: "handover profile needs an entry"},
			&HandoverProfileUnitPriceRangeRule{Min: 8.2, Max: 4176.5},
		},
	}
}

// HandoverProfileStore keeps handover profiles by code.
type HandoverProfileStore interface {
	Find(code string) (*HandoverProfile, bool)
	Save(item *HandoverProfile)
	Remove(code string) bool
	List() []*HandoverProfile
}

// MemoryHandoverProfileStore keeps records in memory, in the order they were first saved.
type MemoryHandoverProfileStore struct {
	Items map[string]*HandoverProfile
	Order []string
}

var _ HandoverProfileStore = (*MemoryHandoverProfileStore)(nil)

func (m *MemoryHandoverProfileStore) Find(code string) (*HandoverProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverProfileStore) Save(item *HandoverProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverProfileStore) Remove(code string) bool {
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

func (m *MemoryHandoverProfileStore) List() []*HandoverProfile {
	out := []*HandoverProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverProfileStore() HandoverProfileStore {
	return &MemoryHandoverProfileStore{Items: map[string]*HandoverProfile{}, Order: []string{}}
}

// CachedHandoverProfileStore serves reads from a short-lived cache in front of another store.
type CachedHandoverProfileStore struct {
	Inner  HandoverProfileStore
	Cache  *cache.TTLCache[*HandoverProfile]
	Hits   int
	Misses int
}

var _ HandoverProfileStore = (*CachedHandoverProfileStore)(nil)

func (c *CachedHandoverProfileStore) Find(code string) (*HandoverProfile, bool) {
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

func (c *CachedHandoverProfileStore) Save(item *HandoverProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverProfileStore) List() []*HandoverProfile {
	return c.Inner.List()
}

func NewCachedHandoverProfileStore(inner HandoverProfileStore, ttl int, clockValue clock.Clock) HandoverProfileStore {
	return &CachedHandoverProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverProfile](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverProfileQuery selects handover profiles. Empty fields match all.
type HandoverProfileQuery struct {
	Region       string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (h *HandoverProfileQuery) Matches(item *HandoverProfile) bool {
	if h.Region != "" && text.Normalize(item.Region) != text.Normalize(h.Region) {
		return false
	}
	if item.UnitPrice < h.MinUnitPrice {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverProfileQuery) Apply(items []*HandoverProfile) []*HandoverProfile {
	matched := collections.Filter(items, func(candidate *HandoverProfile) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverProfiles(store HandoverProfileStore, query *HandoverProfileQuery) []*HandoverProfile {
	return query.Apply(store.List())
}

// HandoverProfileModifier is one step of the handover profile calculation.
type HandoverProfileModifier interface {
	Describe() string
	Adjust(item *HandoverProfile, value float64) float64
}

type RegionHandoverProfileAdjuster struct {
	Factors map[string]float64
}

var _ HandoverProfileModifier = (*RegionHandoverProfileAdjuster)(nil)

func (r *RegionHandoverProfileAdjuster) Describe() string {
	return "by region"
}

func (r *RegionHandoverProfileAdjuster) Adjust(item *HandoverProfile, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapHandoverProfileAdjuster struct {
	Cap float64
}

var _ HandoverProfileModifier = (*CapHandoverProfileAdjuster)(nil)

func (c *CapHandoverProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoverProfileAdjuster) Adjust(item *HandoverProfile, value float64) float64 {
	return min(value, c.Cap)
}

type TieredHandoverProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoverProfileModifier = (*TieredHandoverProfileAdjuster)(nil)

func (thpa *TieredHandoverProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thpa.Bounds))
}

func (thpa *TieredHandoverProfileAdjuster) Adjust(item *HandoverProfile, value float64) float64 {
	for index := range len(thpa.Bounds) {
		if value <= thpa.Bounds[index] && index < len(thpa.Rates) {
			return value * thpa.Rates[index]
		}
	}
	return value
}

type MinimumHandoverProfileAdjuster struct {
	Minimum float64
}

var _ HandoverProfileModifier = (*MinimumHandoverProfileAdjuster)(nil)

func (m *MinimumHandoverProfileAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoverProfileAdjuster) Adjust(item *HandoverProfile, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingHandoverProfileAdjuster struct {
	Step float64
}

var _ HandoverProfileModifier = (*RoundingHandoverProfileAdjuster)(nil)

func (r *RoundingHandoverProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoverProfileAdjuster) Adjust(item *HandoverProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// HandoverProfileEngine runs the handover profile steps in order and keeps a trace of each.
type HandoverProfileEngine struct {
	Steps   []HandoverProfileModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverProfileEngine) Evaluate(item *HandoverProfile) float64 {
	current := item.WeightedTotal()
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

func (h *HandoverProfileEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverProfileEngine) EvaluateAll(items []*HandoverProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Evaluate(item)
	}
	return results
}

func DefaultHandoverProfileEngine() *HandoverProfileEngine {
	return &HandoverProfileEngine{
		Steps: []HandoverProfileModifier{
			&RegionHandoverProfileAdjuster{Factors: map[string]float64{"north": 1.28, "west": 0.92}},
			&CapHandoverProfileAdjuster{Cap: 33288.0},
			&TieredHandoverProfileAdjuster{
				Bounds: []float64{5755.0, 6396.0, 6483.0, 8073.0},
				Rates:  []float64{0.93, 1.02, 0.88, 1.0},
			},
			&MinimumHandoverProfileAdjuster{Minimum: 19.2},
			&RoundingHandoverProfileAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 74492.4,
	}
}

// HandoverProfileView how screens and exports show a handover profile.
type HandoverProfileView struct {
	Code        string
	TitleText   string
	StartsAt    string
	UnitPrice   string
	BasketSize  string
	RegionText  string
	StatusLabel string
}

func ToHandoverProfileView(item *HandoverProfile) *HandoverProfileView {
	return &HandoverProfileView{
		Code:        item.Code,
		TitleText:   item.Title,
		StartsAt:    strconv.Itoa(item.StartsAt),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		BasketSize:  strconv.Itoa(item.BasketSize),
		RegionText:  item.Region,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverProfileViews(items []*HandoverProfile) []*HandoverProfileView {
	views := []*HandoverProfileView{}
	for _, item := range items {
		views = append(views, ToHandoverProfileView(item))
	}
	return views
}

func SumHandoverProfileView(view *HandoverProfileView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedStartsAt) + parsedUnitPrice + float64(parsedBasketSize), nil
}

// HandoverProfileReport totals of handover profiles by region.
type HandoverProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoverProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoverProfileReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(h.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildHandoverProfileReport(title string, items []*HandoverProfile, clockValue clock.Clock) *HandoverProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &HandoverProfileReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoverProfileCoordinator moves handover profiles through their life cycle and keeps a journal of what it
// did.
type HandoverProfileCoordinator struct {
	Store     HandoverProfileStore
	Validator *HandoverProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoverProfileEngine
}

func (h *HandoverProfileCoordinator) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoverProfileCoordinator) Advance(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover profile %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoverProfileStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (h *HandoverProfileCoordinator) Retire(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover profile %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoverProfileStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (h *HandoverProfileCoordinator) Evaluate(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handover profile %v not found", code)
	}
	result := h.Engine.Evaluate(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoverProfileCoordinator) ReviewStale(cutoff int) int {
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

func NewHandoverProfileCoordinator(store HandoverProfileStore, clockValue clock.Clock) *HandoverProfileCoordinator {
	return &HandoverProfileCoordinator{
		Store:     store,
		Validator: DefaultHandoverProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoverProfileEngine(),
	}
}

func MergeHandoverProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func HandoverProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeHandoverProfile runs the default retry policy against a probe that succeeds late.
func ProbeHandoverProfile() int {
	policy := retry.DefaultPolicy("handover-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func HandoverProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.99
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
