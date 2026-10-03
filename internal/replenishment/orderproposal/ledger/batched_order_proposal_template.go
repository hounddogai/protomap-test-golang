package ledger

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedOrderProposalTemplateStatus where a batched order proposal template is in its life cycle.
type BatchedOrderProposalTemplateStatus string

const (
	BatchedOrderProposalTemplateStatusIdle     BatchedOrderProposalTemplateStatus = "idle"
	BatchedOrderProposalTemplateStatusWarming  BatchedOrderProposalTemplateStatus = "warming"
	BatchedOrderProposalTemplateStatusReady    BatchedOrderProposalTemplateStatus = "ready"
	BatchedOrderProposalTemplateStatusDraining BatchedOrderProposalTemplateStatus = "draining"
	BatchedOrderProposalTemplateStatusStopped  BatchedOrderProposalTemplateStatus = "stopped"
)

// BatchedOrderProposalTemplate is a batched order proposal template. Its code is unique within a tenant.
type BatchedOrderProposalTemplate struct {
	Code         string
	Title        string
	PackSize     int
	Capacity     int
	TaxCode      string
	ReorderPoint int
	Phone        string
	Discount     float64
	Status       BatchedOrderProposalTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedOrderProposalTemplate) IsTerminal() bool {
	switch b.Status {
	case BatchedOrderProposalTemplateStatusStopped:
		return true
	}
	return false
}

func (b *BatchedOrderProposalTemplate) CanMoveTo(next BatchedOrderProposalTemplateStatus) bool {
	switch b.Status {
	case BatchedOrderProposalTemplateStatusIdle:
		return next == BatchedOrderProposalTemplateStatusDraining || next == BatchedOrderProposalTemplateStatusStopped
	case BatchedOrderProposalTemplateStatusWarming:
		return next == BatchedOrderProposalTemplateStatusDraining
	case BatchedOrderProposalTemplateStatusReady:
		return next == BatchedOrderProposalTemplateStatusStopped
	case BatchedOrderProposalTemplateStatusDraining:
		switch next {
		case BatchedOrderProposalTemplateStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedOrderProposalTemplate) MoveTo(next BatchedOrderProposalTemplateStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched order proposal template %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedOrderProposalTemplate) Label() string {
	return fmt.Sprintf("%v %v", "batched order proposal template", b.Code)
}

func (b *BatchedOrderProposalTemplate) AdjustedVolume() float64 {
	return math.Round(b.Discount*float64(b.Capacity)*100) / 100
}

func (b *BatchedOrderProposalTemplate) Copy() *BatchedOrderProposalTemplate {
	return &BatchedOrderProposalTemplate{
		Code:         b.Code,
		Title:        b.Title,
		PackSize:     b.PackSize,
		Capacity:     b.Capacity,
		TaxCode:      b.TaxCode,
		ReorderPoint: b.ReorderPoint,
		Phone:        b.Phone,
		Discount:     b.Discount,
		Status:       b.Status,
	}
}

func (b *BatchedOrderProposalTemplate) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBatchedOrderProposalTemplate starts a batched order proposal template in status idle.
func NewBatchedOrderProposalTemplate(code string, title string) *BatchedOrderProposalTemplate {
	return &BatchedOrderProposalTemplate{
		Code:         code,
		Title:        title,
		PackSize:     0,
		Capacity:     0,
		TaxCode:      "",
		ReorderPoint: 0,
		Phone:        "",
		Discount:     0.0,
		Status:       BatchedOrderProposalTemplateStatusIdle,
	}
}

// BatchedOrderProposalTemplateRule is a rule a batched order proposal template must pass. Check returns its
// problems, or none.
type BatchedOrderProposalTemplateRule interface {
	Check(item *BatchedOrderProposalTemplate) []string
}

type BatchedOrderProposalTemplateDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ BatchedOrderProposalTemplateRule = (*BatchedOrderProposalTemplateDiscountRangeRule)(nil)

func (b *BatchedOrderProposalTemplateDiscountRangeRule) Check(item *BatchedOrderProposalTemplate) []string {
	value := item.Discount
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, b.Max))
	}
	return problems
}

