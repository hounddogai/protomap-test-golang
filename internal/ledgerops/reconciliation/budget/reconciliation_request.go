package budget

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationRequestStatus where a reconciliation request is in its life cycle.
type ReconciliationRequestStatus string

const (
	ReconciliationRequestStatusNew     ReconciliationRequestStatus = "new"
	ReconciliationRequestStatusQueued  ReconciliationRequestStatus = "queued"
	ReconciliationRequestStatusRunning ReconciliationRequestStatus = "running"
	ReconciliationRequestStatusDone    ReconciliationRequestStatus = "done"
	ReconciliationRequestStatusFailed  ReconciliationRequestStatus = "failed"
)

// ReconciliationRequest is one reconciliation request, with what the planners need to act on it.
type ReconciliationRequest struct {
	Code       string
	Label      string
	MarginRate float64
	Tags       []string
	Reviewer   string
	Rate       float64
	Phone      string
	Source     string
	GraceDays  int
	BasketSize int
	Status     ReconciliationRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationRequest) IsTerminal() bool {
	switch r.Status {
	case ReconciliationRequestStatusFailed:
		return true
	}
	return false
}

func (r *ReconciliationRequest) CanMoveTo(next ReconciliationRequestStatus) bool {
	switch r.Status {
	case ReconciliationRequestStatusNew:
		return next == ReconciliationRequestStatusQueued || next == ReconciliationRequestStatusFailed
	case ReconciliationRequestStatusQueued:
		switch next {
		case ReconciliationRequestStatusRunning, ReconciliationRequestStatusDone:
			return true
		}
		return false
	case ReconciliationRequestStatusRunning:
		return next == ReconciliationRequestStatusDone || next == ReconciliationRequestStatusFailed
	case ReconciliationRequestStatusDone:
		return next == ReconciliationRequestStatusFailed
	}
	return false
}

func (r *ReconciliationRequest) MoveTo(next ReconciliationRequestStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation request %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *ReconciliationRequest) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Label)
}

func (r *ReconciliationRequest) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *ReconciliationRequest) ProjectedExposure() float64 {
	return math.Round(r.MarginRate*float64(r.GraceDays)*100) / 100
}

func (r *ReconciliationRequest) Copy() *ReconciliationRequest {
	return &ReconciliationRequest{
		Code:       r.Code,
		Label:      r.Label,
		MarginRate: r.MarginRate,
		Tags:       r.Tags,
		Reviewer:   r.Reviewer,
		Rate:       r.Rate,
		Phone:      r.Phone,
		Source:     r.Source,
		GraceDays:  r.GraceDays,
		BasketSize: r.BasketSize,
		Status:     r.Status,
	}
}

func (r *ReconciliationRequest) GroupKey() string {
	return text.Normalize(r.Source)
}

// NewReconciliationRequest starts a reconciliation request in status new.
func NewReconciliationRequest(code string, label string) *ReconciliationRequest {
	return &ReconciliationRequest{
		Code:       code,
		Label:      label,
		MarginRate: 0.0,
		Tags:       []string{},
		Reviewer:   "",
		Rate:       0.0,
		Phone:      "",
		Source:     "",
		GraceDays:  0,
		BasketSize: 0,
		Status:     ReconciliationRequestStatusNew,
	}
}

// ReconciliationRequestRule is a rule a reconciliation request must pass. Check returns its problems, or
// none.
type ReconciliationRequestRule interface {
	Check(item *ReconciliationRequest) []string
}

type ReconciliationRequestMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ReconciliationRequestRule = (*ReconciliationRequestMarginRateRangeRule)(nil)

func (r *ReconciliationRequestMarginRateRangeRule) Check(item *ReconciliationRequest) []string {
	value := item.MarginRate
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type ReconciliationRequestRateRangeRule struct {
	Min float64
	Max float64
}

var _ ReconciliationRequestRule = (*ReconciliationRequestRateRangeRule)(nil)

func (r *ReconciliationRequestRateRangeRule) Check(item *ReconciliationRequest) []string {
	value := item.Rate
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, r.Max))
	}
	return problems
}

type ReconciliationRequestAllowedCodeRule struct {
	Allowed []string
}

var _ ReconciliationRequestRule = (*ReconciliationRequestAllowedCodeRule)(nil)

func (r *ReconciliationRequestAllowedCodeRule) Check(item *ReconciliationRequest) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

type ReconciliationRequestLabelLengthRule struct {
	MaxLength int
}

var _ ReconciliationRequestRule = (*ReconciliationRequestLabelLengthRule)(nil)

func (r *ReconciliationRequestLabelLengthRule) Check(item *ReconciliationRequest) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationRequestCodeLengthRule struct {
	MaxLength int
}

var _ ReconciliationRequestRule = (*ReconciliationRequestCodeLengthRule)(nil)

func (r *ReconciliationRequestCodeLengthRule) Check(item *ReconciliationRequest) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationRequestRequiredCodeRule struct {
	Message string
}

var _ ReconciliationRequestRule = (*ReconciliationRequestRequiredCodeRule)(nil)

