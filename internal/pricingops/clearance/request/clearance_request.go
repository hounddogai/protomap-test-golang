// Package request holds the clearance request records of pricingops's clearance work, and the rules, stores,
// and calculations around them.
package request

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceRequestStatus where a clearance request is in its life cycle.
type ClearanceRequestStatus string

const (
	ClearanceRequestStatusRequested ClearanceRequestStatus = "requested"
	ClearanceRequestStatusGranted   ClearanceRequestStatus = "granted"
	ClearanceRequestStatusRevoked   ClearanceRequestStatus = "revoked"
	ClearanceRequestStatusExpired   ClearanceRequestStatus = "expired"
)

// ClearanceRequest is the record of a clearance request and its current status.
type ClearanceRequest struct {
	Code       string
	Title      string
	Phone      string
	Attributes map[string]string
	VendorID   string
	Quantity   int
	Status     ClearanceRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceRequest) IsTerminal() bool {
	switch c.Status {
	case ClearanceRequestStatusExpired:
		return true
	}
	return false
}

func (c *ClearanceRequest) CanMoveTo(next ClearanceRequestStatus) bool {
	switch c.Status {
	case ClearanceRequestStatusRequested:
		switch next {
		case ClearanceRequestStatusGranted, ClearanceRequestStatusRevoked:
			return true
		}
		return false
	case ClearanceRequestStatusGranted:
		switch next {
		case ClearanceRequestStatusRevoked:
			return true
		}
		return false
	case ClearanceRequestStatusRevoked:
		switch next {
		case ClearanceRequestStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *ClearanceRequest) MoveTo(next ClearanceRequestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance request %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceRequest) Label() string {
	return fmt.Sprintf("%v %v", "clearance request", c.Code)
}

func (c *ClearanceRequest) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *ClearanceRequest) MeasuredValue() float64 {
	return float64(c.Quantity)
}

func (c *ClearanceRequest) Copy() *ClearanceRequest {
	return &ClearanceRequest{
		Code:       c.Code,
		Title:      c.Title,
		Phone:      c.Phone,
		Attributes: c.Attributes,
		VendorID:   c.VendorID,
		Quantity:   c.Quantity,
		Status:     c.Status,
	}
}

func (c *ClearanceRequest) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewClearanceRequest starts a clearance request in status requested.
func NewClearanceRequest(code string, title string) *ClearanceRequest {
	return &ClearanceRequest{
		Code:       code,
		Title:      title,
		Phone:      "",
		Attributes: map[string]string{},
		VendorID:   "",
		Quantity:   0,
		Status:     ClearanceRequestStatusRequested,
	}
}

// ClearanceRequestRule is a rule a clearance request must pass. Check returns its problems, or none.
type ClearanceRequestRule interface {
	Check(item *ClearanceRequest) []string
}

type ClearanceRequestQuantityRangeRule struct {
	Min int
	Max int
}

var _ ClearanceRequestRule = (*ClearanceRequestQuantityRangeRule)(nil)

func (c *ClearanceRequestQuantityRangeRule) Check(item *ClearanceRequest) []string {
	value := item.Quantity
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClearanceRequestRequiredCodeRule struct {
	Message string
}

var _ ClearanceRequestRule = (*ClearanceRequestRequiredCodeRule)(nil)

func (c *ClearanceRequestRequiredCodeRule) Check(item *ClearanceRequest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceRequestVendorIDLengthRule struct {
	MaxLength int
}

var _ ClearanceRequestRule = (*ClearanceRequestVendorIDLengthRule)(nil)

func (c *ClearanceRequestVendorIDLengthRule) Check(item *ClearanceRequest) []string {
	size := len(item.VendorID)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceRequestRequiredPhoneRule struct {
	Message string
}

var _ ClearanceRequestRule = (*ClearanceRequestRequiredPhoneRule)(nil)

func (c *ClearanceRequestRequiredPhoneRule) Check(item *ClearanceRequest) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceRequestAllowedCodeRule struct {
	Allowed []string
}

var _ ClearanceRequestRule = (*ClearanceRequestAllowedCodeRule)(nil)

func (c *ClearanceRequestAllowedCodeRule) Check(item *ClearanceRequest) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

// ClearanceRequestValidator runs every rule of a clearance request.
type ClearanceRequestValidator struct {
	Rules []ClearanceRequestRule
}

func (c *ClearanceRequestValidator) Validate(item *ClearanceRequest) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClearanceRequestValidator) RequireValid(item *ClearanceRequest) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceRequestValidator) ValidateAll(items []*ClearanceRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceRequestValidator() *ClearanceRequestValidator {
	return &ClearanceRequestValidator{
		Rules: []ClearanceRequestRule{
			&ClearanceRequestQuantityRangeRule{Min: 1000, Max: 86400},
			&ClearanceRequestRequiredCodeRule{Message: "clearance request needs an entry"},
			&ClearanceRequestVendorIDLengthRule{MaxLength: 3600},
			&ClearanceRequestRequiredPhoneRule{Message: "clearance request needs this field"},
			&ClearanceRequestAllowedCodeRule{Allowed: []string{}},
		},
	}
}

// ClearanceRequestStore keeps clearance requests by code.
type ClearanceRequestStore interface {
	Find(code string) (*ClearanceRequest, bool)
	Save(item *ClearanceRequest)
	Remove(code string) bool
	List() []*ClearanceRequest
}

// MemoryClearanceRequestStore keeps records in memory, in the order they were first saved.
type MemoryClearanceRequestStore struct {
	Items map[string]*ClearanceRequest
	Order []string
}

var _ ClearanceRequestStore = (*MemoryClearanceRequestStore)(nil)

func (m *MemoryClearanceRequestStore) Find(code string) (*ClearanceRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearanceRequestStore) Save(item *ClearanceRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearanceRequestStore) Remove(code string) bool {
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

func (m *MemoryClearanceRequestStore) List() []*ClearanceRequest {
	out := []*ClearanceRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearanceRequestStore() ClearanceRequestStore {
	return &MemoryClearanceRequestStore{Items: map[string]*ClearanceRequest{}, Order: []string{}}
}

// CachedClearanceRequestStore serves reads from a short-lived cache in front of another store.
type CachedClearanceRequestStore struct {
	Inner  ClearanceRequestStore
	Cache  *cache.TTLCache[*ClearanceRequest]
	Hits   int
	Misses int
}

var _ ClearanceRequestStore = (*CachedClearanceRequestStore)(nil)

func (c *CachedClearanceRequestStore) Find(code string) (*ClearanceRequest, bool) {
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

func (c *CachedClearanceRequestStore) Save(item *ClearanceRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearanceRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearanceRequestStore) List() []*ClearanceRequest {
	return c.Inner.List()
}

func NewCachedClearanceRequestStore(inner ClearanceRequestStore, ttl int, clockValue clock.Clock) ClearanceRequestStore {
	return &CachedClearanceRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearanceRequest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearanceRequestQuery selects clearance requests. Empty fields match all.
type ClearanceRequestQuery struct {
	Title       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (c *ClearanceRequestQuery) Matches(item *ClearanceRequest) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Quantity < c.MinQuantity {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClearanceRequestQuery) Apply(items []*ClearanceRequest) []*ClearanceRequest {
	matched := collections.Filter(items, func(candidate *ClearanceRequest) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearanceRequests(store ClearanceRequestStore, query *ClearanceRequestQuery) []*ClearanceRequest {
	return query.Apply(store.List())
}

// ClearanceRequestAdjuster is one step of the clearance request calculation.
type ClearanceRequestAdjuster interface {
	Describe() string
	Adjust(item *ClearanceRequest, value float64) float64
}

type ClearanceRequestQuantityOffsetAdjuster struct {
	Weight float64
}

var _ ClearanceRequestAdjuster = (*ClearanceRequestQuantityOffsetAdjuster)(nil)

func (c *ClearanceRequestQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", c.Weight)
}

func (c *ClearanceRequestQuantityOffsetAdjuster) Adjust(item *ClearanceRequest, value float64) float64 {
	return value + float64(item.Quantity)*c.Weight
}

type TitleClearanceRequestAdjuster struct {
	Factors map[string]float64
}

var _ ClearanceRequestAdjuster = (*TitleClearanceRequestAdjuster)(nil)

func (tcra *TitleClearanceRequestAdjuster) Describe() string {
	return "by title"
}

func (tcra *TitleClearanceRequestAdjuster) Adjust(item *ClearanceRequest, value float64) float64 {
	factor, ok := tcra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapClearanceRequestAdjuster struct {
	Cap float64
}

var _ ClearanceRequestAdjuster = (*CapClearanceRequestAdjuster)(nil)

func (c *CapClearanceRequestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClearanceRequestAdjuster) Adjust(item *ClearanceRequest, value float64) float64 {
	return min(value, c.Cap)
}

type PercentClearanceRequestAdjuster struct {
	Percent float64
}

var _ ClearanceRequestAdjuster = (*PercentClearanceRequestAdjuster)(nil)

func (p *PercentClearanceRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClearanceRequestAdjuster) Adjust(item *ClearanceRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumClearanceRequestAdjuster struct {
	Minimum float64
}

var _ ClearanceRequestAdjuster = (*MinimumClearanceRequestAdjuster)(nil)

func (m *MinimumClearanceRequestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClearanceRequestAdjuster) Adjust(item *ClearanceRequest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ClearanceRequestEngine runs the clearance request steps in order and keeps a trace of each.
type ClearanceRequestEngine struct {
	Steps   []ClearanceRequestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceRequestEngine) Compute(item *ClearanceRequest) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ClearanceRequestEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceRequestEngine) EvaluateAll(items []*ClearanceRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultClearanceRequestEngine() *ClearanceRequestEngine {
	return &ClearanceRequestEngine{
		Steps: []ClearanceRequestAdjuster{
			&ClearanceRequestQuantityOffsetAdjuster{Weight: 1.02},
			&TitleClearanceRequestAdjuster{
				Factors: map[string]float64{"north": 1.03, "east": 0.89, "central": 1.25},
			},
			&CapClearanceRequestAdjuster{Cap: 16361.0},
			&PercentClearanceRequestAdjuster{Percent: -6.3},
			&MinimumClearanceRequestAdjuster{Minimum: 10.1},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 20223.9,
	}
}

// ClearanceRequestView how screens and exports show a clearance request.
type ClearanceRequestView struct {
	Code        string
	Title       string
	Phone       string
	VendorID    string
	Quantity    string
	StatusLabel string
}

func ToClearanceRequestView(item *ClearanceRequest) *ClearanceRequestView {
	return &ClearanceRequestView{
		Code:        text.Truncate(item.Code, 40),
		Title:       item.Title,
		Phone:       item.Phone,
		VendorID:    item.VendorID,
		Quantity:    strconv.Itoa(item.Quantity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceRequestViews(items []*ClearanceRequest) []*ClearanceRequestView {
	views := []*ClearanceRequestView{}
	for _, item := range items {
		views = append(views, ToClearanceRequestView(item))
	}
	return views
}

func SumClearanceRequestView(view *ClearanceRequestView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedQuantity), nil
}

// ClearanceRequestReport totals of clearance requests by title.
type ClearanceRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceRequestReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildClearanceRequestReport(title string, items []*ClearanceRequest, clockValue clock.Clock) *ClearanceRequestReport {
	groups := collections.GroupBy(items, func(entry *ClearanceRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClearanceRequest) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ClearanceRequestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClearanceRequestManager moves clearance requests through their life cycle and keeps a journal of what it
// did.
type ClearanceRequestManager struct {
	Store     ClearanceRequestStore
	Validator *ClearanceRequestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ClearanceRequestEngine
}

func (c *ClearanceRequestManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClearanceRequestManager) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance request %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClearanceRequestStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *ClearanceRequestManager) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance request %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClearanceRequestStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *ClearanceRequestManager) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("clearance request %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ClearanceRequestManager) Scan(cutoff int) int {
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

func NewClearanceRequestManager(store ClearanceRequestStore, clockValue clock.Clock) *ClearanceRequestManager {
	return &ClearanceRequestManager{
		Store:     store,
		Validator: DefaultClearanceRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultClearanceRequestEngine(),
	}
}

func MergeClearanceRequestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ClearanceRequestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.31
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ClearanceRequestBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
