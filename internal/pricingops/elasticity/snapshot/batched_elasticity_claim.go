package snapshot

import (
	"fmt"
	"maps"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedElasticityClaimStatus where a batched elasticity claim is in its life cycle.
type BatchedElasticityClaimStatus string

const (
	BatchedElasticityClaimStatusNew     BatchedElasticityClaimStatus = "new"
	BatchedElasticityClaimStatusQueued  BatchedElasticityClaimStatus = "queued"
	BatchedElasticityClaimStatusRunning BatchedElasticityClaimStatus = "running"
	BatchedElasticityClaimStatusDone    BatchedElasticityClaimStatus = "done"
	BatchedElasticityClaimStatusFailed  BatchedElasticityClaimStatus = "failed"
)

// BatchedElasticityClaim is a batched elasticity claim as the elasticity team keeps it.
type BatchedElasticityClaim struct {
	Code      string
	Label     string
	UpdatedAt int
	Channel   string
	Currency  string
	Margin    float64
	Status    BatchedElasticityClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedElasticityClaim) IsTerminal() bool {
	switch b.Status {
	case BatchedElasticityClaimStatusFailed:
		return true
	}
	return false
}

func (b *BatchedElasticityClaim) CanMoveTo(next BatchedElasticityClaimStatus) bool {
	switch b.Status {
	case BatchedElasticityClaimStatusNew:
		return next == BatchedElasticityClaimStatusQueued || next == BatchedElasticityClaimStatusRunning
	case BatchedElasticityClaimStatusQueued:
		switch next {
		case BatchedElasticityClaimStatusDone:
			return true
		}
		return false
	case BatchedElasticityClaimStatusRunning:
		return next == BatchedElasticityClaimStatusDone
	case BatchedElasticityClaimStatusDone:
		return next == BatchedElasticityClaimStatusFailed
	}
	return false
}

func (b *BatchedElasticityClaim) MoveTo(next BatchedElasticityClaimStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched elasticity claim %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (b *BatchedElasticityClaim) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Label)
}

func (b *BatchedElasticityClaim) ProjectedTotal() float64 {
	return math.Round((float64(b.UpdatedAt)-b.Margin)*100) / 100
}

func (b *BatchedElasticityClaim) Copy() *BatchedElasticityClaim {
	return &BatchedElasticityClaim{
		Code:      b.Code,
		Label:     b.Label,
		UpdatedAt: b.UpdatedAt,
		Channel:   b.Channel,
		Currency:  b.Currency,
		Margin:    b.Margin,
		Status:    b.Status,
	}
}

func (b *BatchedElasticityClaim) GroupKey() string {
	return text.Normalize(b.Channel)
}

// NewBatchedElasticityClaim starts a batched elasticity claim in status new.
func NewBatchedElasticityClaim(code string, label string) *BatchedElasticityClaim {
	return &BatchedElasticityClaim{
		Code:      code,
		Label:     label,
		UpdatedAt: 0,
		Channel:   "",
		Currency:  "",
		Margin:    0.0,
		Status:    BatchedElasticityClaimStatusNew,
	}
}

// BatchedElasticityClaimRule is a rule a batched elasticity claim must pass. Check returns its problems, or
// none.
type BatchedElasticityClaimRule interface {
	Check(item *BatchedElasticityClaim) []string
}

type BatchedElasticityClaimMarginRangeRule struct {
	Min float64
	Max float64
}

var _ BatchedElasticityClaimRule = (*BatchedElasticityClaimMarginRangeRule)(nil)

