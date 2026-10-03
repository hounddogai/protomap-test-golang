package window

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// EndlessAisleEstimateStatus where a endless aisle estimate is in its life cycle.
type EndlessAisleEstimateStatus string

const (
	EndlessAisleEstimateStatusCreated   EndlessAisleEstimateStatus = "created"
	EndlessAisleEstimateStatusValidated EndlessAisleEstimateStatus = "validated"
	EndlessAisleEstimateStatusPublished EndlessAisleEstimateStatus = "published"
	EndlessAisleEstimateStatusRetired   EndlessAisleEstimateStatus = "retired"
)

// EndlessAisleEstimate is the record of a endless aisle estimate and its current status.
type EndlessAisleEstimate struct {
	Code       string
	Label      string
	Quantity   int
	Priority   int
	FloorValue float64
	Timezone   string
	EndsAt     int
	Status     EndlessAisleEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleEstimate) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleEstimateStatusRetired:
		return true
	}
	return false
}

func (e *EndlessAisleEstimate) CanMoveTo(next EndlessAisleEstimateStatus) bool {
	switch e.Status {
	case EndlessAisleEstimateStatusCreated:
		return next == EndlessAisleEstimateStatusValidated || next == EndlessAisleEstimateStatusRetired
	case EndlessAisleEstimateStatusValidated:
		return next == EndlessAisleEstimateStatusPublished || next == EndlessAisleEstimateStatusRetired
	case EndlessAisleEstimateStatusPublished:
		switch next {
		case EndlessAisleEstimateStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleEstimate) MoveTo(next EndlessAisleEstimateStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle estimate %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.EndsAt = int(time.Now().Unix())
	return nil
}

func (e *EndlessAisleEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Label)
}

func (e *EndlessAisleEstimate) WeightedExposure() float64 {
	return math.Round((float64(e.Priority)-e.FloorValue)*100) / 100
}

func (e *EndlessAisleEstimate) Copy() *EndlessAisleEstimate {
	return &EndlessAisleEstimate{
		Code:       e.Code,
		Label:      e.Label,
		Quantity:   e.Quantity,
		Priority:   e.Priority,
		FloorValue: e.FloorValue,
		Timezone:   e.Timezone,
		EndsAt:     e.EndsAt,
		Status:     e.Status,
	}
}

func (e *EndlessAisleEstimate) GroupKey() string {
	return text.Normalize(e.Label)
}

// NewEndlessAisleEstimate starts a endless aisle estimate in status created.
func NewEndlessAisleEstimate(code string, label string) *EndlessAisleEstimate {
	return &EndlessAisleEstimate{
		Code:       code,
		Label:      label,
		Quantity:   0,
		Priority:   0,
		FloorValue: 0.0,
		Timezone:   "",
		EndsAt:     0,
		Status:     EndlessAisleEstimateStatusCreated,
	}
}

// EndlessAisleEstimateRule is a rule a endless aisle estimate must pass. Check returns its problems, or none.
type EndlessAisleEstimateRule interface {
	Check(item *EndlessAisleEstimate) []string
}

type EndlessAisleEstimatePriorityRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleEstimateRule = (*EndlessAisleEstimatePriorityRangeRule)(nil)

func (e *EndlessAisleEstimatePriorityRangeRule) Check(item *EndlessAisleEstimate) []string {
	value := item.Priority
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, e.Max))
	}
	return problems
}

type EndlessAisleEstimateAllowedLabelRule struct {
	Allowed []string
}

var _ EndlessAisleEstimateRule = (*EndlessAisleEstimateAllowedLabelRule)(nil)