type BatchedOrderProposalTemplateRequiredTitleRule struct {
	Message string
}

var _ BatchedOrderProposalTemplateRule = (*BatchedOrderProposalTemplateRequiredTitleRule)(nil)

func (b *BatchedOrderProposalTemplateRequiredTitleRule) Check(item *BatchedOrderProposalTemplate) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedOrderProposalTemplatePhoneLengthRule struct {
	MaxLength int
}

var _ BatchedOrderProposalTemplateRule = (*BatchedOrderProposalTemplatePhoneLengthRule)(nil)

func (b *BatchedOrderProposalTemplatePhoneLengthRule) Check(item *BatchedOrderProposalTemplate) []string {
	size := len(item.Phone)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BatchedOrderProposalTemplateValidator runs every rule of a batched order proposal template.
type BatchedOrderProposalTemplateValidator struct {
	Rules []BatchedOrderProposalTemplateRule
}

func (b *BatchedOrderProposalTemplateValidator) Validate(item *BatchedOrderProposalTemplate) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedOrderProposalTemplateValidator) RequireValid(item *BatchedOrderProposalTemplate) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedOrderProposalTemplateValidator) ValidateAll(items []*BatchedOrderProposalTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedOrderProposalTemplateValidator() *BatchedOrderProposalTemplateValidator {
	return &BatchedOrderProposalTemplateValidator{
		Rules: []BatchedOrderProposalTemplateRule{
			&BatchedOrderProposalTemplateDiscountRangeRule{Min: 1.9, Max: 4190.2},
			&BatchedOrderProposalTemplateRequiredTitleRule{
				Message: "batched order proposal template needs this field",
			},
			&BatchedOrderProposalTemplatePhoneLengthRule{MaxLength: 3600},
		},
	}
}

// BatchedOrderProposalTemplateStore keeps batched order proposal templates by code.
type BatchedOrderProposalTemplateStore interface {
	Find(code string) (*BatchedOrderProposalTemplate, bool)
	Save(item *BatchedOrderProposalTemplate)
	Remove(code string) bool
	List() []*BatchedOrderProposalTemplate
}

// MemoryBatchedOrderProposalTemplateStore keeps records in memory, in the order they were first saved.
type MemoryBatchedOrderProposalTemplateStore struct {
	Items map[string]*BatchedOrderProposalTemplate
	Order []string
}

var _ BatchedOrderProposalTemplateStore = (*MemoryBatchedOrderProposalTemplateStore)(nil)

func (m *MemoryBatchedOrderProposalTemplateStore) Find(code string) (*BatchedOrderProposalTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedOrderProposalTemplateStore) Save(item *BatchedOrderProposalTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedOrderProposalTemplateStore) Remove(code string) bool {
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

func (m *MemoryBatchedOrderProposalTemplateStore) List() []*BatchedOrderProposalTemplate {
	out := []*BatchedOrderProposalTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedOrderProposalTemplateStore() BatchedOrderProposalTemplateStore {
	return &MemoryBatchedOrderProposalTemplateStore{
		Items: map[string]*BatchedOrderProposalTemplate{},
		Order: []string{},
	}
}

// CachedBatchedOrderProposalTemplateStore serves reads from a short-lived cache in front of another store.
type CachedBatchedOrderProposalTemplateStore struct {
	Inner  BatchedOrderProposalTemplateStore
	Cache  *cache.TTLCache[*BatchedOrderProposalTemplate]
	Hits   int
	Misses int
}

var _ BatchedOrderProposalTemplateStore = (*CachedBatchedOrderProposalTemplateStore)(nil)

func (c *CachedBatchedOrderProposalTemplateStore) Find(code string) (*BatchedOrderProposalTemplate, bool) {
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

func (c *CachedBatchedOrderProposalTemplateStore) Save(item *BatchedOrderProposalTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedOrderProposalTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedOrderProposalTemplateStore) List() []*BatchedOrderProposalTemplate {
	return c.Inner.List()
}

func NewCachedBatchedOrderProposalTemplateStore(inner BatchedOrderProposalTemplateStore, ttl int, clockValue clock.Clock) BatchedOrderProposalTemplateStore {
	return &CachedBatchedOrderProposalTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedOrderProposalTemplate](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedOrderProposalTemplateQuery selects batched order proposal templates. Empty fields match all.
type BatchedOrderProposalTemplateQuery struct {
	Title       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (b *BatchedOrderProposalTemplateQuery) Matches(item *BatchedOrderProposalTemplate) bool {
	if b.Title != "" && text.Normalize(item.Title) != text.Normalize(b.Title) {
		return false
	}
	if item.PackSize < b.MinPackSize {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedOrderProposalTemplateQuery) Apply(items []*BatchedOrderProposalTemplate) []*BatchedOrderProposalTemplate {
	matched := collections.Filter(items, func(candidate *BatchedOrderProposalTemplate) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedOrderProposalTemplates(store BatchedOrderProposalTemplateStore, query *BatchedOrderProposalTemplateQuery) []*BatchedOrderProposalTemplate {
	return query.Apply(store.List())
}

// BatchedOrderProposalTemplateFactor is one step of the batched order proposal template calculation.
type BatchedOrderProposalTemplateFactor interface {
	Describe() string
	Adjust(item *BatchedOrderProposalTemplate, value float64) float64
}

type CapBatchedOrderProposalTemplateAdjuster struct {
	Cap float64
}

var _ BatchedOrderProposalTemplateFactor = (*CapBatchedOrderProposalTemplateAdjuster)(nil)

func (c *CapBatchedOrderProposalTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedOrderProposalTemplateAdjuster) Adjust(item *BatchedOrderProposalTemplate, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingBatchedOrderProposalTemplateAdjuster struct {
	Step float64
}

var _ BatchedOrderProposalTemplateFactor = (*RoundingBatchedOrderProposalTemplateAdjuster)(nil)

func (r *RoundingBatchedOrderProposalTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedOrderProposalTemplateAdjuster) Adjust(item *BatchedOrderProposalTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredBatchedOrderProposalTemplateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BatchedOrderProposalTemplateFactor = (*TieredBatchedOrderProposalTemplateAdjuster)(nil)

func (tbopta *TieredBatchedOrderProposalTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbopta.Bounds))
}

func (tbopta *TieredBatchedOrderProposalTemplateAdjuster) Adjust(item *BatchedOrderProposalTemplate, value float64) float64 {
	for index := range len(tbopta.Bounds) {
		if value <= tbopta.Bounds[index] && index < len(tbopta.Rates) {
			return value * tbopta.Rates[index]
		}
	}
	return value
}

type FlaggedBatchedOrderProposalTemplateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BatchedOrderProposalTemplateFactor = (*FlaggedBatchedOrderProposalTemplateAdjuster)(nil)

func (f *FlaggedBatchedOrderProposalTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBatchedOrderProposalTemplateAdjuster) Adjust(item *BatchedOrderProposalTemplate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TitleBatchedOrderProposalTemplateAdjuster struct {
	Factors map[string]float64
}

var _ BatchedOrderProposalTemplateFactor = (*TitleBatchedOrderProposalTemplateAdjuster)(nil)

func (tbopta *TitleBatchedOrderProposalTemplateAdjuster) Describe() string {
	return "by title"
}

func (tbopta *TitleBatchedOrderProposalTemplateAdjuster) Adjust(item *BatchedOrderProposalTemplate, value float64) float64 {
	factor, ok := tbopta.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// BatchedOrderProposalTemplateEngine runs the batched order proposal template steps in order and keeps a
// trace of each.
type BatchedOrderProposalTemplateEngine struct {
	Steps   []BatchedOrderProposalTemplateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedOrderProposalTemplateEngine) Run(item *BatchedOrderProposalTemplate) float64 {
	current := item.AdjustedVolume()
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

func (b *BatchedOrderProposalTemplateEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedOrderProposalTemplateEngine) EvaluateAll(items []*BatchedOrderProposalTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBatchedOrderProposalTemplateEngine(flagsValue *flags.Registry) *BatchedOrderProposalTemplateEngine {
	return &BatchedOrderProposalTemplateEngine{
		Steps: []BatchedOrderProposalTemplateFactor{
			&CapBatchedOrderProposalTemplateAdjuster{Cap: 21188.0},
			&RoundingBatchedOrderProposalTemplateAdjuster{Step: 1.0},
			&TieredBatchedOrderProposalTemplateAdjuster{
				Bounds: []float64{299.0, 6322.0},
				Rates:  []float64{1.11, 1.12},
			},
			&FlaggedBatchedOrderProposalTemplateAdjuster{
				Flags:   flagsValue,
				Flag:    "batched-order-proposal-template-primary",
				Percent: 7.5,
			},
			&TitleBatchedOrderProposalTemplateAdjuster{Factors: map[string]float64{"retail": 1.07}},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 61578.4,
	}
}

// BatchedOrderProposalTemplateView how screens and exports show a batched order proposal template.
type BatchedOrderProposalTemplateView struct {
	Code             string
	Title            string
	PackSizeText     string
	CapacityText     string
	TaxCode          string
	ReorderPointText string
	Phone            string
	Discount         string
	StatusLabel      string
}

func ToBatchedOrderProposalTemplateView(item *BatchedOrderProposalTemplate) *BatchedOrderProposalTemplateView {
	return &BatchedOrderProposalTemplateView{
		Code:             item.Code,
		Title:            item.Title,
		PackSizeText:     strconv.Itoa(item.PackSize),
		CapacityText:     strconv.Itoa(item.Capacity),
		TaxCode:          item.TaxCode,
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		Phone:            text.Truncate(item.Phone, 40),
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedOrderProposalTemplateViews(items []*BatchedOrderProposalTemplate) []*BatchedOrderProposalTemplateView {
	views := []*BatchedOrderProposalTemplateView{}
	for _, item := range items {
		views = append(views, ToBatchedOrderProposalTemplateView(item))
	}
	return views
}

func SumBatchedOrderProposalTemplateView(view *BatchedOrderProposalTemplateView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedCapacity) + float64(parsedReorderPoint), nil
}

// BatchedOrderProposalTemplateReport totals of batched order proposal templates by title.
type BatchedOrderProposalTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BatchedOrderProposalTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BatchedOrderProposalTemplateReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"title", "count", "total", "share"})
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

func BuildBatchedOrderProposalTemplateReport(title string, items []*BatchedOrderProposalTemplate, clockValue clock.Clock) *BatchedOrderProposalTemplateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &BatchedOrderProposalTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeBatchedOrderProposalTemplateCode puts a batched order proposal template code in its canonical
// BOPT- form.
func NormalizeBatchedOrderProposalTemplateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BOPT-") {
		return clean
	}
	return fmt.Sprintf("BOPT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeBatchedOrderProposalTemplate runs the default retry policy against a probe that succeeds late.
func ProbeBatchedOrderProposalTemplate() int {
	policy := retry.DefaultPolicy("batched-order-proposal-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyBatchedOrderProposalTemplate names the band a batched order proposal template score falls in.
func ClassifyBatchedOrderProposalTemplate(score float64) string {
	if score < 39.4 {
		return "minimal"
	}
	if score < 41.8 {
		return "elevated"
	}
	if score < 63.4 {
		return "watch"
	}
	return "ok"
}

func BatchedOrderProposalTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
