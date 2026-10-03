package overrideitem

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

// RangeReviewNoticeStatus where a range review notice is in its life cycle.
type RangeReviewNoticeStatus string

const (
	RangeReviewNoticeStatusOpen     RangeReviewNoticeStatus = "open"
	RangeReviewNoticeStatusInReview RangeReviewNoticeStatus = "in_review"
	RangeReviewNoticeStatusResolved RangeReviewNoticeStatus = "resolved"
	RangeReviewNoticeStatusReopened RangeReviewNoticeStatus = "reopened"
	RangeReviewNoticeStatusArchived RangeReviewNoticeStatus = "archived"
)

// RangeReviewNotice is one range review notice, with what the planners need to act on it.
type RangeReviewNotice struct {
	Code         string
	Title        string
	LeadTimeDays int
	Pinned       bool
	Channel      string
	UpdatedAt    int
	UnitPrice    float64
	Maximum      float64
	Status       RangeReviewNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewNotice) IsTerminal() bool {
	switch r.Status {
	case RangeReviewNoticeStatusArchived:
		return true
	}
	return false
}

func (r *RangeReviewNotice) CanMoveTo(next RangeReviewNoticeStatus) bool {
	switch r.Status {
	case RangeReviewNoticeStatusOpen:
		return next == RangeReviewNoticeStatusInReview
	case RangeReviewNoticeStatusInReview:
		return next == RangeReviewNoticeStatusArchived
	case RangeReviewNoticeStatusResolved:
		return next == RangeReviewNoticeStatusArchived
	case RangeReviewNoticeStatusReopened:
		return next == RangeReviewNoticeStatusArchived
	}
	return false
}

func (r *RangeReviewNotice) MoveTo(next RangeReviewNoticeStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review notice %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *RangeReviewNotice) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Title)
}

func (r *RangeReviewNotice) WeightedValue() float64 {
	return math.Round(r.UnitPrice*r.Maximum*100) / 100
}

func (r *RangeReviewNotice) Copy() *RangeReviewNotice {
	return &RangeReviewNotice{
		Code:         r.Code,
		Title:        r.Title,
		LeadTimeDays: r.LeadTimeDays,
		Pinned:       r.Pinned,
		Channel:      r.Channel,
		UpdatedAt:    r.UpdatedAt,
		UnitPrice:    r.UnitPrice,
		Maximum:      r.Maximum,
		Status:       r.Status,
	}
}

func (r *RangeReviewNotice) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewRangeReviewNotice starts a range review notice in status open.
func NewRangeReviewNotice(code string, title string) *RangeReviewNotice {
	return &RangeReviewNotice{
		Code:         code,
		Title:        title,
		LeadTimeDays: 0,
		Pinned:       false,
		Channel:      "",
		UpdatedAt:    0,
		UnitPrice:    0.0,
		Maximum:      0.0,
		Status:       RangeReviewNoticeStatusOpen,
	}
}

// RangeReviewNoticeRule is a rule a range review notice must pass. Check returns its problems, or none.
type RangeReviewNoticeRule interface {
	Check(item *RangeReviewNotice) []string
}

type RangeReviewNoticeAllowedChannelRule struct {
	Allowed []string
}

var _ RangeReviewNoticeRule = (*RangeReviewNoticeAllowedChannelRule)(nil)

func (r *RangeReviewNoticeAllowedChannelRule) Check(item *RangeReviewNotice) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is below minimum", item.Channel)}
	}
	return []string{}
}

type RangeReviewNoticeMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewNoticeRule = (*RangeReviewNoticeMaximumRangeRule)(nil)

func (r *RangeReviewNoticeMaximumRangeRule) Check(item *RangeReviewNotice) []string {
	value := item.Maximum
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewNoticeRequiredTitleRule struct {
	Message string
}

var _ RangeReviewNoticeRule = (*RangeReviewNoticeRequiredTitleRule)(nil)

func (r *RangeReviewNoticeRequiredTitleRule) Check(item *RangeReviewNotice) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewNoticeRequiredCodeRule struct {
	Message string
}

var _ RangeReviewNoticeRule = (*RangeReviewNoticeRequiredCodeRule)(nil)

func (r *RangeReviewNoticeRequiredCodeRule) Check(item *RangeReviewNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewNoticeLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewNoticeRule = (*RangeReviewNoticeLeadTimeDaysRangeRule)(nil)

func (r *RangeReviewNoticeLeadTimeDaysRangeRule) Check(item *RangeReviewNotice) []string {
	value := item.LeadTimeDays
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RangeReviewNoticeUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewNoticeRule = (*RangeReviewNoticeUpdatedAtRangeRule)(nil)

func (r *RangeReviewNoticeUpdatedAtRangeRule) Check(item *RangeReviewNotice) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, r.Max))
	}
	return problems
}

