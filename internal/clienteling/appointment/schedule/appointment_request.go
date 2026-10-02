package schedule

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

// AppointmentRequestStatus where a appointment request is in its life cycle.
type AppointmentRequestStatus string

const (
	AppointmentRequestStatusOpen     AppointmentRequestStatus = "open"
	AppointmentRequestStatusInReview AppointmentRequestStatus = "in_review"
	AppointmentRequestStatusResolved AppointmentRequestStatus = "resolved"
	AppointmentRequestStatusReopened AppointmentRequestStatus = "reopened"
	AppointmentRequestStatusArchived AppointmentRequestStatus = "archived"
)

// AppointmentRequest is a appointment request as the appointment team keeps it.
type AppointmentRequest struct {
	Code       string
	Name       string
	BasketSize int
	Region     string
	Retries    int
	Rate       float64
	Active     bool
	PromoCode  string
	Status     AppointmentRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentRequest) IsTerminal() bool {
	switch a.Status {
	case AppointmentRequestStatusArchived:
		return true
	}
	return false
}

func (a *AppointmentRequest) CanMoveTo(next AppointmentRequestStatus) bool {
	switch a.Status {
	case AppointmentRequestStatusOpen:
		switch next {
		case AppointmentRequestStatusInReview:
			return true
		}
		return false
	case AppointmentRequestStatusInReview:
		return next == AppointmentRequestStatusResolved || next == AppointmentRequestStatusArchived
	case AppointmentRequestStatusResolved:
		switch next {
		case AppointmentRequestStatusReopened, AppointmentRequestStatusArchived:
			return true
		}
		return false
	case AppointmentRequestStatusReopened:
		switch next {
		case AppointmentRequestStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (a *AppointmentRequest) MoveTo(next AppointmentRequestStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment request %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AppointmentRequest) Label() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Name)
}

func (a *AppointmentRequest) NetLoad() float64 {
	return math.Round((float64(a.Retries)+a.Rate)*100) / 100
}

func (a *AppointmentRequest) Copy() *AppointmentRequest {
	return &AppointmentRequest{
		Code:       a.Code,
		Name:       a.Name,
		BasketSize: a.BasketSize,
		Region:     a.Region,
		Retries:    a.Retries,
		Rate:       a.Rate,
		Active:     a.Active,
		PromoCode:  a.PromoCode,
		Status:     a.Status,
	}
}

func (a *AppointmentRequest) GroupKey() string {
	return text.Normalize(a.Region)
}

// NewAppointmentRequest starts a appointment request in status open.
func NewAppointmentRequest(code string, name string) *AppointmentRequest {
	return &AppointmentRequest{
		Code:       code,
		Name:       name,
		BasketSize: 0,
		Region:     "",
		Retries:    0,
		Rate:       0.0,
		Active:     false,
		PromoCode:  "",
		Status:     AppointmentRequestStatusOpen,
	}
}

// AppointmentRequestRule is a rule a appointment request must pass. Check returns its problems, or none.
type AppointmentRequestRule interface {
	Check(item *AppointmentRequest) []string
}

type AppointmentRequestRateRangeRule struct {
	Min float64
	Max float64
}

var _ AppointmentRequestRule = (*AppointmentRequestRateRangeRule)(nil)

func (a *AppointmentRequestRateRangeRule) Check(item *AppointmentRequest) []string {
	value := item.Rate
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AppointmentRequestRetriesRangeRule struct {
	Min int
	Max int
}

var _ AppointmentRequestRule = (*AppointmentRequestRetriesRangeRule)(nil)

func (a *AppointmentRequestRetriesRangeRule) Check(item *AppointmentRequest) []string {
	value := item.Retries
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AppointmentRequestRegionLengthRule struct {
	MaxLength int
}

var _ AppointmentRequestRule = (*AppointmentRequestRegionLengthRule)(nil)

func (a *AppointmentRequestRegionLengthRule) Check(item *AppointmentRequest) []string {
	size := len(item.Region)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentRequestRequiredCodeRule struct {
	Message string
}

var _ AppointmentRequestRule = (*AppointmentRequestRequiredCodeRule)(nil)

func (a *AppointmentRequestRequiredCodeRule) Check(item *AppointmentRequest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AppointmentRequestValidator runs every rule of a appointment request.
type AppointmentRequestValidator struct {
	Rules []AppointmentRequestRule
}

func (a *AppointmentRequestValidator) Validate(item *AppointmentRequest) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AppointmentRequestValidator) RequireValid(item *AppointmentRequest) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentRequestValidator) ValidateAll(items []*AppointmentRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentRequestValidator() *AppointmentRequestValidator {
	return &AppointmentRequestValidator{
		Rules: []AppointmentRequestRule{
			&AppointmentRequestRateRangeRule{Min: 1.1, Max: 4541.6},
			&AppointmentRequestRetriesRangeRule{Min: 1000, Max: 86400},
			&AppointmentRequestRegionLengthRule{MaxLength: 3600},
			&AppointmentRequestRequiredCodeRule{Message: "appointment request needs an entry"},
		},
	}
}

// AppointmentRequestStore keeps appointment requests by code.
type AppointmentRequestStore interface {
	Find(code string) (*AppointmentRequest, bool)
	Save(item *AppointmentRequest)
	Remove(code string) bool
	List() []*AppointmentRequest
}

// MemoryAppointmentRequestStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentRequestStore struct {
	Items map[string]*AppointmentRequest
	Order []string
}

var _ AppointmentRequestStore = (*MemoryAppointmentRequestStore)(nil)

func (m *MemoryAppointmentRequestStore) Find(code string) (*AppointmentRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentRequestStore) Save(item *AppointmentRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentRequestStore) Remove(code string) bool {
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

func (m *MemoryAppointmentRequestStore) List() []*AppointmentRequest {
	out := []*AppointmentRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentRequestStore() AppointmentRequestStore {
	return &MemoryAppointmentRequestStore{Items: map[string]*AppointmentRequest{}, Order: []string{}}
}

// CachedAppointmentRequestStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentRequestStore struct {
	Inner  AppointmentRequestStore
	Cache  *cache.TTLCache[*AppointmentRequest]
	Hits   int
	Misses int
}

var _ AppointmentRequestStore = (*CachedAppointmentRequestStore)(nil)

func (c *CachedAppointmentRequestStore) Find(code string) (*AppointmentRequest, bool) {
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

func (c *CachedAppointmentRequestStore) Save(item *AppointmentRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentRequestStore) List() []*AppointmentRequest {
	return c.Inner.List()
}

func NewCachedAppointmentRequestStore(inner AppointmentRequestStore, ttl int, clockValue clock.Clock) AppointmentRequestStore {
	return &CachedAppointmentRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentRequest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentRequestQuery selects appointment requests. Empty fields match all.
type AppointmentRequestQuery struct {
	Region     string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (a *AppointmentRequestQuery) Matches(item *AppointmentRequest) bool {
	if a.Region != "" && text.Normalize(item.Region) != text.Normalize(a.Region) {
		return false
	}
	if item.Retries < a.MinRetries {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentRequestQuery) Apply(items []*AppointmentRequest) []*AppointmentRequest {
	matched := collections.Filter(items, func(candidate *AppointmentRequest) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentRequests(store AppointmentRequestStore, query *AppointmentRequestQuery) []*AppointmentRequest {
	return query.Apply(store.List())
}

// AppointmentRequestView how screens and exports show a appointment request.
type AppointmentRequestView struct {
	Code           string
	Name           string
	BasketSizeText string
	RegionText     string
	Retries        string
	RateText       string
	Active         string
	PromoCode      string
	StatusLabel    string
}

func ToAppointmentRequestView(item *AppointmentRequest) *AppointmentRequestView {
	return &AppointmentRequestView{
		Code:           text.Truncate(item.Code, 120),
		Name:           text.Truncate(item.Name, 64),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		RegionText:     text.Truncate(item.Region, 120),
		Retries:        strconv.Itoa(item.Retries),
		RateText:       strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Active:         fmt.Sprintf("%v", item.Active),
		PromoCode:      item.PromoCode,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentRequestViews(items []*AppointmentRequest) []*AppointmentRequestView {
	views := []*AppointmentRequestView{}
	for _, item := range items {
		views = append(views, ToAppointmentRequestView(item))
	}
	return views
}

func SumAppointmentRequestView(view *AppointmentRequestView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedBasketSize) + float64(parsedRetries) + parsedRate, nil
}

// AppointmentRequestReport totals of appointment requests by region.
type AppointmentRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentRequestReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAppointmentRequestReport(title string, items []*AppointmentRequest, clockValue clock.Clock) *AppointmentRequestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &AppointmentRequestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AppointmentRequestManager moves appointment requests through their life cycle and keeps a journal of what
// it did.
type AppointmentRequestManager struct {
	Store     AppointmentRequestStore
	Validator *AppointmentRequestValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AppointmentRequestManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AppointmentRequestManager) Advance(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment request %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AppointmentRequestStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (a *AppointmentRequestManager) Complete(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment request %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AppointmentRequestStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (a *AppointmentRequestManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAppointmentRequestManager(store AppointmentRequestStore, clockValue clock.Clock) *AppointmentRequestManager {
	return &AppointmentRequestManager{
		Store:     store,
		Validator: DefaultAppointmentRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyAppointmentRequest names the band a appointment request score falls in.
func ClassifyAppointmentRequest(score float64) string {
	if score < 37.7 {
		return "ok"
	}
	if score < 91.2 {
		return "critical"
	}
	return "low"
}

func AppointmentRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// ProbeAppointmentRequest runs the default retry policy against a probe that succeeds late.
func ProbeAppointmentRequest() int {
	policy := retry.DefaultPolicy("appointment-request")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
