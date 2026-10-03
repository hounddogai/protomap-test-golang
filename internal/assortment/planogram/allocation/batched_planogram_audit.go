package allocation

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

// BatchedPlanogramAuditStatus where a batched planogram audit is in its life cycle.
type BatchedPlanogramAuditStatus string

const (
	BatchedPlanogramAuditStatusOpen     BatchedPlanogramAuditStatus = "open"
	BatchedPlanogramAuditStatusInReview BatchedPlanogramAuditStatus = "in_review"
	BatchedPlanogramAuditStatusResolved BatchedPlanogramAuditStatus = "resolved"
	BatchedPlanogramAuditStatusReopened BatchedPlanogramAuditStatus = "reopened"
	BatchedPlanogramAuditStatusArchived BatchedPlanogramAuditStatus = "archived"
)

// BatchedPlanogramAudit is one batched planogram audit, with what the planners need to act on it.
type BatchedPlanogramAudit struct {
	Code       string
	Name       string
	Amount     float64
	Currency   string
	Rate       float64
	MarginRate float64
	Minimum    float64
	Version    int
	Status     BatchedPlanogramAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedPlanogramAudit) IsTerminal() bool {
	switch b.Status {
	case BatchedPlanogramAuditStatusArchived:
		return true
	}
	return false
}

func (b *BatchedPlanogramAudit) CanMoveTo(next BatchedPlanogramAuditStatus) bool {
	switch b.Status {
	case BatchedPlanogramAuditStatusOpen:
		return next == BatchedPlanogramAuditStatusReopened
	case BatchedPlanogramAuditStatusInReview:
		return next == BatchedPlanogramAuditStatusArchived
	case BatchedPlanogramAuditStatusResolved:
		return next == BatchedPlanogramAuditStatusReopened || next == BatchedPlanogramAuditStatusArchived
	case BatchedPlanogramAuditStatusReopened:
		switch next {
		case BatchedPlanogramAuditStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedPlanogramAudit) MoveTo(next BatchedPlanogramAuditStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched planogram audit %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.Version += 1
	return nil
}

func (b *BatchedPlanogramAudit) Label() string {
	return fmt.Sprintf("%v %v", "batched planogram audit", b.Code)
}

func (b *BatchedPlanogramAudit) ProjectedValue() float64 {
	return math.Round((b.Rate+b.Amount)*100) / 100
}

func (b *BatchedPlanogramAudit) Copy() *BatchedPlanogramAudit {
	return &BatchedPlanogramAudit{
		Code:       b.Code,
		Name:       b.Name,
		Amount:     b.Amount,
		Currency:   b.Currency,
		Rate:       b.Rate,
		MarginRate: b.MarginRate,
		Minimum:    b.Minimum,
		Version:    b.Version,
		Status:     b.Status,
	}
}

func (b *BatchedPlanogramAudit) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBatchedPlanogramAudit starts a batched planogram audit in status open.
func NewBatchedPlanogramAudit(code string, name string) *BatchedPlanogramAudit {
	return &BatchedPlanogramAudit{
		Code:       code,
		Name:       name,
		Amount:     0.0,
		Currency:   "",
		Rate:       0.0,
		MarginRate: 0.0,
		Minimum:    0.0,
		Version:    0,
		Status:     BatchedPlanogramAuditStatusOpen,
	}
}

// BatchedPlanogramAuditRule is a rule a batched planogram audit must pass. Check returns its problems, or
// none.
type BatchedPlanogramAuditRule interface {
	Check(item *BatchedPlanogramAudit) []string
}

type BatchedPlanogramAuditAmountRangeRule struct {
	Min float64
	Max float64
}

var _ BatchedPlanogramAuditRule = (*BatchedPlanogramAuditAmountRangeRule)(nil)

func (b *BatchedPlanogramAuditAmountRangeRule) Check(item *BatchedPlanogramAudit) []string {
	value := item.Amount
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, b.Max))
	}
	return problems
}

type BatchedPlanogramAuditRequiredNameRule struct {
	Message string
}

var _ BatchedPlanogramAuditRule = (*BatchedPlanogramAuditRequiredNameRule)(nil)

func (b *BatchedPlanogramAuditRequiredNameRule) Check(item *BatchedPlanogramAudit) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedPlanogramAuditAllowedNameRule struct {
	Allowed []string
}

var _ BatchedPlanogramAuditRule = (*BatchedPlanogramAuditAllowedNameRule)(nil)

func (b *BatchedPlanogramAuditAllowedNameRule) Check(item *BatchedPlanogramAudit) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is unknown", item.Name)}
	}
	return []string{}
}

type BatchedPlanogramAuditCurrencyLengthRule struct {
	MaxLength int
}

