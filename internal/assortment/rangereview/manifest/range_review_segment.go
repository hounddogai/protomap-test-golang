package manifest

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

// RangeReviewSegmentStatus where a range review segment is in its life cycle.
type RangeReviewSegmentStatus string

const (
	RangeReviewSegmentStatusCreated   RangeReviewSegmentStatus = "created"
	RangeReviewSegmentStatusValidated RangeReviewSegmentStatus = "validated"
	RangeReviewSegmentStatusPublished RangeReviewSegmentStatus = "published"
	RangeReviewSegmentStatusRetired   RangeReviewSegmentStatus = "retired"
)

// RangeReviewSegment is one range review segment, with what the planners need to act on it.
type RangeReviewSegment struct {
	Code         string
	Title        string
	ReorderPoint int
	Active       bool
	Attempts     int
	Checksum     string
	Rate         float64
	Status       RangeReviewSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewSegment) IsTerminal() bool {
	switch r.Status {
	case RangeReviewSegmentStatusRetired:
		return true
	}
	return false
}

func (r *RangeReviewSegment) CanMoveTo(next RangeReviewSegmentStatus) bool {
	switch r.Status {
	case RangeReviewSegmentStatusCreated:
		return next == RangeReviewSegmentStatusValidated
	case RangeReviewSegmentStatusValidated:
		return next == RangeReviewSegmentStatusRetired
	case RangeReviewSegmentStatusPublished:
		switch next {
		case RangeReviewSegmentStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewSegment) MoveTo(next RangeReviewSegmentStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review segment %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewSegment) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Title)
}

func (r *RangeReviewSegment) EffectiveLoad() float64 {
	return math.Round((r.Rate-float64(r.Attempts))*100) / 100
}

func (r *RangeReviewSegment) Copy() *RangeReviewSegment {
	return &RangeReviewSegment{
		Code:         r.Code,
		Title:        r.Title,
		ReorderPoint: r.ReorderPoint,
		Active:       r.Active,
		Attempts:     r.Attempts,
		Checksum:     r.Checksum,
		Rate:         r.Rate,
		Status:       r.Status,
	}
}

func (r *RangeReviewSegment) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRangeReviewSegment starts a range review segment in status created.
func NewRangeReviewSegment(code string, title string) *RangeReviewSegment {
	return &RangeReviewSegment{
		Code:         code,
		Title:        title,
		ReorderPoint: 0,
		Active:       false,
		Attempts:     0,
		Checksum:     "",
		Rate:         0.0,
		Status:       RangeReviewSegmentStatusCreated,
	}
}

// RangeReviewSegmentRule is a rule a range review segment must pass. Check returns its problems, or none.
type RangeReviewSegmentRule interface {
	Check(item *RangeReviewSegment) []string
}

type RangeReviewSegmentRequiredChecksumRule struct {
	Message string
}

var _ RangeReviewSegmentRule = (*RangeReviewSegmentRequiredChecksumRule)(nil)

func (r *RangeReviewSegmentRequiredChecksumRule) Check(item *RangeReviewSegment) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewSegmentChecksumLengthRule struct {
	MaxLength int
}

var _ RangeReviewSegmentRule = (*RangeReviewSegmentChecksumLengthRule)(nil)

func (r *RangeReviewSegmentChecksumLengthRule) Check(item *RangeReviewSegment) []string {
	size := len(item.Checksum)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewSegmentReorderPointRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewSegmentRule = (*RangeReviewSegmentReorderPointRangeRule)(nil)

func (r *RangeReviewSegmentReorderPointRangeRule) Check(item *RangeReviewSegment) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewSegmentAttemptsRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewSegmentRule = (*RangeReviewSegmentAttemptsRangeRule)(nil)

func (r *RangeReviewSegmentAttemptsRangeRule) Check(item *RangeReviewSegment) []string {
	value := item.Attempts
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewSegmentAllowedChecksumRule struct {
	Allowed []string
}

var _ RangeReviewSegmentRule = (*RangeReviewSegmentAllowedChecksumRule)(nil)

func (r *RangeReviewSegmentAllowedChecksumRule) Check(item *RangeReviewSegment) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Checksum)) {
		return []string{fmt.Sprintf("checksum %v is blocked", item.Checksum)}
	}
	return []string{}
}

type RangeReviewSegmentActiveGuardRule struct {
	Limit int
}

var _ RangeReviewSegmentRule = (*RangeReviewSegmentActiveGuardRule)(nil)

