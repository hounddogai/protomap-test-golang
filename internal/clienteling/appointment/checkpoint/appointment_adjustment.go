package checkpoint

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

// AppointmentAdjustmentStatus where a appointment adjustment is in its life cycle.
type AppointmentAdjustmentStatus string

const (
	AppointmentAdjustmentStatusDraft     AppointmentAdjustmentStatus = "draft"
	AppointmentAdjustmentStatusPending   AppointmentAdjustmentStatus = "pending"
	AppointmentAdjustmentStatusActive    AppointmentAdjustmentStatus = "active"
	AppointmentAdjustmentStatusSuspended AppointmentAdjustmentStatus = "suspended"
	AppointmentAdjustmentStatusClosed    AppointmentAdjustmentStatus = "closed"
)

// AppointmentAdjustment is the record of a appointment adjustment and its current status.
type AppointmentAdjustment struct {
	Code       string
	Title      string
	ExpiresAt  int
	Name       string
	Weight     float64
	Checksum   string
	BatchSize  int
	Priority   int
	PackSize   int
	BasketSize int
	Approved   bool
	Status     AppointmentAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentAdjustment) IsTerminal() bool {
	switch a.Status {
	case AppointmentAdjustmentStatusClosed:
		return true
	}
	return false
}

func (a *AppointmentAdjustment) CanMoveTo(next AppointmentAdjustmentStatus) bool {
	switch a.Status {
	case AppointmentAdjustmentStatusDraft:
		switch next {
		case AppointmentAdjustmentStatusPending, AppointmentAdjustmentStatusClosed:
			return true
		}
		return false
	case AppointmentAdjustmentStatusPending:
		switch next {
		case AppointmentAdjustmentStatusSuspended:
			return true
		}
		return false
	case AppointmentAdjustmentStatusActive:
		return next == AppointmentAdjustmentStatusSuspended
	case AppointmentAdjustmentStatusSuspended:
		return next == AppointmentAdjustmentStatusClosed
	}
	return false
}

func (a *AppointmentAdjustment) MoveTo(next AppointmentAdjustmentStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment adjustment %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (a *AppointmentAdjustment) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Title)
}

func (a *AppointmentAdjustment) WeightedExposure() float64 {
	return math.Round((float64(a.BatchSize)-float64(a.Priority))*100) / 100
}

func (a *AppointmentAdjustment) Copy() *AppointmentAdjustment {
	return &AppointmentAdjustment{
		Code:       a.Code,
		Title:      a.Title,
		ExpiresAt:  a.ExpiresAt,
		Name:       a.Name,
		Weight:     a.Weight,
		Checksum:   a.Checksum,
		BatchSize:  a.BatchSize,
		Priority:   a.Priority,
		PackSize:   a.PackSize,
		BasketSize: a.BasketSize,
		Approved:   a.Approved,
		Status:     a.Status,
	}
}

func (a *AppointmentAdjustment) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAppointmentAdjustment starts a appointment adjustment in status draft.
func NewAppointmentAdjustment(code string, title string) *AppointmentAdjustment {
	return &AppointmentAdjustment{
		Code:       code,
		Title:      title,
		ExpiresAt:  0,
		Name:       "",
		Weight:     0.0,
		Checksum:   "",
		BatchSize:  0,
		Priority:   0,
		PackSize:   0,
		BasketSize: 0,
		Approved:   false,
		Status:     AppointmentAdjustmentStatusDraft,
	}
}

// AppointmentAdjustmentRule is a rule a appointment adjustment must pass. Check returns its problems, or
// none.
type AppointmentAdjustmentRule interface {
	Check(item *AppointmentAdjustment) []string
}

type AppointmentAdjustmentBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ AppointmentAdjustmentRule = (*AppointmentAdjustmentBatchSizeRangeRule)(nil)