var _ BatchedPlanogramAuditRule = (*BatchedPlanogramAuditCurrencyLengthRule)(nil)

func (b *BatchedPlanogramAuditCurrencyLengthRule) Check(item *BatchedPlanogramAudit) []string {
	size := len(item.Currency)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BatchedPlanogramAuditValidator runs every rule of a batched planogram audit.
type BatchedPlanogramAuditValidator struct {
	Rules []BatchedPlanogramAuditRule
}

func (b *BatchedPlanogramAuditValidator) Validate(item *BatchedPlanogramAudit) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BatchedPlanogramAuditValidator) RequireValid(item *BatchedPlanogramAudit) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedPlanogramAuditValidator) ValidateAll(items []*BatchedPlanogramAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedPlanogramAuditValidator() *BatchedPlanogramAuditValidator {
	return &BatchedPlanogramAuditValidator{
		Rules: []BatchedPlanogramAuditRule{
			&BatchedPlanogramAuditAmountRangeRule{Min: 0.8, Max: 2805.7},
			&BatchedPlanogramAuditRequiredNameRule{Message: "batched planogram audit needs a value"},
			&BatchedPlanogramAuditAllowedNameRule{Allowed: []string{"seasonal", "seasonal"}},
			&BatchedPlanogramAuditCurrencyLengthRule{MaxLength: 120},
		},
	}
}

// BatchedPlanogramAuditStore keeps batched planogram audits by code.
type BatchedPlanogramAuditStore interface {
	Find(code string) (*BatchedPlanogramAudit, bool)
	Save(item *BatchedPlanogramAudit)
	Remove(code string) bool
	List() []*BatchedPlanogramAudit
}

// MemoryBatchedPlanogramAuditStore keeps records in memory, in the order they were first saved.
type MemoryBatchedPlanogramAuditStore struct {
	Items map[string]*BatchedPlanogramAudit
	Order []string
}

var _ BatchedPlanogramAuditStore = (*MemoryBatchedPlanogramAuditStore)(nil)

func (m *MemoryBatchedPlanogramAuditStore) Find(code string) (*BatchedPlanogramAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedPlanogramAuditStore) Save(item *BatchedPlanogramAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedPlanogramAuditStore) Remove(code string) bool {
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

func (m *MemoryBatchedPlanogramAuditStore) List() []*BatchedPlanogramAudit {
	out := []*BatchedPlanogramAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedPlanogramAuditStore() BatchedPlanogramAuditStore {
	return &MemoryBatchedPlanogramAuditStore{Items: map[string]*BatchedPlanogramAudit{}, Order: []string{}}
}

// CachedBatchedPlanogramAuditStore serves reads from a short-lived cache in front of another store.
type CachedBatchedPlanogramAuditStore struct {
	Inner  BatchedPlanogramAuditStore
	Cache  *cache.TTLCache[*BatchedPlanogramAudit]
	Hits   int
	Misses int
}

var _ BatchedPlanogramAuditStore = (*CachedBatchedPlanogramAuditStore)(nil)

func (c *CachedBatchedPlanogramAuditStore) Find(code string) (*BatchedPlanogramAudit, bool) {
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

func (c *CachedBatchedPlanogramAuditStore) Save(item *BatchedPlanogramAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedPlanogramAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedPlanogramAuditStore) List() []*BatchedPlanogramAudit {
	return c.Inner.List()
}

func NewCachedBatchedPlanogramAuditStore(inner BatchedPlanogramAuditStore, ttl int, clockValue clock.Clock) BatchedPlanogramAuditStore {
	return &CachedBatchedPlanogramAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedPlanogramAudit](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedPlanogramAuditQuery selects batched planogram audits. Empty fields match all.
type BatchedPlanogramAuditQuery struct {
	Name          string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (b *BatchedPlanogramAuditQuery) Matches(item *BatchedPlanogramAudit) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.MarginRate < b.MinMarginRate {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedPlanogramAuditQuery) Apply(items []*BatchedPlanogramAudit) []*BatchedPlanogramAudit {
	matched := collections.Filter(items, func(candidate *BatchedPlanogramAudit) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedPlanogramAudits(store BatchedPlanogramAuditStore, query *BatchedPlanogramAuditQuery) []*BatchedPlanogramAudit {
	return query.Apply(store.List())
}

// BatchedPlanogramAuditAdjuster is one step of the batched planogram audit calculation.
type BatchedPlanogramAuditAdjuster interface {
	Describe() string
	Adjust(item *BatchedPlanogramAudit, value float64) float64
}

type BatchedPlanogramAuditMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ BatchedPlanogramAuditAdjuster = (*BatchedPlanogramAuditMarginRateOffsetAdjuster)(nil)

func (b *BatchedPlanogramAuditMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", b.Weight)
}

func (b *BatchedPlanogramAuditMarginRateOffsetAdjuster) Adjust(item *BatchedPlanogramAudit, value float64) float64 {
	return value + item.MarginRate*b.Weight
}

type PercentBatchedPlanogramAuditAdjuster struct {
	Percent float64
}

var _ BatchedPlanogramAuditAdjuster = (*PercentBatchedPlanogramAuditAdjuster)(nil)

func (p *PercentBatchedPlanogramAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBatchedPlanogramAuditAdjuster) Adjust(item *BatchedPlanogramAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapBatchedPlanogramAuditAdjuster struct {
	Cap float64
}

var _ BatchedPlanogramAuditAdjuster = (*CapBatchedPlanogramAuditAdjuster)(nil)

func (c *CapBatchedPlanogramAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedPlanogramAuditAdjuster) Adjust(item *BatchedPlanogramAudit, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumBatchedPlanogramAuditAdjuster struct {
	Minimum float64
}

var _ BatchedPlanogramAuditAdjuster = (*MinimumBatchedPlanogramAuditAdjuster)(nil)

func (m *MinimumBatchedPlanogramAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBatchedPlanogramAuditAdjuster) Adjust(item *BatchedPlanogramAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// BatchedPlanogramAuditEngine runs the batched planogram audit steps in order and keeps a trace of each.
type BatchedPlanogramAuditEngine struct {
	Steps   []BatchedPlanogramAuditAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedPlanogramAuditEngine) Run(item *BatchedPlanogramAudit) float64 {
	current := item.ProjectedValue()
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

func (b *BatchedPlanogramAuditEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedPlanogramAuditEngine) EvaluateAll(items []*BatchedPlanogramAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBatchedPlanogramAuditEngine() *BatchedPlanogramAuditEngine {
	return &BatchedPlanogramAuditEngine{
		Steps: []BatchedPlanogramAuditAdjuster{
			&BatchedPlanogramAuditMarginRateOffsetAdjuster{Weight: 1.36},
			&PercentBatchedPlanogramAuditAdjuster{Percent: 12.1},
			&CapBatchedPlanogramAuditAdjuster{Cap: 40453.0},
			&MinimumBatchedPlanogramAuditAdjuster{Minimum: 33.7},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 49116.2,
	}
}

// BatchedPlanogramAuditView how screens and exports show a batched planogram audit.
type BatchedPlanogramAuditView struct {
	CodeText    string
	Name        string
	Amount      string
	Currency    string
	Rate        string
	MarginRate  string
	MinimumText string
	Version     string
	StatusLabel string
}

func ToBatchedPlanogramAuditView(item *BatchedPlanogramAudit) *BatchedPlanogramAuditView {
	return &BatchedPlanogramAuditView{
		CodeText:    item.Code,
		Name:        text.Truncate(item.Name, 80),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Currency:    item.Currency,
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Version:     strconv.Itoa(item.Version),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedPlanogramAuditViews(items []*BatchedPlanogramAudit) []*BatchedPlanogramAuditView {
	views := []*BatchedPlanogramAuditView{}
	for _, item := range items {
		views = append(views, ToBatchedPlanogramAuditView(item))
	}
	return views
}

func SumBatchedPlanogramAuditView(view *BatchedPlanogramAuditView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return parsedAmount + parsedRate + parsedMarginRate, nil
}

// BatchedPlanogramAuditService moves batched planogram audits through their life cycle and keeps a journal of
// what it did.
type BatchedPlanogramAuditService struct {
	Store     BatchedPlanogramAuditStore
	Validator *BatchedPlanogramAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BatchedPlanogramAuditEngine
}

func (b *BatchedPlanogramAuditService) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedPlanogramAuditService) Start(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched planogram audit %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedPlanogramAuditStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (b *BatchedPlanogramAuditService) Retire(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched planogram audit %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedPlanogramAuditStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (b *BatchedPlanogramAuditService) Score(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("batched planogram audit %v not found", code)
	}
	result := b.Engine.Run(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BatchedPlanogramAuditService) Sweep(cutoff int) int {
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

func NewBatchedPlanogramAuditService(store BatchedPlanogramAuditStore, clockValue clock.Clock) *BatchedPlanogramAuditService {
	return &BatchedPlanogramAuditService{
		Store:     store,
		Validator: DefaultBatchedPlanogramAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBatchedPlanogramAuditEngine(),
	}
}

func MergeBatchedPlanogramAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeBatchedPlanogramAuditCode puts a batched planogram audit code in its canonical BPA- form.
func NormalizeBatchedPlanogramAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BPA-") {
		return clean
	}
	return fmt.Sprintf("BPA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func BatchedPlanogramAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
