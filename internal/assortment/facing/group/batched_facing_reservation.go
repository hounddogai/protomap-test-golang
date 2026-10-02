package group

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

// BatchedFacingReservationStatus where a batched facing reservation is in its life cycle.
type BatchedFacingReservationStatus string

const (
	BatchedFacingReservationStatusRequested BatchedFacingReservationStatus = "requested"
	BatchedFacingReservationStatusGranted   BatchedFacingReservationStatus = "granted"
	BatchedFacingReservationStatusRevoked   BatchedFacingReservationStatus = "revoked"
	BatchedFacingReservationStatusExpired   BatchedFacingReservationStatus = "expired"
)

// BatchedFacingReservation is a batched facing reservation as the facing team keeps it.
type BatchedFacingReservation struct {
	Code       string
	Name       string
	Limit      int
	UnitPrice  float64
	Budget     float64
	GraceDays  int
	Attributes map[string]string
	Active     bool
	BasketSize int
	OwnerID    string
	BatchSize  int
	Status     BatchedFacingReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedFacingReservation) IsTerminal() bool {
	switch b.Status {
	case BatchedFacingReservationStatusExpired:
		return true
	}
	return false
}

func (b *BatchedFacingReservation) CanMoveTo(next BatchedFacingReservationStatus) bool {
	switch b.Status {
	case BatchedFacingReservationStatusRequested:
		return next == BatchedFacingReservationStatusRevoked
	case BatchedFacingReservationStatusGranted:
		return next == BatchedFacingReservationStatusRevoked || next == BatchedFacingReservationStatusExpired
	case BatchedFacingReservationStatusRevoked:
		switch next {
		case BatchedFacingReservationStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedFacingReservation) MoveTo(next BatchedFacingReservationStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched facing reservation %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedFacingReservation) Label() string {
	return fmt.Sprintf("%v %v", "batched facing reservation", b.Code)
}

func (b *BatchedFacingReservation) Attribute(key string, fallback string) string {
	found, ok := b.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (b *BatchedFacingReservation) NetLoad() float64 {
	return math.Round((b.UnitPrice-float64(b.Limit))*100) / 100
}

func (b *BatchedFacingReservation) Copy() *BatchedFacingReservation {
	return &BatchedFacingReservation{
		Code:       b.Code,
		Name:       b.Name,
		Limit:      b.Limit,
		UnitPrice:  b.UnitPrice,
		Budget:     b.Budget,
		GraceDays:  b.GraceDays,
		Attributes: b.Attributes,
		Active:     b.Active,
		BasketSize: b.BasketSize,
		OwnerID:    b.OwnerID,
		BatchSize:  b.BatchSize,
		Status:     b.Status,
	}
}

func (b *BatchedFacingReservation) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBatchedFacingReservation starts a batched facing reservation in status requested.
func NewBatchedFacingReservation(code string, name string) *BatchedFacingReservation {
	return &BatchedFacingReservation{
		Code:       code,
		Name:       name,
		Limit:      0,
		UnitPrice:  0.0,
		Budget:     0.0,
		GraceDays:  0,
		Attributes: map[string]string{},
		Active:     false,
		BasketSize: 0,
		OwnerID:    "",
		BatchSize:  0,
		Status:     BatchedFacingReservationStatusRequested,
	}
}

// BatchedFacingReservationRule is a rule a batched facing reservation must pass. Check returns its problems,
// or none.
type BatchedFacingReservationRule interface {
	Check(item *BatchedFacingReservation) []string
}

type BatchedFacingReservationLimitRangeRule struct {
	Min int
	Max int
}

var _ BatchedFacingReservationRule = (*BatchedFacingReservationLimitRangeRule)(nil)

func (b *BatchedFacingReservationLimitRangeRule) Check(item *BatchedFacingReservation) []string {
	value := item.Limit
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BatchedFacingReservationRequiredNameRule struct {
	Message string
}

var _ BatchedFacingReservationRule = (*BatchedFacingReservationRequiredNameRule)(nil)

func (b *BatchedFacingReservationRequiredNameRule) Check(item *BatchedFacingReservation) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedFacingReservationNameLengthRule struct {
	MaxLength int
}

var _ BatchedFacingReservationRule = (*BatchedFacingReservationNameLengthRule)(nil)

func (b *BatchedFacingReservationNameLengthRule) Check(item *BatchedFacingReservation) []string {
	size := len(item.Name)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedFacingReservationBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ BatchedFacingReservationRule = (*BatchedFacingReservationBudgetRangeRule)(nil)

func (b *BatchedFacingReservationBudgetRangeRule) Check(item *BatchedFacingReservation) []string {
	value := item.Budget
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BatchedFacingReservationActiveGuardRule struct {
	Limit int
}

var _ BatchedFacingReservationRule = (*BatchedFacingReservationActiveGuardRule)(nil)

func (b *BatchedFacingReservationActiveGuardRule) Check(item *BatchedFacingReservation) []string {
	if item.Active && item.Limit > b.Limit {
		return []string{fmt.Sprintf("limit %v exceeds %v while active", item.Limit, b.Limit)}
	}
	return []string{}
}

// BatchedFacingReservationValidator runs every rule of a batched facing reservation.
type BatchedFacingReservationValidator struct {
	Rules []BatchedFacingReservationRule
}

func (b *BatchedFacingReservationValidator) Validate(item *BatchedFacingReservation) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedFacingReservationValidator) RequireValid(item *BatchedFacingReservation) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedFacingReservationValidator) ValidateAll(items []*BatchedFacingReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedFacingReservationValidator() *BatchedFacingReservationValidator {
	return &BatchedFacingReservationValidator{
		Rules: []BatchedFacingReservationRule{
			&BatchedFacingReservationLimitRangeRule{Min: 255, Max: 86400},
			&BatchedFacingReservationRequiredNameRule{Message: "batched facing reservation needs an entry"},
			&BatchedFacingReservationNameLengthRule{MaxLength: 3600},
			&BatchedFacingReservationBudgetRangeRule{Min: 6.7, Max: 3673.2},
			&BatchedFacingReservationActiveGuardRule{Limit: 86400},
		},
	}
}

// BatchedFacingReservationStore keeps batched facing reservations by code.
type BatchedFacingReservationStore interface {
	Find(code string) (*BatchedFacingReservation, bool)
	Save(item *BatchedFacingReservation)
	Remove(code string) bool
	List() []*BatchedFacingReservation
}

// MemoryBatchedFacingReservationStore keeps records in memory, in the order they were first saved.
type MemoryBatchedFacingReservationStore struct {
	Items map[string]*BatchedFacingReservation
	Order []string
}

var _ BatchedFacingReservationStore = (*MemoryBatchedFacingReservationStore)(nil)

func (m *MemoryBatchedFacingReservationStore) Find(code string) (*BatchedFacingReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedFacingReservationStore) Save(item *BatchedFacingReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedFacingReservationStore) Remove(code string) bool {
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

func (m *MemoryBatchedFacingReservationStore) List() []*BatchedFacingReservation {
	out := []*BatchedFacingReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedFacingReservationStore() BatchedFacingReservationStore {
	return &MemoryBatchedFacingReservationStore{
		Items: map[string]*BatchedFacingReservation{},
		Order: []string{},
	}
}

// CachedBatchedFacingReservationStore serves reads from a short-lived cache in front of another store.
type CachedBatchedFacingReservationStore struct {
	Inner  BatchedFacingReservationStore
	Cache  *cache.TTLCache[*BatchedFacingReservation]
	Hits   int
	Misses int
}

var _ BatchedFacingReservationStore = (*CachedBatchedFacingReservationStore)(nil)

func (c *CachedBatchedFacingReservationStore) Find(code string) (*BatchedFacingReservation, bool) {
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

func (c *CachedBatchedFacingReservationStore) Save(item *BatchedFacingReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedFacingReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedFacingReservationStore) List() []*BatchedFacingReservation {
	return c.Inner.List()
}

func NewCachedBatchedFacingReservationStore(inner BatchedFacingReservationStore, ttl int, clockValue clock.Clock) BatchedFacingReservationStore {
	return &CachedBatchedFacingReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedFacingReservation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedFacingReservationQuery selects batched facing reservations. Empty fields match all.
type BatchedFacingReservationQuery struct {
	Name         string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (b *BatchedFacingReservationQuery) Matches(item *BatchedFacingReservation) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.BatchSize < b.MinBatchSize {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedFacingReservationQuery) Apply(items []*BatchedFacingReservation) []*BatchedFacingReservation {
	matched := collections.Filter(items, func(candidate *BatchedFacingReservation) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedFacingReservations(store BatchedFacingReservationStore, query *BatchedFacingReservationQuery) []*BatchedFacingReservation {
	return query.Apply(store.List())
}

// BatchedFacingReservationFactor is one step of the batched facing reservation calculation.
type BatchedFacingReservationFactor interface {
	Describe() string
	Adjust(item *BatchedFacingReservation, value float64) float64
}

type NameBatchedFacingReservationAdjuster struct {
	Factors map[string]float64
}

var _ BatchedFacingReservationFactor = (*NameBatchedFacingReservationAdjuster)(nil)

func (n *NameBatchedFacingReservationAdjuster) Describe() string {
	return "by name"
}

func (n *NameBatchedFacingReservationAdjuster) Adjust(item *BatchedFacingReservation, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentBatchedFacingReservationAdjuster struct {
	Percent float64
}

var _ BatchedFacingReservationFactor = (*PercentBatchedFacingReservationAdjuster)(nil)

func (p *PercentBatchedFacingReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBatchedFacingReservationAdjuster) Adjust(item *BatchedFacingReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingBatchedFacingReservationAdjuster struct {
	Step float64
}

var _ BatchedFacingReservationFactor = (*RoundingBatchedFacingReservationAdjuster)(nil)

func (r *RoundingBatchedFacingReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedFacingReservationAdjuster) Adjust(item *BatchedFacingReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// BatchedFacingReservationEngine runs the batched facing reservation steps in order and keeps a trace of
// each.
type BatchedFacingReservationEngine struct {
	Steps   []BatchedFacingReservationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedFacingReservationEngine) Evaluate(item *BatchedFacingReservation) float64 {
	current := item.NetLoad()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BatchedFacingReservationEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedFacingReservationEngine) EvaluateAll(items []*BatchedFacingReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBatchedFacingReservationEngine() *BatchedFacingReservationEngine {
	return &BatchedFacingReservationEngine{
		Steps: []BatchedFacingReservationFactor{
			&NameBatchedFacingReservationAdjuster{Factors: map[string]float64{"online": 0.86, "retail": 1.02}},
			&PercentBatchedFacingReservationAdjuster{Percent: -8.9},
			&RoundingBatchedFacingReservationAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 49728.9,
	}
}

// BatchedFacingReservationView how screens and exports show a batched facing reservation.
type BatchedFacingReservationView struct {
	Code          string
	Name          string
	Limit         string
	UnitPrice     string
	BudgetText    string
	GraceDays     string
	Active        string
	BasketSize    string
	OwnerID       string
	BatchSizeText string
	StatusLabel   string
}

func ToBatchedFacingReservationView(item *BatchedFacingReservation) *BatchedFacingReservationView {
	return &BatchedFacingReservationView{
		Code:          item.Code,
		Name:          text.Truncate(item.Name, 40),
		Limit:         strconv.Itoa(item.Limit),
		UnitPrice:     strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		BudgetText:    strconv.FormatFloat(item.Budget, 'f', 2, 64),
		GraceDays:     strconv.Itoa(item.GraceDays),
		Active:        fmt.Sprintf("%v", item.Active),
		BasketSize:    strconv.Itoa(item.BasketSize),
		OwnerID:       item.OwnerID,
		BatchSizeText: strconv.Itoa(item.BatchSize),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedFacingReservationViews(items []*BatchedFacingReservation) []*BatchedFacingReservationView {
	views := []*BatchedFacingReservationView{}
	for _, item := range items {
		views = append(views, ToBatchedFacingReservationView(item))
	}
	return views
}

func SumBatchedFacingReservationView(view *BatchedFacingReservationView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedLimit) + parsedUnitPrice + parsedBudget, nil
}

// BatchedFacingReservationDesk moves batched facing reservations through their life cycle and keeps a journal
// of what it did.
type BatchedFacingReservationDesk struct {
	Store     BatchedFacingReservationStore
	Validator *BatchedFacingReservationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BatchedFacingReservationEngine
}

func (b *BatchedFacingReservationDesk) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedFacingReservationDesk) Start(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched facing reservation %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedFacingReservationStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (b *BatchedFacingReservationDesk) Retire(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched facing reservation %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedFacingReservationStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (b *BatchedFacingReservationDesk) Evaluate(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("batched facing reservation %v not found", code)
	}
	result := b.Engine.Evaluate(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BatchedFacingReservationDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBatchedFacingReservationDesk(store BatchedFacingReservationStore, clockValue clock.Clock) *BatchedFacingReservationDesk {
	return &BatchedFacingReservationDesk{
		Store:     store,
		Validator: DefaultBatchedFacingReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBatchedFacingReservationEngine(),
	}
}

// ProbeBatchedFacingReservation runs the default retry policy against a probe that succeeds late.
func ProbeBatchedFacingReservation() int {
	policy := retry.DefaultPolicy("batched-facing-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func BatchedFacingReservationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.92
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeBatchedFacingReservationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func BatchedFacingReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