func (r *ReconciliationRequestRequiredCodeRule) Check(item *ReconciliationRequest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// ReconciliationRequestValidator runs every rule of a reconciliation request.
type ReconciliationRequestValidator struct {
	Rules []ReconciliationRequestRule
}

func (r *ReconciliationRequestValidator) Validate(item *ReconciliationRequest) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *ReconciliationRequestValidator) RequireValid(item *ReconciliationRequest) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationRequestValidator) ValidateAll(items []*ReconciliationRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationRequestValidator() *ReconciliationRequestValidator {
	return &ReconciliationRequestValidator{
		Rules: []ReconciliationRequestRule{
			&ReconciliationRequestMarginRateRangeRule{Min: 8.4, Max: 3014.3},
			&ReconciliationRequestRateRangeRule{Min: 2.6, Max: 3346.6},
			&ReconciliationRequestAllowedCodeRule{Allowed: []string{"adaptive", "global"}},
			&ReconciliationRequestLabelLengthRule{MaxLength: 64},
			&ReconciliationRequestCodeLengthRule{MaxLength: 120},
			&ReconciliationRequestRequiredCodeRule{Message: "reconciliation request needs a value"},
		},
	}
}

// ReconciliationRequestStore keeps reconciliation requests by code.
type ReconciliationRequestStore interface {
	Find(code string) (*ReconciliationRequest, bool)
	Save(item *ReconciliationRequest)
	Remove(code string) bool
	List() []*ReconciliationRequest
}

// MemoryReconciliationRequestStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationRequestStore struct {
	Items map[string]*ReconciliationRequest
	Order []string
}

var _ ReconciliationRequestStore = (*MemoryReconciliationRequestStore)(nil)

func (m *MemoryReconciliationRequestStore) Find(code string) (*ReconciliationRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationRequestStore) Save(item *ReconciliationRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationRequestStore) Remove(code string) bool {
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

func (m *MemoryReconciliationRequestStore) List() []*ReconciliationRequest {
	out := []*ReconciliationRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationRequestStore() ReconciliationRequestStore {
	return &MemoryReconciliationRequestStore{Items: map[string]*ReconciliationRequest{}, Order: []string{}}
}

// CachedReconciliationRequestStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationRequestStore struct {
	Inner  ReconciliationRequestStore
	Cache  *cache.TTLCache[*ReconciliationRequest]
	Hits   int
	Misses int
}

var _ ReconciliationRequestStore = (*CachedReconciliationRequestStore)(nil)

func (c *CachedReconciliationRequestStore) Find(code string) (*ReconciliationRequest, bool) {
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

func (c *CachedReconciliationRequestStore) Save(item *ReconciliationRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationRequestStore) List() []*ReconciliationRequest {
	return c.Inner.List()
}

func NewCachedReconciliationRequestStore(inner ReconciliationRequestStore, ttl int, clockValue clock.Clock) ReconciliationRequestStore {
	return &CachedReconciliationRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationRequest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationRequestQuery selects reconciliation requests. Empty fields match all.
type ReconciliationRequestQuery struct {
	Source   string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (r *ReconciliationRequestQuery) Matches(item *ReconciliationRequest) bool {
	if r.Source != "" && text.Normalize(item.Source) != text.Normalize(r.Source) {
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

func (r *ReconciliationRequestQuery) Apply(items []*ReconciliationRequest) []*ReconciliationRequest {
	matched := collections.Filter(items, func(candidate *ReconciliationRequest) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationRequests(store ReconciliationRequestStore, query *ReconciliationRequestQuery) []*ReconciliationRequest {
	return query.Apply(store.List())
}

// ReconciliationRequestView how screens and exports show a reconciliation request.
type ReconciliationRequestView struct {
	Code          string
	LabelText     string
	MarginRate    string
	Reviewer      string
	Rate          string
	Phone         string
	Source        string
	GraceDaysText string
	BasketSize    string
	StatusLabel   string
}

func ToReconciliationRequestView(item *ReconciliationRequest) *ReconciliationRequestView {
	return &ReconciliationRequestView{
		Code:          item.Code,
		LabelText:     item.Label,
		MarginRate:    strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Reviewer:      text.Truncate(item.Reviewer, 40),
		Rate:          strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Phone:         item.Phone,
		Source:        item.Source,
		GraceDaysText: strconv.Itoa(item.GraceDays),
		BasketSize:    strconv.Itoa(item.BasketSize),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationRequestViews(items []*ReconciliationRequest) []*ReconciliationRequestView {
	views := []*ReconciliationRequestView{}
	for _, item := range items {
		views = append(views, ToReconciliationRequestView(item))
	}
	return views
}

func SumReconciliationRequestView(view *ReconciliationRequestView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return parsedMarginRate + parsedRate + float64(parsedGraceDays), nil
}

// ReconciliationRequestReport totals of reconciliation requests by source.
type ReconciliationRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *ReconciliationRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *ReconciliationRequestReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildReconciliationRequestReport(title string, items []*ReconciliationRequest, clockValue clock.Clock) *ReconciliationRequestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedExposure()
		counts[key] += 1
	}
	return &ReconciliationRequestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ReconciliationRequestService moves reconciliation requests through their life cycle and keeps a journal of
// what it did.
type ReconciliationRequestService struct {
	Store     ReconciliationRequestStore
	Validator *ReconciliationRequestValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *ReconciliationRequestService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationRequestService) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation request %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationRequestStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (r *ReconciliationRequestService) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation request %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationRequestStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (r *ReconciliationRequestService) Audit(cutoff int) int {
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

func NewReconciliationRequestService(store ReconciliationRequestStore, clockValue clock.Clock) *ReconciliationRequestService {
	return &ReconciliationRequestService{
		Store:     store,
		Validator: DefaultReconciliationRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ReconciliationRequestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.87
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ReconciliationRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// ProbeReconciliationRequest runs the default retry policy against a probe that succeeds late.
func ProbeReconciliationRequest() int {
	policy := retry.DefaultPolicy("reconciliation-request")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
