package snapshot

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

// ClickReserveRequestStatus where a click reserve request is in its life cycle.
type ClickReserveRequestStatus string

const (
	ClickReserveRequestStatusCreated   ClickReserveRequestStatus = "created"
	ClickReserveRequestStatusValidated ClickReserveRequestStatus = "validated"
	ClickReserveRequestStatusPublished ClickReserveRequestStatus = "published"
	ClickReserveRequestStatusRetired   ClickReserveRequestStatus = "retired"
)

// ClickReserveRequest is one click reserve request, with what the planners need to act on it.
type ClickReserveRequest struct {
	Code        string
	Name        string
	Region      string
	WindowDays  int
	BasketSize  int
	Maximum     float64
	Description string
	Status      ClickReserveRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveRequest) IsTerminal() bool {
	switch c.Status {
	case ClickReserveRequestStatusRetired:
		return true
	}
	return false
}

func (c *ClickReserveRequest) CanMoveTo(next ClickReserveRequestStatus) bool {
	switch c.Status {
	case ClickReserveRequestStatusCreated:
		return next == ClickReserveRequestStatusValidated
	case ClickReserveRequestStatusValidated:
		switch next {
		case ClickReserveRequestStatusPublished, ClickReserveRequestStatusRetired:
			return true
		}
		return false
	case ClickReserveRequestStatusPublished:
		switch next {
		case ClickReserveRequestStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *ClickReserveRequest) MoveTo(next ClickReserveRequestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve request %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClickReserveRequest) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *ClickReserveRequest) WeightedLoad() float64 {
	return math.Round((float64(c.WindowDays)-c.Maximum)*100) / 100
}

func (c *ClickReserveRequest) Copy() *ClickReserveRequest {
	return &ClickReserveRequest{
		Code:        c.Code,
		Name:        c.Name,
		Region:      c.Region,
		WindowDays:  c.WindowDays,
		BasketSize:  c.BasketSize,
		Maximum:     c.Maximum,
		Description: c.Description,
		Status:      c.Status,
	}
}

func (c *ClickReserveRequest) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewClickReserveRequest starts a click reserve request in status created.
func NewClickReserveRequest(code string, name string) *ClickReserveRequest {
	return &ClickReserveRequest{
		Code:        code,
		Name:        name,
		Region:      "",
		WindowDays:  0,
		BasketSize:  0,
		Maximum:     0.0,
		Description: "",
		Status:      ClickReserveRequestStatusCreated,
	}
}

// ClickReserveRequestRule is a rule a click reserve request must pass. Check returns its problems, or none.
type ClickReserveRequestRule interface {
	Check(item *ClickReserveRequest) []string
}

type ClickReserveRequestWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ ClickReserveRequestRule = (*ClickReserveRequestWindowDaysRangeRule)(nil)

func (c *ClickReserveRequestWindowDaysRangeRule) Check(item *ClickReserveRequest) []string {
	value := item.WindowDays
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClickReserveRequestRegionLengthRule struct {
	MaxLength int
}

var _ ClickReserveRequestRule = (*ClickReserveRequestRegionLengthRule)(nil)

func (c *ClickReserveRequestRegionLengthRule) Check(item *ClickReserveRequest) []string {
	size := len(item.Region)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveRequestRequiredNameRule struct {
	Message string
}

var _ ClickReserveRequestRule = (*ClickReserveRequestRequiredNameRule)(nil)

func (c *ClickReserveRequestRequiredNameRule) Check(item *ClickReserveRequest) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveRequestAllowedRegionRule struct {
	Allowed []string
}

var _ ClickReserveRequestRule = (*ClickReserveRequestAllowedRegionRule)(nil)

func (c *ClickReserveRequestAllowedRegionRule) Check(item *ClickReserveRequest) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is stale", item.Region)}
	}
	return []string{}
}

type ClickReserveRequestCodePrefixRule struct {
	Prefix string
}

var _ ClickReserveRequestRule = (*ClickReserveRequestCodePrefixRule)(nil)

func (c *ClickReserveRequestCodePrefixRule) Check(item *ClickReserveRequest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ClickReserveRequestMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ ClickReserveRequestRule = (*ClickReserveRequestMaximumRangeRule)(nil)

func (c *ClickReserveRequestMaximumRangeRule) Check(item *ClickReserveRequest) []string {
	value := item.Maximum
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// ClickReserveRequestValidator runs every rule of a click reserve request.
type ClickReserveRequestValidator struct {
	Rules []ClickReserveRequestRule
}

func (c *ClickReserveRequestValidator) Validate(item *ClickReserveRequest) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClickReserveRequestValidator) RequireValid(item *ClickReserveRequest) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveRequestValidator) ValidateAll(items []*ClickReserveRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveRequestValidator() *ClickReserveRequestValidator {
	return &ClickReserveRequestValidator{
		Rules: []ClickReserveRequestRule{
			&ClickReserveRequestWindowDaysRangeRule{Min: 255, Max: 1000},
			&ClickReserveRequestRegionLengthRule{MaxLength: 1000},
			&ClickReserveRequestRequiredNameRule{Message: "click reserve request needs a value"},
			&ClickReserveRequestAllowedRegionRule{Allowed: []string{"adaptive"}},
			&ClickReserveRequestCodePrefixRule{Prefix: "Q"},
			&ClickReserveRequestMaximumRangeRule{Min: 5.5, Max: 2258.8},
		},
	}
}

// ClickReserveRequestStore keeps click reserve requests by code.
type ClickReserveRequestStore interface {
	Find(code string) (*ClickReserveRequest, bool)
	Save(item *ClickReserveRequest)
	Remove(code string) bool
	List() []*ClickReserveRequest
}

// MemoryClickReserveRequestStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveRequestStore struct {
	Items map[string]*ClickReserveRequest
	Order []string
}

var _ ClickReserveRequestStore = (*MemoryClickReserveRequestStore)(nil)

func (m *MemoryClickReserveRequestStore) Find(code string) (*ClickReserveRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveRequestStore) Save(item *ClickReserveRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveRequestStore) Remove(code string) bool {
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

func (m *MemoryClickReserveRequestStore) List() []*ClickReserveRequest {
	out := []*ClickReserveRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveRequestStore() ClickReserveRequestStore {
	return &MemoryClickReserveRequestStore{Items: map[string]*ClickReserveRequest{}, Order: []string{}}
}

// CachedClickReserveRequestStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveRequestStore struct {
	Inner  ClickReserveRequestStore
	Cache  *cache.TTLCache[*ClickReserveRequest]
	Hits   int
	Misses int
}

var _ ClickReserveRequestStore = (*CachedClickReserveRequestStore)(nil)

func (c *CachedClickReserveRequestStore) Find(code string) (*ClickReserveRequest, bool) {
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

func (c *CachedClickReserveRequestStore) Save(item *ClickReserveRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveRequestStore) List() []*ClickReserveRequest {
	return c.Inner.List()
}

func NewCachedClickReserveRequestStore(inner ClickReserveRequestStore, ttl int, clockValue clock.Clock) ClickReserveRequestStore {
	return &CachedClickReserveRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveRequest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveRequestQuery selects click reserve requests. Empty fields match all.
type ClickReserveRequestQuery struct {
	Region        string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (c *ClickReserveRequestQuery) Matches(item *ClickReserveRequest) bool {
	if c.Region != "" && text.Normalize(item.Region) != text.Normalize(c.Region) {
		return false
	}
	if item.BasketSize < c.MinBasketSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveRequestQuery) Apply(items []*ClickReserveRequest) []*ClickReserveRequest {
	matched := collections.Filter(items, func(candidate *ClickReserveRequest) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveRequests(store ClickReserveRequestStore, query *ClickReserveRequestQuery) []*ClickReserveRequest {
	return query.Apply(store.List())
}

// ClickReserveRequestView how screens and exports show a click reserve request.
type ClickReserveRequestView struct {
	CodeText        string
	Name            string
	Region          string
	WindowDays      string
	BasketSize      string
	MaximumText     string
	DescriptionText string
	StatusLabel     string
}

func ToClickReserveRequestView(item *ClickReserveRequest) *ClickReserveRequestView {
	return &ClickReserveRequestView{
		CodeText:        item.Code,
		Name:            item.Name,
		Region:          text.Truncate(item.Region, 80),
		WindowDays:      strconv.Itoa(item.WindowDays),
		BasketSize:      strconv.Itoa(item.BasketSize),
		MaximumText:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		DescriptionText: item.Description,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToClickReserveRequestViews(items []*ClickReserveRequest) []*ClickReserveRequestView {
	views := []*ClickReserveRequestView{}
	for _, item := range items {
		views = append(views, ToClickReserveRequestView(item))
	}
	return views
}

func SumClickReserveRequestView(view *ClickReserveRequestView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedBasketSize) + parsedMaximum, nil
}

// ClickReserveRequestWorkflow moves click reserve requests through their life cycle and keeps a journal of
// what it did.
type ClickReserveRequestWorkflow struct {
	Store     ClickReserveRequestStore
	Validator *ClickReserveRequestValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ClickReserveRequestWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClickReserveRequestWorkflow) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve request %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClickReserveRequestStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *ClickReserveRequestWorkflow) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve request %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClickReserveRequestStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *ClickReserveRequestWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewClickReserveRequestWorkflow(store ClickReserveRequestStore, clockValue clock.Clock) *ClickReserveRequestWorkflow {
	return &ClickReserveRequestWorkflow{
		Store:     store,
		Validator: DefaultClickReserveRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ClickReserveRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func ClickReserveRequestBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeClickReserveRequestCode puts a click reserve request code in its canonical CRR- form.
func NormalizeClickReserveRequestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CRR-") {
		return clean
	}
	return fmt.Sprintf("CRR-%v", strings.ReplaceAll(clean, " ", "-"))
}