func (a *AppointmentAdjustmentBatchSizeRangeRule) Check(item *AppointmentAdjustment) []string {
	value := item.BatchSize
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AppointmentAdjustmentRequiredChecksumRule struct {
	Message string
}

var _ AppointmentAdjustmentRule = (*AppointmentAdjustmentRequiredChecksumRule)(nil)

func (a *AppointmentAdjustmentRequiredChecksumRule) Check(item *AppointmentAdjustment) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ AppointmentAdjustmentRule = (*AppointmentAdjustmentCodePrefixRule)(nil)

func (a *AppointmentAdjustmentCodePrefixRule) Check(item *AppointmentAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AppointmentAdjustmentRequiredTitleRule struct {
	Message string
}

var _ AppointmentAdjustmentRule = (*AppointmentAdjustmentRequiredTitleRule)(nil)

func (a *AppointmentAdjustmentRequiredTitleRule) Check(item *AppointmentAdjustment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentAdjustmentTitleLengthRule struct {
	MaxLength int
}

var _ AppointmentAdjustmentRule = (*AppointmentAdjustmentTitleLengthRule)(nil)

func (a *AppointmentAdjustmentTitleLengthRule) Check(item *AppointmentAdjustment) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentAdjustmentNameLengthRule struct {
	MaxLength int
}

var _ AppointmentAdjustmentRule = (*AppointmentAdjustmentNameLengthRule)(nil)

func (a *AppointmentAdjustmentNameLengthRule) Check(item *AppointmentAdjustment) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AppointmentAdjustmentValidator runs every rule of a appointment adjustment.
type AppointmentAdjustmentValidator struct {
	Rules []AppointmentAdjustmentRule
}

func (a *AppointmentAdjustmentValidator) Validate(item *AppointmentAdjustment) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AppointmentAdjustmentValidator) RequireValid(item *AppointmentAdjustment) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentAdjustmentValidator) ValidateAll(items []*AppointmentAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentAdjustmentValidator() *AppointmentAdjustmentValidator {
	return &AppointmentAdjustmentValidator{
		Rules: []AppointmentAdjustmentRule{
			&AppointmentAdjustmentBatchSizeRangeRule{Min: 32, Max: 1000},
			&AppointmentAdjustmentRequiredChecksumRule{Message: "appointment adjustment needs this field"},
			&AppointmentAdjustmentCodePrefixRule{Prefix: "X"},
			&AppointmentAdjustmentRequiredTitleRule{Message: "appointment adjustment needs this field"},
			&AppointmentAdjustmentTitleLengthRule{MaxLength: 120},
			&AppointmentAdjustmentNameLengthRule{MaxLength: 16},
		},
	}
}

// AppointmentAdjustmentStore keeps appointment adjustments by code.
type AppointmentAdjustmentStore interface {
	Find(code string) (*AppointmentAdjustment, bool)
	Save(item *AppointmentAdjustment)
	Remove(code string) bool
	List() []*AppointmentAdjustment
}

// MemoryAppointmentAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentAdjustmentStore struct {
	Items map[string]*AppointmentAdjustment
	Order []string
}

var _ AppointmentAdjustmentStore = (*MemoryAppointmentAdjustmentStore)(nil)

func (m *MemoryAppointmentAdjustmentStore) Find(code string) (*AppointmentAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentAdjustmentStore) Save(item *AppointmentAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryAppointmentAdjustmentStore) List() []*AppointmentAdjustment {
	out := []*AppointmentAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentAdjustmentStore() AppointmentAdjustmentStore {
	return &MemoryAppointmentAdjustmentStore{Items: map[string]*AppointmentAdjustment{}, Order: []string{}}
}

// CachedAppointmentAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentAdjustmentStore struct {
	Inner  AppointmentAdjustmentStore
	Cache  *cache.TTLCache[*AppointmentAdjustment]
	Hits   int
	Misses int
}

var _ AppointmentAdjustmentStore = (*CachedAppointmentAdjustmentStore)(nil)

func (c *CachedAppointmentAdjustmentStore) Find(code string) (*AppointmentAdjustment, bool) {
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

func (c *CachedAppointmentAdjustmentStore) Save(item *AppointmentAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentAdjustmentStore) List() []*AppointmentAdjustment {
	return c.Inner.List()
}

func NewCachedAppointmentAdjustmentStore(inner AppointmentAdjustmentStore, ttl int, clockValue clock.Clock) AppointmentAdjustmentStore {
	return &CachedAppointmentAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentAdjustment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentAdjustmentQuery selects appointment adjustments. Empty fields match all.
type AppointmentAdjustmentQuery struct {
	Title        string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (a *AppointmentAdjustmentQuery) Matches(item *AppointmentAdjustment) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.ExpiresAt < a.MinExpiresAt {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentAdjustmentQuery) Apply(items []*AppointmentAdjustment) []*AppointmentAdjustment {
	matched := collections.Filter(items, func(candidate *AppointmentAdjustment) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentAdjustments(store AppointmentAdjustmentStore, query *AppointmentAdjustmentQuery) []*AppointmentAdjustment {
	return query.Apply(store.List())
}

// AppointmentAdjustmentFactor is one step of the appointment adjustment calculation.
type AppointmentAdjustmentFactor interface {
	Describe() string
	Adjust(item *AppointmentAdjustment, value float64) float64
}

type CapAppointmentAdjustmentAdjuster struct {
	Cap float64
}

var _ AppointmentAdjustmentFactor = (*CapAppointmentAdjustmentAdjuster)(nil)

func (c *CapAppointmentAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAppointmentAdjustmentAdjuster) Adjust(item *AppointmentAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

type AppointmentAdjustmentWeightOffsetAdjuster struct {
	Weight float64
}

var _ AppointmentAdjustmentFactor = (*AppointmentAdjustmentWeightOffsetAdjuster)(nil)

func (a *AppointmentAdjustmentWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", a.Weight)
}

func (a *AppointmentAdjustmentWeightOffsetAdjuster) Adjust(item *AppointmentAdjustment, value float64) float64 {
	return value + item.Weight*a.Weight
}

type MinimumAppointmentAdjustmentAdjuster struct {
	Minimum float64
}

var _ AppointmentAdjustmentFactor = (*MinimumAppointmentAdjustmentAdjuster)(nil)

func (m *MinimumAppointmentAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAppointmentAdjustmentAdjuster) Adjust(item *AppointmentAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// AppointmentAdjustmentEngine runs the appointment adjustment steps in order and keeps a trace of each.
type AppointmentAdjustmentEngine struct {
	Steps   []AppointmentAdjustmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentAdjustmentEngine) Compute(item *AppointmentAdjustment) float64 {
	current := item.WeightedExposure()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AppointmentAdjustmentEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentAdjustmentEngine) EvaluateAll(items []*AppointmentAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAppointmentAdjustmentEngine() *AppointmentAdjustmentEngine {
	return &AppointmentAdjustmentEngine{
		Steps: []AppointmentAdjustmentFactor{
			&CapAppointmentAdjustmentAdjuster{Cap: 3997.0},
			&AppointmentAdjustmentWeightOffsetAdjuster{Weight: 1.61},
			&MinimumAppointmentAdjustmentAdjuster{Minimum: 4.3},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 23643.0,
	}
}

// AppointmentAdjustmentView how screens and exports show a appointment adjustment.
type AppointmentAdjustmentView struct {
	Code          string
	Title         string
	ExpiresAt     string
	Name          string
	Weight        string
	Checksum      string
	BatchSizeText string
	Priority      string
	PackSize      string
	BasketSize    string
	Approved      string
	StatusLabel   string
}

func ToAppointmentAdjustmentView(item *AppointmentAdjustment) *AppointmentAdjustmentView {
	return &AppointmentAdjustmentView{
		Code:          item.Code,
		Title:         item.Title,
		ExpiresAt:     strconv.Itoa(item.ExpiresAt),
		Name:          item.Name,
		Weight:        strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Checksum:      item.Checksum,
		BatchSizeText: strconv.Itoa(item.BatchSize),
		Priority:      strconv.Itoa(item.Priority),
		PackSize:      strconv.Itoa(item.PackSize),
		BasketSize:    strconv.Itoa(item.BasketSize),
		Approved:      fmt.Sprintf("%v", item.Approved),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentAdjustmentViews(items []*AppointmentAdjustment) []*AppointmentAdjustmentView {
	views := []*AppointmentAdjustmentView{}
	for _, item := range items {
		views = append(views, ToAppointmentAdjustmentView(item))
	}
	return views
}

func SumAppointmentAdjustmentView(view *AppointmentAdjustmentView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedExpiresAt) + parsedWeight + float64(parsedBatchSize), nil
}

// AppointmentAdjustmentService moves appointment adjustments through their life cycle and keeps a journal of
// what it did.
type AppointmentAdjustmentService struct {
	Store     AppointmentAdjustmentStore
	Validator *AppointmentAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AppointmentAdjustmentEngine
}

func (a *AppointmentAdjustmentService) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AppointmentAdjustmentService) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment adjustment %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AppointmentAdjustmentStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (a *AppointmentAdjustmentService) Close(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment adjustment %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AppointmentAdjustmentStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (a *AppointmentAdjustmentService) Estimate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("appointment adjustment %v not found", code)
	}
	result := a.Engine.Compute(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AppointmentAdjustmentService) Audit(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewAppointmentAdjustmentService(store AppointmentAdjustmentStore, clockValue clock.Clock) *AppointmentAdjustmentService {
	return &AppointmentAdjustmentService{
		Store:     store,
		Validator: DefaultAppointmentAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAppointmentAdjustmentEngine(),
	}
}

// NormalizeAppointmentAdjustmentCode puts a appointment adjustment code in its canonical AA- form.
func NormalizeAppointmentAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AA-") {
		return clean
	}
	return fmt.Sprintf("AA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func AppointmentAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func AppointmentAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeAppointmentAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeAppointmentAdjustment() int {
	policy := retry.DefaultPolicy("appointment-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