func (b *BatchedElasticityClaimMarginRangeRule) Check(item *BatchedElasticityClaim) []string {
	value := item.Margin
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BatchedElasticityClaimRequiredChannelRule struct {
	Message string
}

var _ BatchedElasticityClaimRule = (*BatchedElasticityClaimRequiredChannelRule)(nil)

func (b *BatchedElasticityClaimRequiredChannelRule) Check(item *BatchedElasticityClaim) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedElasticityClaimAllowedCurrencyRule struct {
	Allowed []string
}

var _ BatchedElasticityClaimRule = (*BatchedElasticityClaimAllowedCurrencyRule)(nil)

func (b *BatchedElasticityClaimAllowedCurrencyRule) Check(item *BatchedElasticityClaim) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Currency)) {
		return []string{fmt.Sprintf("currency %v is blocked", item.Currency)}
	}
	return []string{}
}

type BatchedElasticityClaimLabelLengthRule struct {
	MaxLength int
}

var _ BatchedElasticityClaimRule = (*BatchedElasticityClaimLabelLengthRule)(nil)

func (b *BatchedElasticityClaimLabelLengthRule) Check(item *BatchedElasticityClaim) []string {
	size := len(item.Label)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedElasticityClaimCodeLengthRule struct {
	MaxLength int
}

var _ BatchedElasticityClaimRule = (*BatchedElasticityClaimCodeLengthRule)(nil)

func (b *BatchedElasticityClaimCodeLengthRule) Check(item *BatchedElasticityClaim) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BatchedElasticityClaimValidator runs every rule of a batched elasticity claim.
type BatchedElasticityClaimValidator struct {
	Rules []BatchedElasticityClaimRule
}

func (b *BatchedElasticityClaimValidator) Validate(item *BatchedElasticityClaim) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedElasticityClaimValidator) RequireValid(item *BatchedElasticityClaim) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedElasticityClaimValidator) ValidateAll(items []*BatchedElasticityClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedElasticityClaimValidator() *BatchedElasticityClaimValidator {
	return &BatchedElasticityClaimValidator{
		Rules: []BatchedElasticityClaimRule{
			&BatchedElasticityClaimMarginRangeRule{Min: 1.2, Max: 4550.6},
			&BatchedElasticityClaimRequiredChannelRule{Message: "batched elasticity claim needs a value"},
			&BatchedElasticityClaimAllowedCurrencyRule{Allowed: []string{}},
			&BatchedElasticityClaimLabelLengthRule{MaxLength: 3600},
			&BatchedElasticityClaimCodeLengthRule{MaxLength: 32},
		},
	}
}

// BatchedElasticityClaimStore keeps batched elasticity claims by code.
type BatchedElasticityClaimStore interface {
	Find(code string) (*BatchedElasticityClaim, bool)
	Save(item *BatchedElasticityClaim)
	Remove(code string) bool
	List() []*BatchedElasticityClaim
}

// MemoryBatchedElasticityClaimStore keeps records in memory, in the order they were first saved.
type MemoryBatchedElasticityClaimStore struct {
	Items map[string]*BatchedElasticityClaim
	Order []string
}

var _ BatchedElasticityClaimStore = (*MemoryBatchedElasticityClaimStore)(nil)

func (m *MemoryBatchedElasticityClaimStore) Find(code string) (*BatchedElasticityClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedElasticityClaimStore) Save(item *BatchedElasticityClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedElasticityClaimStore) Remove(code string) bool {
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

func (m *MemoryBatchedElasticityClaimStore) List() []*BatchedElasticityClaim {
	out := []*BatchedElasticityClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedElasticityClaimStore() BatchedElasticityClaimStore {
	return &MemoryBatchedElasticityClaimStore{Items: map[string]*BatchedElasticityClaim{}, Order: []string{}}
}

// CachedBatchedElasticityClaimStore serves reads from a short-lived cache in front of another store.
type CachedBatchedElasticityClaimStore struct {
	Inner  BatchedElasticityClaimStore
	Cache  *cache.TTLCache[*BatchedElasticityClaim]
	Hits   int
	Misses int
}

var _ BatchedElasticityClaimStore = (*CachedBatchedElasticityClaimStore)(nil)

func (c *CachedBatchedElasticityClaimStore) Find(code string) (*BatchedElasticityClaim, bool) {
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

func (c *CachedBatchedElasticityClaimStore) Save(item *BatchedElasticityClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedElasticityClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedElasticityClaimStore) List() []*BatchedElasticityClaim {
	return c.Inner.List()
}

func NewCachedBatchedElasticityClaimStore(inner BatchedElasticityClaimStore, ttl int, clockValue clock.Clock) BatchedElasticityClaimStore {
	return &CachedBatchedElasticityClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedElasticityClaim](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedElasticityClaimQuery selects batched elasticity claims. Empty fields match all.
type BatchedElasticityClaimQuery struct {
	Channel   string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (b *BatchedElasticityClaimQuery) Matches(item *BatchedElasticityClaim) bool {
	if b.Channel != "" && text.Normalize(item.Channel) != text.Normalize(b.Channel) {
		return false
	}
	if item.Margin < b.MinMargin {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedElasticityClaimQuery) Apply(items []*BatchedElasticityClaim) []*BatchedElasticityClaim {
	matched := collections.Filter(items, func(candidate *BatchedElasticityClaim) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedElasticityClaims(store BatchedElasticityClaimStore, query *BatchedElasticityClaimQuery) []*BatchedElasticityClaim {
	return query.Apply(store.List())
}

// BatchedElasticityClaimView how screens and exports show a batched elasticity claim.
type BatchedElasticityClaimView struct {
	Code          string
	LabelText     string
	UpdatedAtText string
	Channel       string
	CurrencyText  string
	Margin        string
	StatusLabel   string
}

func ToBatchedElasticityClaimView(item *BatchedElasticityClaim) *BatchedElasticityClaimView {
	return &BatchedElasticityClaimView{
		Code:          item.Code,
		LabelText:     item.Label,
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		Channel:       item.Channel,
		CurrencyText:  item.Currency,
		Margin:        strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedElasticityClaimViews(items []*BatchedElasticityClaim) []*BatchedElasticityClaimView {
	views := []*BatchedElasticityClaimView{}
	for _, item := range items {
		views = append(views, ToBatchedElasticityClaimView(item))
	}
	return views
}

func SumBatchedElasticityClaimView(view *BatchedElasticityClaimView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedMargin, nil
}

// BatchedElasticityClaimReport totals of batched elasticity claims by channel.
type BatchedElasticityClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedElasticityClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedElasticityClaimReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBatchedElasticityClaimReport(title string, items []*BatchedElasticityClaim, clockValue clock.Clock) *BatchedElasticityClaimReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &BatchedElasticityClaimReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// BatchedElasticityClaimDesk moves batched elasticity claims through their life cycle and keeps a journal of
// what it did.
type BatchedElasticityClaimDesk struct {
	Store     BatchedElasticityClaimStore
	Validator *BatchedElasticityClaimValidator
	Clock     clock.Clock
	Journal   []string
}

func (b *BatchedElasticityClaimDesk) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedElasticityClaimDesk) Open(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched elasticity claim %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BatchedElasticityClaimStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (b *BatchedElasticityClaimDesk) Retire(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched elasticity claim %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BatchedElasticityClaimStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (b *BatchedElasticityClaimDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewBatchedElasticityClaimDesk(store BatchedElasticityClaimStore, clockValue clock.Clock) *BatchedElasticityClaimDesk {
	return &BatchedElasticityClaimDesk{
		Store:     store,
		Validator: DefaultBatchedElasticityClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// BatchedElasticityClaimBudgetFit counts how many amounts fit in a budget of 43811.0, in order.
func BatchedElasticityClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 43811.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func BatchedElasticityClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.61
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func BatchedElasticityClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ProbeBatchedElasticityClaim runs the default retry policy against a probe that succeeds late.
func ProbeBatchedElasticityClaim() int {
	policy := retry.DefaultPolicy("batched-elasticity-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