func (r *RangeReviewSegmentActiveGuardRule) Check(item *RangeReviewSegment) []string {
	if item.Active && item.ReorderPoint > r.Limit {
		return []string{fmt.Sprintf("reorder point %v exceeds %v while active", item.ReorderPoint, r.Limit)}
	}
	return []string{}
}

// RangeReviewSegmentValidator runs every rule of a range review segment.
type RangeReviewSegmentValidator struct {
	Rules []RangeReviewSegmentRule
}

func (r *RangeReviewSegmentValidator) Validate(item *RangeReviewSegment) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewSegmentValidator) RequireValid(item *RangeReviewSegment) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewSegmentValidator) ValidateAll(items []*RangeReviewSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewSegmentValidator() *RangeReviewSegmentValidator {
	return &RangeReviewSegmentValidator{
		Rules: []RangeReviewSegmentRule{
			&RangeReviewSegmentRequiredChecksumRule{Message: "range review segment needs a value"},
			&RangeReviewSegmentChecksumLengthRule{MaxLength: 1000},
			&RangeReviewSegmentReorderPointRangeRule{Min: 3600, Max: 86400},
			&RangeReviewSegmentAttemptsRangeRule{Min: 3600, Max: 3600},
			&RangeReviewSegmentAllowedChecksumRule{Allowed: []string{"rolling"}},
			&RangeReviewSegmentActiveGuardRule{Limit: 120},
		},
	}
}

// RangeReviewSegmentStore keeps range review segments by code.
type RangeReviewSegmentStore interface {
	Find(code string) (*RangeReviewSegment, bool)
	Save(item *RangeReviewSegment)
	Remove(code string) bool
	List() []*RangeReviewSegment
}

// MemoryRangeReviewSegmentStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewSegmentStore struct {
	Items map[string]*RangeReviewSegment
	Order []string
}

var _ RangeReviewSegmentStore = (*MemoryRangeReviewSegmentStore)(nil)

func (m *MemoryRangeReviewSegmentStore) Find(code string) (*RangeReviewSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewSegmentStore) Save(item *RangeReviewSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewSegmentStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewSegmentStore) List() []*RangeReviewSegment {
	out := []*RangeReviewSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewSegmentStore() RangeReviewSegmentStore {
	return &MemoryRangeReviewSegmentStore{Items: map[string]*RangeReviewSegment{}, Order: []string{}}
}

// CachedRangeReviewSegmentStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewSegmentStore struct {
	Inner  RangeReviewSegmentStore
	Cache  *cache.TTLCache[*RangeReviewSegment]
	Hits   int
	Misses int
}

var _ RangeReviewSegmentStore = (*CachedRangeReviewSegmentStore)(nil)