// RangeReviewNoticeValidator runs every rule of a range review notice.
type RangeReviewNoticeValidator struct {
	Rules []RangeReviewNoticeRule
}

func (r *RangeReviewNoticeValidator) Validate(item *RangeReviewNotice) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewNoticeValidator) RequireValid(item *RangeReviewNotice) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewNoticeValidator) ValidateAll(items []*RangeReviewNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewNoticeValidator() *RangeReviewNoticeValidator {
	return &RangeReviewNoticeValidator{
		Rules: []RangeReviewNoticeRule{
			&RangeReviewNoticeAllowedChannelRule{Allowed: []string{"lenient"}},
			&RangeReviewNoticeMaximumRangeRule{Min: 0.7, Max: 1165.4},
			&RangeReviewNoticeRequiredTitleRule{Message: "range review notice needs this field"},
			&RangeReviewNoticeRequiredCodeRule{Message: "range review notice needs a value"},
			&RangeReviewNoticeLeadTimeDaysRangeRule{Min: 64, Max: 64},
			&RangeReviewNoticeUpdatedAtRangeRule{Min: 80, Max: 86400},
		},
	}
}

// RangeReviewNoticeStore keeps range review notices by code.
type RangeReviewNoticeStore interface {
	Find(code string) (*RangeReviewNotice, bool)
	Save(item *RangeReviewNotice)
	Remove(code string) bool
	List() []*RangeReviewNotice
}

// MemoryRangeReviewNoticeStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewNoticeStore struct {
	Items map[string]*RangeReviewNotice
	Order []string
}

var _ RangeReviewNoticeStore = (*MemoryRangeReviewNoticeStore)(nil)

func (m *MemoryRangeReviewNoticeStore) Find(code string) (*RangeReviewNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewNoticeStore) Save(item *RangeReviewNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewNoticeStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewNoticeStore) List() []*RangeReviewNotice {
	out := []*RangeReviewNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewNoticeStore() RangeReviewNoticeStore {
	return &MemoryRangeReviewNoticeStore{Items: map[string]*RangeReviewNotice{}, Order: []string{}}
}

// CachedRangeReviewNoticeStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewNoticeStore struct {
	Inner  RangeReviewNoticeStore
	Cache  *cache.TTLCache[*RangeReviewNotice]
	Hits   int
	Misses int
}

var _ RangeReviewNoticeStore = (*CachedRangeReviewNoticeStore)(nil)

