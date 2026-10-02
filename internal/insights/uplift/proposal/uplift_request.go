package proposal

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

// UpliftRequestStatus where a uplift request is in its life cycle.
type UpliftRequestStatus string

const (
	UpliftRequestStatusNew     UpliftRequestStatus = "new"
	UpliftRequestStatusQueued  UpliftRequestStatus = "queued"
	UpliftRequestStatusRunning UpliftRequestStatus = "running"
	UpliftRequestStatusDone    UpliftRequestStatus = "done"
	UpliftRequestStatusFailed  UpliftRequestStatus = "failed"
)

// UpliftRequest is a uplift request. Its code is unique within a tenant.
type UpliftRequest struct {
	Code         string
	Label        string
	Maximum      float64
	SKU          string
	Attributes   map[string]string
	Segment      string
	ContactEmail string
	Unit         string
	ListPrice    float64
	Region       string
	Status       UpliftRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftRequest) IsTerminal() bool {
	switch u.Status {
	case UpliftRequestStatusFailed:
		return true
	}
	return false
}

func (u *UpliftRequest) CanMoveTo(next UpliftRequestStatus) bool {
	switch u.Status {
	case UpliftRequestStatusNew:
		return next == UpliftRequestStatusRunning || next == UpliftRequestStatusFailed
	case UpliftRequestStatusQueued:
		return next == UpliftRequestStatusDone
	case UpliftRequestStatusRunning:
		return next == UpliftRequestStatusDone || next == UpliftRequestStatusFailed
	case UpliftRequestStatusDone:
		switch next {
		case UpliftRequestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftRequest) MoveTo(next UpliftRequestStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift request %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftRequest) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", u.Code, u.Label)
}

func (u *UpliftRequest) Attribute(key string, fallback string) string {
	found, ok := u.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (u *UpliftRequest) EffectiveTotal() float64 {
	return math.Round(u.Maximum*u.ListPrice*100) / 100
}

func (u *UpliftRequest) Copy() *UpliftRequest {
	return &UpliftRequest{
		Code:         u.Code,
		Label:        u.Label,
		Maximum:      u.Maximum,
		SKU:          u.SKU,
		Attributes:   u.Attributes,
		Segment:      u.Segment,
		ContactEmail: u.ContactEmail,
		Unit:         u.Unit,
		ListPrice:    u.ListPrice,
		Region:       u.Region,
		Status:       u.Status,
	}
}

func (u *UpliftRequest) GroupKey() string {
	return text.Normalize(u.Segment)
}

// NewUpliftRequest starts a uplift request in status new.
func NewUpliftRequest(code string, label string) *UpliftRequest {
	return &UpliftRequest{
		Code:         code,
		Label:        label,
		Maximum:      0.0,
		SKU:          "",
		Attributes:   map[string]string{},
		Segment:      "",
		ContactEmail: "",
		Unit:         "",
		ListPrice:    0.0,
		Region:       "",
		Status:       UpliftRequestStatusNew,
	}
}

// UpliftRequestRule is a rule a uplift request must pass. Check returns its problems, or none.
type UpliftRequestRule interface {
	Check(item *UpliftRequest) []string
}

type UpliftRequestCodeLengthRule struct {
	MaxLength int
}

var _ UpliftRequestRule = (*UpliftRequestCodeLengthRule)(nil)

func (u *UpliftRequestCodeLengthRule) Check(item *UpliftRequest) []string {
	size := len(item.Code)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftRequestListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ UpliftRequestRule = (*UpliftRequestListPriceRangeRule)(nil)

func (u *UpliftRequestListPriceRangeRule) Check(item *UpliftRequest) []string {
	value := item.ListPrice
	problems := []string{}
	if value < u.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, u.Min))
	}
	if value > u.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, u.Max))
	}
	return problems
}

type UpliftRequestRequiredSKURule struct {
	Message string
}

var _ UpliftRequestRule = (*UpliftRequestRequiredSKURule)(nil)

func (u *UpliftRequestRequiredSKURule) Check(item *UpliftRequest) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftRequestSKULengthRule struct {
	MaxLength int
}

var _ UpliftRequestRule = (*UpliftRequestSKULengthRule)(nil)