func (c *CachedRangeReviewSegmentStore) Find(code string) (*RangeReviewSegment, bool) {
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

func (c *CachedRangeReviewSegmentStore) Save(item *RangeReviewSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewSegmentStore) List() []*RangeReviewSegment {
	return c.Inner.List()
}

func NewCachedRangeReviewSegmentStore(inner RangeReviewSegmentStore, ttl int, clockValue clock.Clock) RangeReviewSegmentStore {
	return &CachedRangeReviewSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewSegment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewSegmentQuery selects range review segments. Empty fields match all.
type RangeReviewSegmentQuery struct {
	Title    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (r *RangeReviewSegmentQuery) Matches(item *RangeReviewSegment) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Rate < r.MinRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewSegmentQuery) Apply(items []*RangeReviewSegment) []*RangeReviewSegment {
	matched := collections.Filter(items, func(candidate *RangeReviewSegment) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewSegments(store RangeReviewSegmentStore, query *RangeReviewSegmentQuery) []*RangeReviewSegment {
	return query.Apply(store.List())
}

// RangeReviewSegmentModifier is one step of the range review segment calculation.
type RangeReviewSegmentModifier interface {
	Describe() string
	Adjust(item *RangeReviewSegment, value float64) float64
}

type TieredRangeReviewSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RangeReviewSegmentModifier = (*TieredRangeReviewSegmentAdjuster)(nil)

func (trrsa *TieredRangeReviewSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trrsa.Bounds))
}

func (trrsa *TieredRangeReviewSegmentAdjuster) Adjust(item *RangeReviewSegment, value float64) float64 {
	for index := range len(trrsa.Bounds) {
		if value <= trrsa.Bounds[index] && index < len(trrsa.Rates) {
			return value * trrsa.Rates[index]
		}
	}
	return value
}

type RangeReviewSegmentReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ RangeReviewSegmentModifier = (*RangeReviewSegmentReorderPointOffsetAdjuster)(nil)

func (r *RangeReviewSegmentReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", r.Weight)
}

func (r *RangeReviewSegmentReorderPointOffsetAdjuster) Adjust(item *RangeReviewSegment, value float64) float64 {
	return value + float64(item.ReorderPoint)*r.Weight
}

type MinimumRangeReviewSegmentAdjuster struct {
	Minimum float64
}

var _ RangeReviewSegmentModifier = (*MinimumRangeReviewSegmentAdjuster)(nil)

func (m *MinimumRangeReviewSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRangeReviewSegmentAdjuster) Adjust(item *RangeReviewSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapRangeReviewSegmentAdjuster struct {
	Cap float64
}

var _ RangeReviewSegmentModifier = (*CapRangeReviewSegmentAdjuster)(nil)

func (c *CapRangeReviewSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRangeReviewSegmentAdjuster) Adjust(item *RangeReviewSegment, value float64) float64 {
	return min(value, c.Cap)
}

type TitleRangeReviewSegmentAdjuster struct {
	Factors map[string]float64
}

var _ RangeReviewSegmentModifier = (*TitleRangeReviewSegmentAdjuster)(nil)

func (trrsa *TitleRangeReviewSegmentAdjuster) Describe() string {
	return "by title"
}

func (trrsa *TitleRangeReviewSegmentAdjuster) Adjust(item *RangeReviewSegment, value float64) float64 {
	factor, ok := trrsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// RangeReviewSegmentEngine runs the range review segment steps in order and keeps a trace of each.
type RangeReviewSegmentEngine struct {
	Steps   []RangeReviewSegmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewSegmentEngine) Price(item *RangeReviewSegment) float64 {
	current := item.EffectiveLoad()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RangeReviewSegmentEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewSegmentEngine) EvaluateAll(items []*RangeReviewSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRangeReviewSegmentEngine() *RangeReviewSegmentEngine {
	return &RangeReviewSegmentEngine{
		Steps: []RangeReviewSegmentModifier{
			&TieredRangeReviewSegmentAdjuster{Bounds: []float64{6074.0, 7914.0}, Rates: []float64{1.17, 1.1}},
			&RangeReviewSegmentReorderPointOffsetAdjuster{Weight: 1.97},
			&MinimumRangeReviewSegmentAdjuster{Minimum: 1.8},
			&CapRangeReviewSegmentAdjuster{Cap: 42742.0},
			&TitleRangeReviewSegmentAdjuster{
				Factors: map[string]float64{"west": 1.4, "retail": 0.97, "south": 1.04},
			},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 5921.1,
	}
}

// RangeReviewSegmentView how screens and exports show a range review segment.
type RangeReviewSegmentView struct {
	CodeText     string
	Title        string
	ReorderPoint string
	ActiveText   string
	Attempts     string
	ChecksumText string
	Rate         string
	StatusLabel  string
}

func ToRangeReviewSegmentView(item *RangeReviewSegment) *RangeReviewSegmentView {
	return &RangeReviewSegmentView{
		CodeText:     text.Truncate(item.Code, 120),
		Title:        item.Title,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		ActiveText:   fmt.Sprintf("%v", item.Active),
		Attempts:     strconv.Itoa(item.Attempts),
		ChecksumText: item.Checksum,
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewSegmentViews(items []*RangeReviewSegment) []*RangeReviewSegmentView {
	views := []*RangeReviewSegmentView{}
	for _, item := range items {
		views = append(views, ToRangeReviewSegmentView(item))
	}
	return views
}

func SumRangeReviewSegmentView(view *RangeReviewSegmentView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedReorderPoint) + float64(parsedAttempts) + parsedRate, nil
}

// RangeReviewSegmentService moves range review segments through their life cycle and keeps a journal of what
// it did.
type RangeReviewSegmentService struct {
	Store     RangeReviewSegmentStore
	Validator *RangeReviewSegmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RangeReviewSegmentEngine
}

func (r *RangeReviewSegmentService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RangeReviewSegmentService) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review segment %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RangeReviewSegmentStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RangeReviewSegmentService) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review segment %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RangeReviewSegmentStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RangeReviewSegmentService) Quote(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("range review segment %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RangeReviewSegmentService) Sweep(cutoff int) int {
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

func NewRangeReviewSegmentService(store RangeReviewSegmentStore, clockValue clock.Clock) *RangeReviewSegmentService {
	return &RangeReviewSegmentService{
		Store:     store,
		Validator: DefaultRangeReviewSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRangeReviewSegmentEngine(),
	}
}

func MergeRangeReviewSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeRangeReviewSegment runs the default retry policy against a probe that succeeds late.
func ProbeRangeReviewSegment() int {
	policy := retry.DefaultPolicy("range-review-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
