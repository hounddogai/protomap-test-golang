package bundle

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

// RegionalCatalogFeedMilestoneStatus where a regional catalog feed milestone is in its life cycle.
type RegionalCatalogFeedMilestoneStatus string

const (
	RegionalCatalogFeedMilestoneStatusDraft     RegionalCatalogFeedMilestoneStatus = "draft"
	RegionalCatalogFeedMilestoneStatusPending   RegionalCatalogFeedMilestoneStatus = "pending"
	RegionalCatalogFeedMilestoneStatusActive    RegionalCatalogFeedMilestoneStatus = "active"
	RegionalCatalogFeedMilestoneStatusSuspended RegionalCatalogFeedMilestoneStatus = "suspended"
	RegionalCatalogFeedMilestoneStatusClosed    RegionalCatalogFeedMilestoneStatus = "closed"
)

// RegionalCatalogFeedMilestone is a regional catalog feed milestone as the catalog feed team keeps it.
type RegionalCatalogFeedMilestone struct {
	Code         string
	Label        string
	BatchSize    int
	Locale       string
	VendorID     string
	ReorderPoint int
	Pinned       bool
	Ratio        float64
	Status       RegionalCatalogFeedMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalCatalogFeedMilestone) IsTerminal() bool {
	switch r.Status {
	case RegionalCatalogFeedMilestoneStatusClosed:
		return true
	}
	return false
}

func (r *RegionalCatalogFeedMilestone) CanMoveTo(next RegionalCatalogFeedMilestoneStatus) bool {
	switch r.Status {
	case RegionalCatalogFeedMilestoneStatusDraft:
		switch next {
		case RegionalCatalogFeedMilestoneStatusPending, RegionalCatalogFeedMilestoneStatusSuspended:
			return true
		}
		return false
	case RegionalCatalogFeedMilestoneStatusPending:
		return next == RegionalCatalogFeedMilestoneStatusActive || next == RegionalCatalogFeedMilestoneStatusClosed
	case RegionalCatalogFeedMilestoneStatusActive:
		switch next {
		case RegionalCatalogFeedMilestoneStatusSuspended, RegionalCatalogFeedMilestoneStatusClosed:
			return true
		}
		return false
	case RegionalCatalogFeedMilestoneStatusSuspended:
		return next == RegionalCatalogFeedMilestoneStatusClosed
	}
	return false
}

func (r *RegionalCatalogFeedMilestone) MoveTo(next RegionalCatalogFeedMilestoneStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional catalog feed milestone %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalCatalogFeedMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Label)
}

func (r *RegionalCatalogFeedMilestone) NetTotal() float64 {
	return math.Round((float64(r.BatchSize)-r.Ratio)*100) / 100
}

func (r *RegionalCatalogFeedMilestone) Copy() *RegionalCatalogFeedMilestone {
	return &RegionalCatalogFeedMilestone{
		Code:         r.Code,
		Label:        r.Label,
		BatchSize:    r.BatchSize,
		Locale:       r.Locale,
		VendorID:     r.VendorID,
		ReorderPoint: r.ReorderPoint,
		Pinned:       r.Pinned,
		Ratio:        r.Ratio,
		Status:       r.Status,
	}
}

func (r *RegionalCatalogFeedMilestone) GroupKey() string {
	return text.Normalize(r.Locale)
}

// NewRegionalCatalogFeedMilestone starts a regional catalog feed milestone in status draft.
func NewRegionalCatalogFeedMilestone(code string, label string) *RegionalCatalogFeedMilestone {
	return &RegionalCatalogFeedMilestone{
		Code:         code,
		Label:        label,
		BatchSize:    0,
		Locale:       "",
		VendorID:     "",
		ReorderPoint: 0,
		Pinned:       false,
		Ratio:        0.0,
		Status:       RegionalCatalogFeedMilestoneStatusDraft,
	}
}

// RegionalCatalogFeedMilestoneRule is a rule a regional catalog feed milestone must pass. Check returns its
// problems, or none.
type RegionalCatalogFeedMilestoneRule interface {
	Check(item *RegionalCatalogFeedMilestone) []string
}

type RegionalCatalogFeedMilestoneRequiredLocaleRule struct {
	Message string
}

var _ RegionalCatalogFeedMilestoneRule = (*RegionalCatalogFeedMilestoneRequiredLocaleRule)(nil)