func (u *UpliftRequestSKULengthRule) Check(item *UpliftRequest) []string {
	size := len(item.SKU)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftRequestRequiredLabelRule struct {
	Message string
}

var _ UpliftRequestRule = (*UpliftRequestRequiredLabelRule)(nil)

func (u *UpliftRequestRequiredLabelRule) Check(item *UpliftRequest) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftRequestSegmentLengthRule struct {
	MaxLength int
}

var _ UpliftRequestRule = (*UpliftRequestSegmentLengthRule)(nil)

func (u *UpliftRequestSegmentLengthRule) Check(item *UpliftRequest) []string {
	size := len(item.Segment)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

// UpliftRequestValidator runs every rule of a uplift request.
type UpliftRequestValidator struct {
	Rules []UpliftRequestRule
}

func (u *UpliftRequestValidator) Validate(item *UpliftRequest) []string {
	problems := []string{}
	for _, rule := range u.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (u *UpliftRequestValidator) RequireValid(item *UpliftRequest) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftRequestValidator) ValidateAll(items []*UpliftRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftRequestValidator() *UpliftRequestValidator {
	return &UpliftRequestValidator{
		Rules: []UpliftRequestRule{
			&UpliftRequestCodeLengthRule{MaxLength: 80},
			&UpliftRequestListPriceRangeRule{Min: 4.2, Max: 2933.6},
			&UpliftRequestRequiredSKURule{Message: "uplift request needs an entry"},
			&UpliftRequestSKULengthRule{MaxLength: 3600},
			&UpliftRequestRequiredLabelRule{Message: "uplift request needs a value"},
			&UpliftRequestSegmentLengthRule{MaxLength: 64},
		},
	}
}

// UpliftRequestStore keeps uplift requests by code.
type UpliftRequestStore interface {
	Find(code string) (*UpliftRequest, bool)
	Save(item *UpliftRequest)
	Remove(code string) bool
	List() []*UpliftRequest
}

// MemoryUpliftRequestStore keeps records in memory, in the order they were first saved.
type MemoryUpliftRequestStore struct {
	Items map[string]*UpliftRequest
	Order []string
}

var _ UpliftRequestStore = (*MemoryUpliftRequestStore)(nil)

func (m *MemoryUpliftRequestStore) Find(code string) (*UpliftRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftRequestStore) Save(item *UpliftRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftRequestStore) Remove(code string) bool {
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

func (m *MemoryUpliftRequestStore) List() []*UpliftRequest {
	out := []*UpliftRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftRequestStore() UpliftRequestStore {
	return &MemoryUpliftRequestStore{Items: map[string]*UpliftRequest{}, Order: []string{}}
}

// CachedUpliftRequestStore serves reads from a short-lived cache in front of another store.
type CachedUpliftRequestStore struct {
	Inner  UpliftRequestStore
	Cache  *cache.TTLCache[*UpliftRequest]
	Hits   int
	Misses int
}

var _ UpliftRequestStore = (*CachedUpliftRequestStore)(nil)

func (c *CachedUpliftRequestStore) Find(code string) (*UpliftRequest, bool) {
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

func (c *CachedUpliftRequestStore) Save(item *UpliftRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftRequestStore) List() []*UpliftRequest {
	return c.Inner.List()
}

func NewCachedUpliftRequestStore(inner UpliftRequestStore, ttl int, clockValue clock.Clock) UpliftRequestStore {
	return &CachedUpliftRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftRequest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftRequestQuery selects uplift requests. Empty fields match all.
type UpliftRequestQuery struct {
	Segment      string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (u *UpliftRequestQuery) Matches(item *UpliftRequest) bool {
	if u.Segment != "" && text.Normalize(item.Segment) != text.Normalize(u.Segment) {
		return false
	}
	if item.ListPrice < u.MinListPrice {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftRequestQuery) Apply(items []*UpliftRequest) []*UpliftRequest {
	matched := collections.Filter(items, func(candidate *UpliftRequest) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftRequests(store UpliftRequestStore, query *UpliftRequestQuery) []*UpliftRequest {
	return query.Apply(store.List())
}

// UpliftRequestFactor is one step of the uplift request calculation.
type UpliftRequestFactor interface {
	Describe() string
	Adjust(item *UpliftRequest, value float64) float64
}

type PercentUpliftRequestAdjuster struct {
	Percent float64
}

var _ UpliftRequestFactor = (*PercentUpliftRequestAdjuster)(nil)

func (p *PercentUpliftRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentUpliftRequestAdjuster) Adjust(item *UpliftRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type UpliftRequestMaximumOffsetAdjuster struct {
	Weight float64
}

var _ UpliftRequestFactor = (*UpliftRequestMaximumOffsetAdjuster)(nil)

func (u *UpliftRequestMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", u.Weight)
}

func (u *UpliftRequestMaximumOffsetAdjuster) Adjust(item *UpliftRequest, value float64) float64 {
	return value + item.Maximum*u.Weight
}

type CapUpliftRequestAdjuster struct {
	Cap float64
}

var _ UpliftRequestFactor = (*CapUpliftRequestAdjuster)(nil)

func (c *CapUpliftRequestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapUpliftRequestAdjuster) Adjust(item *UpliftRequest, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingUpliftRequestAdjuster struct {
	Step float64
}

var _ UpliftRequestFactor = (*RoundingUpliftRequestAdjuster)(nil)

func (r *RoundingUpliftRequestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingUpliftRequestAdjuster) Adjust(item *UpliftRequest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// UpliftRequestEngine runs the uplift request steps in order and keeps a trace of each.
type UpliftRequestEngine struct {
	Steps   []UpliftRequestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftRequestEngine) Run(item *UpliftRequest) float64 {
	current := item.EffectiveTotal()
	u.Trace = []string{}
	for _, step := range u.Steps {
		next := step.Adjust(item, current)
		u.Trace = append(u.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, u.Floor, u.Ceiling)
}

func (u *UpliftRequestEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftRequestEngine) EvaluateAll(items []*UpliftRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Run(item)
	}
	return results
}

func DefaultUpliftRequestEngine() *UpliftRequestEngine {
	return &UpliftRequestEngine{
		Steps: []UpliftRequestFactor{
			&PercentUpliftRequestAdjuster{Percent: -19.0},
			&UpliftRequestMaximumOffsetAdjuster{Weight: 0.9},
			&CapUpliftRequestAdjuster{Cap: 44705.0},
			&RoundingUpliftRequestAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 11917.0,
	}
}

// UpliftRequestView how screens and exports show a uplift request.
type UpliftRequestView struct {
	Code             string
	Label            string
	Maximum          string
	SKUText          string
	Segment          string
	ContactEmailText string
	Unit             string
	ListPrice        string
	Region           string
	StatusLabel      string
}

func ToUpliftRequestView(item *UpliftRequest) *UpliftRequestView {
	return &UpliftRequestView{
		Code:             item.Code,
		Label:            text.Truncate(item.Label, 120),
		Maximum:          strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		SKUText:          text.Truncate(item.SKU, 120),
		Segment:          item.Segment,
		ContactEmailText: item.ContactEmail,
		Unit:             item.Unit,
		ListPrice:        strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Region:           item.Region,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftRequestViews(items []*UpliftRequest) []*UpliftRequestView {
	views := []*UpliftRequestView{}
	for _, item := range items {
		views = append(views, ToUpliftRequestView(item))
	}
	return views
}

func SumUpliftRequestView(view *UpliftRequestView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedMaximum + parsedListPrice, nil
}

// UpliftRequestWorkflow moves uplift requests through their life cycle and keeps a journal of what it did.
type UpliftRequestWorkflow struct {
	Store     UpliftRequestStore
	Validator *UpliftRequestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *UpliftRequestEngine
}

func (u *UpliftRequestWorkflow) note(message string) {
	u.Journal = append(u.Journal, fmt.Sprintf("%v %v", u.Clock.Now(), message))
}

func (u *UpliftRequestWorkflow) Start(code string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift request %v not found", code)
	}
	if err := u.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(UpliftRequestStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (u *UpliftRequestWorkflow) Settle(code string, reason string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift request %v not found", code)
	}
	if item.IsTerminal() {
		u.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(UpliftRequestStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (u *UpliftRequestWorkflow) Estimate(code string) (float64, error) {
	item, ok := u.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("uplift request %v not found", code)
	}
	result := u.Engine.Run(item)
	u.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (u *UpliftRequestWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range u.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := u.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		u.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewUpliftRequestWorkflow(store UpliftRequestStore, clockValue clock.Clock) *UpliftRequestWorkflow {
	return &UpliftRequestWorkflow{
		Store:     store,
		Validator: DefaultUpliftRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultUpliftRequestEngine(),
	}
}

// NormalizeUpliftRequestCode puts a uplift request code in its canonical UR- form.
func NormalizeUpliftRequestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "UR-") {
		return clean
	}
	return fmt.Sprintf("UR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeUpliftRequestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