func (e *EndlessAisleEstimateAllowedLabelRule) Check(item *EndlessAisleEstimate) []string {
	if len(e.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(e.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is below minimum", item.Label)}
	}
	return []string{}
}

type EndlessAisleEstimateLabelLengthRule struct {
	MaxLength int
}

var _ EndlessAisleEstimateRule = (*EndlessAisleEstimateLabelLengthRule)(nil)

func (e *EndlessAisleEstimateLabelLengthRule) Check(item *EndlessAisleEstimate) []string {
	size := len(item.Label)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleEstimateRequiredCodeRule struct {
	Message string
}

var _ EndlessAisleEstimateRule = (*EndlessAisleEstimateRequiredCodeRule)(nil)

func (e *EndlessAisleEstimateRequiredCodeRule) Check(item *EndlessAisleEstimate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleEstimateCodePrefixRule struct {
	Prefix string
}

var _ EndlessAisleEstimateRule = (*EndlessAisleEstimateCodePrefixRule)(nil)

func (e *EndlessAisleEstimateCodePrefixRule) Check(item *EndlessAisleEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

type EndlessAisleEstimateEndsAtRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleEstimateRule = (*EndlessAisleEstimateEndsAtRangeRule)(nil)

func (e *EndlessAisleEstimateEndsAtRangeRule) Check(item *EndlessAisleEstimate) []string {
	value := item.EndsAt
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, e.Max))
	}
	return problems
}

// EndlessAisleEstimateValidator runs every rule of a endless aisle estimate.
type EndlessAisleEstimateValidator struct {
	Rules []EndlessAisleEstimateRule
}

func (e *EndlessAisleEstimateValidator) Validate(item *EndlessAisleEstimate) []string {
	problems := []string{}
	for _, rule := range e.Rules {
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

func (e *EndlessAisleEstimateValidator) RequireValid(item *EndlessAisleEstimate) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleEstimateValidator) ValidateAll(items []*EndlessAisleEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleEstimateValidator() *EndlessAisleEstimateValidator {
	return &EndlessAisleEstimateValidator{
		Rules: []EndlessAisleEstimateRule{
			&EndlessAisleEstimatePriorityRangeRule{Min: 16, Max: 86400},
			&EndlessAisleEstimateAllowedLabelRule{Allowed: []string{"fallback"}},
			&EndlessAisleEstimateLabelLengthRule{MaxLength: 64},
			&EndlessAisleEstimateRequiredCodeRule{Message: "endless aisle estimate needs an entry"},
			&EndlessAisleEstimateCodePrefixRule{Prefix: "OPS"},
			&EndlessAisleEstimateEndsAtRangeRule{Min: 64, Max: 120},
		},
	}
}

// EndlessAisleEstimateStore keeps endless aisle estimates by code.
type EndlessAisleEstimateStore interface {
	Find(code string) (*EndlessAisleEstimate, bool)
	Save(item *EndlessAisleEstimate)
	Remove(code string) bool
	List() []*EndlessAisleEstimate
}

// MemoryEndlessAisleEstimateStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleEstimateStore struct {
	Items map[string]*EndlessAisleEstimate
	Order []string
}

var _ EndlessAisleEstimateStore = (*MemoryEndlessAisleEstimateStore)(nil)

func (m *MemoryEndlessAisleEstimateStore) Find(code string) (*EndlessAisleEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleEstimateStore) Save(item *EndlessAisleEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleEstimateStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleEstimateStore) List() []*EndlessAisleEstimate {
	out := []*EndlessAisleEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleEstimateStore() EndlessAisleEstimateStore {
	return &MemoryEndlessAisleEstimateStore{Items: map[string]*EndlessAisleEstimate{}, Order: []string{}}
}

// CachedEndlessAisleEstimateStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleEstimateStore struct {
	Inner  EndlessAisleEstimateStore
	Cache  *cache.TTLCache[*EndlessAisleEstimate]
	Hits   int
	Misses int
}

var _ EndlessAisleEstimateStore = (*CachedEndlessAisleEstimateStore)(nil)

func (c *CachedEndlessAisleEstimateStore) Find(code string) (*EndlessAisleEstimate, bool) {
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

func (c *CachedEndlessAisleEstimateStore) Save(item *EndlessAisleEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleEstimateStore) List() []*EndlessAisleEstimate {
	return c.Inner.List()
}

func NewCachedEndlessAisleEstimateStore(inner EndlessAisleEstimateStore, ttl int, clockValue clock.Clock) EndlessAisleEstimateStore {
	return &CachedEndlessAisleEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleEstimate](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleEstimateQuery selects endless aisle estimates. Empty fields match all.
type EndlessAisleEstimateQuery struct {
	Label     string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (e *EndlessAisleEstimateQuery) Matches(item *EndlessAisleEstimate) bool {
	if e.Label != "" && text.Normalize(item.Label) != text.Normalize(e.Label) {
		return false
	}
	if item.EndsAt < e.MinEndsAt {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleEstimateQuery) Apply(items []*EndlessAisleEstimate) []*EndlessAisleEstimate {
	matched := collections.Filter(items, func(candidate *EndlessAisleEstimate) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleEstimates(store EndlessAisleEstimateStore, query *EndlessAisleEstimateQuery) []*EndlessAisleEstimate {
	return query.Apply(store.List())
}

// EndlessAisleEstimateView how screens and exports show a endless aisle estimate.
type EndlessAisleEstimateView struct {
	Code           string
	LabelText      string
	Quantity       string
	Priority       string
	FloorValueText string
	TimezoneText   string
	EndsAt         string
	StatusLabel    string
}

func ToEndlessAisleEstimateView(item *EndlessAisleEstimate) *EndlessAisleEstimateView {
	return &EndlessAisleEstimateView{
		Code:           item.Code,
		LabelText:      item.Label,
		Quantity:       strconv.Itoa(item.Quantity),
		Priority:       strconv.Itoa(item.Priority),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		TimezoneText:   text.Truncate(item.Timezone, 80),
		EndsAt:         strconv.Itoa(item.EndsAt),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleEstimateViews(items []*EndlessAisleEstimate) []*EndlessAisleEstimateView {
	views := []*EndlessAisleEstimateView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleEstimateView(item))
	}
	return views
}

func SumEndlessAisleEstimateView(view *EndlessAisleEstimateView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedQuantity) + float64(parsedPriority) + parsedFloorValue, nil
}

// EndlessAisleEstimateDesk moves endless aisle estimates through their life cycle and keeps a journal of what
// it did.
type EndlessAisleEstimateDesk struct {
	Store     EndlessAisleEstimateStore
	Validator *EndlessAisleEstimateValidator
	Clock     clock.Clock
	Journal   []string
}

func (e *EndlessAisleEstimateDesk) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAisleEstimateDesk) Advance(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle estimate %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAisleEstimateStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (e *EndlessAisleEstimateDesk) Finish(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle estimate %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAisleEstimateStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (e *EndlessAisleEstimateDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewEndlessAisleEstimateDesk(store EndlessAisleEstimateStore, clockValue clock.Clock) *EndlessAisleEstimateDesk {
	return &EndlessAisleEstimateDesk{
		Store:     store,
		Validator: DefaultEndlessAisleEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeEndlessAisleEstimate runs the default retry policy against a probe that succeeds late.
func ProbeEndlessAisleEstimate() int {
	policy := retry.DefaultPolicy("endless-aisle-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeEndlessAisleEstimateCode puts a endless aisle estimate code in its canonical EAE- form.
func NormalizeEndlessAisleEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "EAE-") {
		return clean
	}
	return fmt.Sprintf("EAE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func EndlessAisleEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ClassifyEndlessAisleEstimate names the band a endless aisle estimate score falls in.
func ClassifyEndlessAisleEstimate(score float64) string {
	if score < 72.6 {
		return "watch"
	}
	if score < 80.0 {
		return "medium"
	}
	return "high"
}