func (r *RegionalCatalogFeedMilestoneRequiredLocaleRule) Check(item *RegionalCatalogFeedMilestone) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalCatalogFeedMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ RegionalCatalogFeedMilestoneRule = (*RegionalCatalogFeedMilestoneCodeLengthRule)(nil)

func (r *RegionalCatalogFeedMilestoneCodeLengthRule) Check(item *RegionalCatalogFeedMilestone) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalCatalogFeedMilestoneRequiredVendorIDRule struct {
	Message string
}

var _ RegionalCatalogFeedMilestoneRule = (*RegionalCatalogFeedMilestoneRequiredVendorIDRule)(nil)

func (r *RegionalCatalogFeedMilestoneRequiredVendorIDRule) Check(item *RegionalCatalogFeedMilestone) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalCatalogFeedMilestoneLabelLengthRule struct {
	MaxLength int
}

var _ RegionalCatalogFeedMilestoneRule = (*RegionalCatalogFeedMilestoneLabelLengthRule)(nil)

func (r *RegionalCatalogFeedMilestoneLabelLengthRule) Check(item *RegionalCatalogFeedMilestone) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalCatalogFeedMilestoneBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ RegionalCatalogFeedMilestoneRule = (*RegionalCatalogFeedMilestoneBatchSizeRangeRule)(nil)