func (c *CachedRangeReviewNoticeStore) Find(code string) (*RangeReviewNotice, bool) {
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

func (c *CachedRangeReviewNoticeStore) Save(item *RangeReviewNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewNoticeStore) List() []*RangeReviewNotice {
	return c.Inner.List()
}

func NewCachedRangeReviewNoticeStore(inner RangeReviewNoticeStore, ttl int, clockValue clock.Clock) RangeReviewNoticeStore {
	return &CachedRangeReviewNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewNotice](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewNoticeQuery selects range review notices. Empty fields match all.
type RangeReviewNoticeQuery struct {
	Channel      string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (r *RangeReviewNoticeQuery) Matches(item *RangeReviewNotice) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.UnitPrice < r.MinUnitPrice {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewNoticeQuery) Apply(items []*RangeReviewNotice) []*RangeReviewNotice {
	matched := collections.Filter(items, func(candidate *RangeReviewNotice) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewNotices(store RangeReviewNoticeStore, query *RangeReviewNoticeQuery) []*RangeReviewNotice {
	return query.Apply(store.List())
}

// RangeReviewNoticeModifier is one step of the range review notice calculation.
type RangeReviewNoticeModifier interface {
	Describe() string
	Adjust(item *RangeReviewNotice, value float64) float64
}

type MinimumRangeReviewNoticeAdjuster struct {
	Minimum float64
}

var _ RangeReviewNoticeModifier = (*MinimumRangeReviewNoticeAdjuster)(nil)

func (m *MinimumRangeReviewNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRangeReviewNoticeAdjuster) Adjust(item *RangeReviewNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredRangeReviewNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RangeReviewNoticeModifier = (*TieredRangeReviewNoticeAdjuster)(nil)

func (trrna *TieredRangeReviewNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trrna.Bounds))
}

func (trrna *TieredRangeReviewNoticeAdjuster) Adjust(item *RangeReviewNotice, value float64) float64 {
	for index := range len(trrna.Bounds) {
		if value <= trrna.Bounds[index] && index < len(trrna.Rates) {
			return value * trrna.Rates[index]
		}
	}
	return value
}

type RangeReviewNoticeUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ RangeReviewNoticeModifier = (*RangeReviewNoticeUnitPriceOffsetAdjuster)(nil)

func (r *RangeReviewNoticeUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", r.Weight)
}

func (r *RangeReviewNoticeUnitPriceOffsetAdjuster) Adjust(item *RangeReviewNotice, value float64) float64 {
	return value + item.UnitPrice*r.Weight
}

// RangeReviewNoticeEngine runs the range review notice steps in order and keeps a trace of each.
type RangeReviewNoticeEngine struct {
	Steps   []RangeReviewNoticeModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewNoticeEngine) Evaluate(item *RangeReviewNotice) float64 {
	current := item.WeightedValue()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RangeReviewNoticeEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewNoticeEngine) EvaluateAll(items []*RangeReviewNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRangeReviewNoticeEngine() *RangeReviewNoticeEngine {
	return &RangeReviewNoticeEngine{
		Steps: []RangeReviewNoticeModifier{
			&MinimumRangeReviewNoticeAdjuster{Minimum: 31.0},
			&TieredRangeReviewNoticeAdjuster{
				Bounds: []float64{2064.0, 2288.0, 6311.0},
				Rates:  []float64{0.9, 0.9, 0.87},
			},
			&RangeReviewNoticeUnitPriceOffsetAdjuster{Weight: 0.95},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 81235.1,
	}
}

// RangeReviewNoticeView how screens and exports show a range review notice.
type RangeReviewNoticeView struct {
	Code             string
	Title            string
	LeadTimeDaysText string
	PinnedText       string
	Channel          string
	UpdatedAt        string
	UnitPrice        string
	Maximum          string
	StatusLabel      string
}

func ToRangeReviewNoticeView(item *RangeReviewNotice) *RangeReviewNoticeView {
	return &RangeReviewNoticeView{
		Code:             item.Code,
		Title:            item.Title,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		PinnedText:       fmt.Sprintf("%v", item.Pinned),
		Channel:          item.Channel,
		UpdatedAt:        strconv.Itoa(item.UpdatedAt),
		UnitPrice:        strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Maximum:          strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewNoticeViews(items []*RangeReviewNotice) []*RangeReviewNoticeView {
	views := []*RangeReviewNoticeView{}
	for _, item := range items {
		views = append(views, ToRangeReviewNoticeView(item))
	}
	return views
}

func SumRangeReviewNoticeView(view *RangeReviewNoticeView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedUpdatedAt) + parsedUnitPrice, nil
}

// RangeReviewNoticeManager moves range review notices through their life cycle and keeps a journal of what it
// did.
type RangeReviewNoticeManager struct {
	Store     RangeReviewNoticeStore
	Validator *RangeReviewNoticeValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RangeReviewNoticeEngine
}

func (r *RangeReviewNoticeManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RangeReviewNoticeManager) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review notice %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RangeReviewNoticeStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (r *RangeReviewNoticeManager) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review notice %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RangeReviewNoticeStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (r *RangeReviewNoticeManager) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("range review notice %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RangeReviewNoticeManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewRangeReviewNoticeManager(store RangeReviewNoticeStore, clockValue clock.Clock) *RangeReviewNoticeManager {
	return &RangeReviewNoticeManager{
		Store:     store,
		Validator: DefaultRangeReviewNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRangeReviewNoticeEngine(),
	}
}

func RangeReviewNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeRangeReviewNoticeCode puts a range review notice code in its canonical RRN- form.
func NormalizeRangeReviewNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RRN-") {
		return clean
	}
	return fmt.Sprintf("RRN-%v", strings.ReplaceAll(clean, " ", "-"))
}