func (r *RegionalCatalogFeedMilestoneBatchSizeRangeRule) Check(item *RegionalCatalogFeedMilestone) []string {
	value := item.BatchSize
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalCatalogFeedMilestonePinnedGuardRule struct {
	Limit int
}

var _ RegionalCatalogFeedMilestoneRule = (*RegionalCatalogFeedMilestonePinnedGuardRule)(nil)

func (r *RegionalCatalogFeedMilestonePinnedGuardRule) Check(item *RegionalCatalogFeedMilestone) []string {
	if item.Pinned && item.BatchSize > r.Limit {
		return []string{fmt.Sprintf("batch size %v exceeds %v while pinned", item.BatchSize, r.Limit)}
	}
	return []string{}
}

// RegionalCatalogFeedMilestoneValidator runs every rule of a regional catalog feed milestone.
type RegionalCatalogFeedMilestoneValidator struct {
	Rules []RegionalCatalogFeedMilestoneRule
}

func (r *RegionalCatalogFeedMilestoneValidator) Validate(item *RegionalCatalogFeedMilestone) []string {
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

func (r *RegionalCatalogFeedMilestoneValidator) RequireValid(item *RegionalCatalogFeedMilestone) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalCatalogFeedMilestoneValidator) ValidateAll(items []*RegionalCatalogFeedMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalCatalogFeedMilestoneValidator() *RegionalCatalogFeedMilestoneValidator {
	return &RegionalCatalogFeedMilestoneValidator{
		Rules: []RegionalCatalogFeedMilestoneRule{
			&RegionalCatalogFeedMilestoneRequiredLocaleRule{
				Message: "regional catalog feed milestone needs an entry",
			},
			&RegionalCatalogFeedMilestoneCodeLengthRule{MaxLength: 16},
			&RegionalCatalogFeedMilestoneRequiredVendorIDRule{
				Message: "regional catalog feed milestone needs this field",
			},
			&RegionalCatalogFeedMilestoneLabelLengthRule{MaxLength: 86400},
			&RegionalCatalogFeedMilestoneBatchSizeRangeRule{Min: 16, Max: 80},
			&RegionalCatalogFeedMilestonePinnedGuardRule{Limit: 1000},
		},
	}
}

// RegionalCatalogFeedMilestoneStore keeps regional catalog feed milestones by code.
type RegionalCatalogFeedMilestoneStore interface {
	Find(code string) (*RegionalCatalogFeedMilestone, bool)
	Save(item *RegionalCatalogFeedMilestone)
	Remove(code string) bool
	List() []*RegionalCatalogFeedMilestone
}

// MemoryRegionalCatalogFeedMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryRegionalCatalogFeedMilestoneStore struct {
	Items map[string]*RegionalCatalogFeedMilestone
	Order []string
}

var _ RegionalCatalogFeedMilestoneStore = (*MemoryRegionalCatalogFeedMilestoneStore)(nil)

func (m *MemoryRegionalCatalogFeedMilestoneStore) Find(code string) (*RegionalCatalogFeedMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalCatalogFeedMilestoneStore) Save(item *RegionalCatalogFeedMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalCatalogFeedMilestoneStore) Remove(code string) bool {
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

func (m *MemoryRegionalCatalogFeedMilestoneStore) List() []*RegionalCatalogFeedMilestone {
	out := []*RegionalCatalogFeedMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalCatalogFeedMilestoneStore() RegionalCatalogFeedMilestoneStore {
	return &MemoryRegionalCatalogFeedMilestoneStore{
		Items: map[string]*RegionalCatalogFeedMilestone{},
		Order: []string{},
	}
}

// CachedRegionalCatalogFeedMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedRegionalCatalogFeedMilestoneStore struct {
	Inner  RegionalCatalogFeedMilestoneStore
	Cache  *cache.TTLCache[*RegionalCatalogFeedMilestone]
	Hits   int
	Misses int
}

var _ RegionalCatalogFeedMilestoneStore = (*CachedRegionalCatalogFeedMilestoneStore)(nil)

func (c *CachedRegionalCatalogFeedMilestoneStore) Find(code string) (*RegionalCatalogFeedMilestone, bool) {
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

func (c *CachedRegionalCatalogFeedMilestoneStore) Save(item *RegionalCatalogFeedMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalCatalogFeedMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalCatalogFeedMilestoneStore) List() []*RegionalCatalogFeedMilestone {
	return c.Inner.List()
}

func NewCachedRegionalCatalogFeedMilestoneStore(inner RegionalCatalogFeedMilestoneStore, ttl int, clockValue clock.Clock) RegionalCatalogFeedMilestoneStore {
	return &CachedRegionalCatalogFeedMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalCatalogFeedMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalCatalogFeedMilestoneQuery selects regional catalog feed milestones. Empty fields match all.
type RegionalCatalogFeedMilestoneQuery struct {
	Locale          string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (r *RegionalCatalogFeedMilestoneQuery) Matches(item *RegionalCatalogFeedMilestone) bool {
	if r.Locale != "" && text.Normalize(item.Locale) != text.Normalize(r.Locale) {
		return false
	}
	if item.ReorderPoint < r.MinReorderPoint {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalCatalogFeedMilestoneQuery) Apply(items []*RegionalCatalogFeedMilestone) []*RegionalCatalogFeedMilestone {
	matched := collections.Filter(items, func(candidate *RegionalCatalogFeedMilestone) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalCatalogFeedMilestones(store RegionalCatalogFeedMilestoneStore, query *RegionalCatalogFeedMilestoneQuery) []*RegionalCatalogFeedMilestone {
	return query.Apply(store.List())
}

// RegionalCatalogFeedMilestoneAdjuster is one step of the regional catalog feed milestone calculation.
type RegionalCatalogFeedMilestoneAdjuster interface {
	Describe() string
	Adjust(item *RegionalCatalogFeedMilestone, value float64) float64
}

type CapRegionalCatalogFeedMilestoneAdjuster struct {
	Cap float64
}

var _ RegionalCatalogFeedMilestoneAdjuster = (*CapRegionalCatalogFeedMilestoneAdjuster)(nil)

func (c *CapRegionalCatalogFeedMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalCatalogFeedMilestoneAdjuster) Adjust(item *RegionalCatalogFeedMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type RegionalCatalogFeedMilestoneReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ RegionalCatalogFeedMilestoneAdjuster = (*RegionalCatalogFeedMilestoneReorderPointOffsetAdjuster)(nil)

func (r *RegionalCatalogFeedMilestoneReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", r.Weight)
}

func (r *RegionalCatalogFeedMilestoneReorderPointOffsetAdjuster) Adjust(item *RegionalCatalogFeedMilestone, value float64) float64 {
	return value + float64(item.ReorderPoint)*r.Weight
}

type LocaleRegionalCatalogFeedMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ RegionalCatalogFeedMilestoneAdjuster = (*LocaleRegionalCatalogFeedMilestoneAdjuster)(nil)

func (l *LocaleRegionalCatalogFeedMilestoneAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleRegionalCatalogFeedMilestoneAdjuster) Adjust(item *RegionalCatalogFeedMilestone, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentRegionalCatalogFeedMilestoneAdjuster struct {
	Percent float64
}

var _ RegionalCatalogFeedMilestoneAdjuster = (*PercentRegionalCatalogFeedMilestoneAdjuster)(nil)

func (p *PercentRegionalCatalogFeedMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalCatalogFeedMilestoneAdjuster) Adjust(item *RegionalCatalogFeedMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredRegionalCatalogFeedMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalCatalogFeedMilestoneAdjuster = (*TieredRegionalCatalogFeedMilestoneAdjuster)(nil)

func (trcfma *TieredRegionalCatalogFeedMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trcfma.Bounds))
}

func (trcfma *TieredRegionalCatalogFeedMilestoneAdjuster) Adjust(item *RegionalCatalogFeedMilestone, value float64) float64 {
	for index := range len(trcfma.Bounds) {
		if value <= trcfma.Bounds[index] && index < len(trcfma.Rates) {
			return value * trcfma.Rates[index]
		}
	}
	return value
}

// RegionalCatalogFeedMilestoneEngine runs the regional catalog feed milestone steps in order and keeps a
// trace of each.
type RegionalCatalogFeedMilestoneEngine struct {
	Steps   []RegionalCatalogFeedMilestoneAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalCatalogFeedMilestoneEngine) Evaluate(item *RegionalCatalogFeedMilestone) float64 {
	current := item.NetTotal()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalCatalogFeedMilestoneEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalCatalogFeedMilestoneEngine) EvaluateAll(items []*RegionalCatalogFeedMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRegionalCatalogFeedMilestoneEngine() *RegionalCatalogFeedMilestoneEngine {
	return &RegionalCatalogFeedMilestoneEngine{
		Steps: []RegionalCatalogFeedMilestoneAdjuster{
			&CapRegionalCatalogFeedMilestoneAdjuster{Cap: 9917.0},
			&RegionalCatalogFeedMilestoneReorderPointOffsetAdjuster{Weight: 0.29},
			&LocaleRegionalCatalogFeedMilestoneAdjuster{
				Factors: map[string]float64{"retail": 1.22, "central": 1.13, "south": 0.92},
			},
			&PercentRegionalCatalogFeedMilestoneAdjuster{Percent: 4.9},
			&TieredRegionalCatalogFeedMilestoneAdjuster{
				Bounds: []float64{3573.0, 4821.0},
				Rates:  []float64{1.03, 0.82},
			},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 78424.1,
	}
}

// RegionalCatalogFeedMilestoneReport totals of regional catalog feed milestones by locale.
type RegionalCatalogFeedMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalCatalogFeedMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalCatalogFeedMilestoneReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"locale", "count", "total", "share"})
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

func BuildRegionalCatalogFeedMilestoneReport(title string, items []*RegionalCatalogFeedMilestone, clockValue clock.Clock) *RegionalCatalogFeedMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &RegionalCatalogFeedMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RegionalCatalogFeedMilestoneService moves regional catalog feed milestones through their life cycle and
// keeps a journal of what it did.
type RegionalCatalogFeedMilestoneService struct {
	Store     RegionalCatalogFeedMilestoneStore
	Validator *RegionalCatalogFeedMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RegionalCatalogFeedMilestoneEngine
}

func (r *RegionalCatalogFeedMilestoneService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalCatalogFeedMilestoneService) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional catalog feed milestone %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalCatalogFeedMilestoneStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (r *RegionalCatalogFeedMilestoneService) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional catalog feed milestone %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalCatalogFeedMilestoneStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (r *RegionalCatalogFeedMilestoneService) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("regional catalog feed milestone %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RegionalCatalogFeedMilestoneService) Audit(cutoff int) int {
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

func NewRegionalCatalogFeedMilestoneService(store RegionalCatalogFeedMilestoneStore, clockValue clock.Clock) *RegionalCatalogFeedMilestoneService {
	return &RegionalCatalogFeedMilestoneService{
		Store:     store,
		Validator: DefaultRegionalCatalogFeedMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRegionalCatalogFeedMilestoneEngine(),
	}
}

// ProbeRegionalCatalogFeedMilestone runs the default retry policy against a probe that succeeds late.
func ProbeRegionalCatalogFeedMilestone() int {
	policy := retry.DefaultPolicy("regional-catalog-feed-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyRegionalCatalogFeedMilestone names the band a regional catalog feed milestone score falls in.
func ClassifyRegionalCatalogFeedMilestone(score float64) string {
	if score < 8.3 {
		return "low"
	}
	if score < 39.8 {
		return "watch"
	}
	if score < 51.1 {
		return "medium"
	}
	if score < 87.8 {
		return "elevated"
	}
	return "minimal"
}

func RegionalCatalogFeedMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.76
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func RegionalCatalogFeedMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
