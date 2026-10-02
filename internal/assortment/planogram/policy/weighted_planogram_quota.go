package policy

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedPlanogramQuotaStatus where a weighted planogram quota is in its life cycle.
type WeightedPlanogramQuotaStatus string

const (
	WeightedPlanogramQuotaStatusRequested WeightedPlanogramQuotaStatus = "requested"
	WeightedPlanogramQuotaStatusGranted   WeightedPlanogramQuotaStatus = "granted"
	WeightedPlanogramQuotaStatusRevoked   WeightedPlanogramQuotaStatus = "revoked"
	WeightedPlanogramQuotaStatusExpired   WeightedPlanogramQuotaStatus = "expired"
)

// WeightedPlanogramQuota is one weighted planogram quota, with what the planners need to act on it.
type WeightedPlanogramQuota struct {
	Code            string
	Label           string
	Name            string
	Attributes      map[string]string
	Maximum         float64
	DurationMinutes int
	ExpiresAt       int
	Status          WeightedPlanogramQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedPlanogramQuota) IsTerminal() bool {
	switch w.Status {
	case WeightedPlanogramQuotaStatusExpired:
		return true
	}
	return false
}

func (w *WeightedPlanogramQuota) CanMoveTo(next WeightedPlanogramQuotaStatus) bool {
	switch w.Status {
	case WeightedPlanogramQuotaStatusRequested:
		return next == WeightedPlanogramQuotaStatusExpired
	case WeightedPlanogramQuotaStatusGranted:
		return next == WeightedPlanogramQuotaStatusRevoked || next == WeightedPlanogramQuotaStatusExpired
	case WeightedPlanogramQuotaStatusRevoked:
		switch next {
		case WeightedPlanogramQuotaStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedPlanogramQuota) MoveTo(next WeightedPlanogramQuotaStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted planogram quota %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (w *WeightedPlanogramQuota) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", w.Code, w.Label)
}

func (w *WeightedPlanogramQuota) Attribute(key string, fallback string) string {
	found, ok := w.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (w *WeightedPlanogramQuota) EffectiveValue() float64 {
	return math.Round((w.Maximum-float64(w.ExpiresAt))*100) / 100
}

func (w *WeightedPlanogramQuota) Copy() *WeightedPlanogramQuota {
	return &WeightedPlanogramQuota{
		Code:            w.Code,
		Label:           w.Label,
		Name:            w.Name,
		Attributes:      w.Attributes,
		Maximum:         w.Maximum,
		DurationMinutes: w.DurationMinutes,
		ExpiresAt:       w.ExpiresAt,
		Status:          w.Status,
	}
}

func (w *WeightedPlanogramQuota) GroupKey() string {
	return text.Normalize(w.Label)
}

// NewWeightedPlanogramQuota starts a weighted planogram quota in status requested.
func NewWeightedPlanogramQuota(code string, label string) *WeightedPlanogramQuota {
	return &WeightedPlanogramQuota{
		Code:            code,
		Label:           label,
		Name:            "",
		Attributes:      map[string]string{},
		Maximum:         0.0,
		DurationMinutes: 0,
		ExpiresAt:       0,
		Status:          WeightedPlanogramQuotaStatusRequested,
	}
}

// WeightedPlanogramQuotaRule is a rule a weighted planogram quota must pass. Check returns its problems, or
// none.
type WeightedPlanogramQuotaRule interface {
	Check(item *WeightedPlanogramQuota) []string
}

type WeightedPlanogramQuotaNameLengthRule struct {
	MaxLength int
}

var _ WeightedPlanogramQuotaRule = (*WeightedPlanogramQuotaNameLengthRule)(nil)

func (w *WeightedPlanogramQuotaNameLengthRule) Check(item *WeightedPlanogramQuota) []string {
	size := len(item.Name)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedPlanogramQuotaExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ WeightedPlanogramQuotaRule = (*WeightedPlanogramQuotaExpiresAtRangeRule)(nil)

func (w *WeightedPlanogramQuotaExpiresAtRangeRule) Check(item *WeightedPlanogramQuota) []string {
	value := item.ExpiresAt
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedPlanogramQuotaCodeLengthRule struct {
	MaxLength int
}

var _ WeightedPlanogramQuotaRule = (*WeightedPlanogramQuotaCodeLengthRule)(nil)

func (w *WeightedPlanogramQuotaCodeLengthRule) Check(item *WeightedPlanogramQuota) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedPlanogramQuotaRequiredCodeRule struct {
	Message string
}

var _ WeightedPlanogramQuotaRule = (*WeightedPlanogramQuotaRequiredCodeRule)(nil)

func (w *WeightedPlanogramQuotaRequiredCodeRule) Check(item *WeightedPlanogramQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedPlanogramQuotaLabelLengthRule struct {
	MaxLength int
}

var _ WeightedPlanogramQuotaRule = (*WeightedPlanogramQuotaLabelLengthRule)(nil)

func (w *WeightedPlanogramQuotaLabelLengthRule) Check(item *WeightedPlanogramQuota) []string {
	size := len(item.Label)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedPlanogramQuotaMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedPlanogramQuotaRule = (*WeightedPlanogramQuotaMaximumRangeRule)(nil)

func (w *WeightedPlanogramQuotaMaximumRangeRule) Check(item *WeightedPlanogramQuota) []string {
	value := item.Maximum
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

// WeightedPlanogramQuotaValidator runs every rule of a weighted planogram quota.
type WeightedPlanogramQuotaValidator struct {
	Rules []WeightedPlanogramQuotaRule
}

func (w *WeightedPlanogramQuotaValidator) Validate(item *WeightedPlanogramQuota) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedPlanogramQuotaValidator) RequireValid(item *WeightedPlanogramQuota) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedPlanogramQuotaValidator) ValidateAll(items []*WeightedPlanogramQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedPlanogramQuotaValidator() *WeightedPlanogramQuotaValidator {
	return &WeightedPlanogramQuotaValidator{
		Rules: []WeightedPlanogramQuotaRule{
			&WeightedPlanogramQuotaNameLengthRule{MaxLength: 120},
			&WeightedPlanogramQuotaExpiresAtRangeRule{Min: 120, Max: 86400},
			&WeightedPlanogramQuotaCodeLengthRule{MaxLength: 120},
			&WeightedPlanogramQuotaRequiredCodeRule{Message: "weighted planogram quota needs a value"},
			&WeightedPlanogramQuotaLabelLengthRule{MaxLength: 3600},
			&WeightedPlanogramQuotaMaximumRangeRule{Min: 8.8, Max: 2701.8},
		},
	}
}

// WeightedPlanogramQuotaStore keeps weighted planogram quotas by code.
type WeightedPlanogramQuotaStore interface {
	Find(code string) (*WeightedPlanogramQuota, bool)
	Save(item *WeightedPlanogramQuota)
	Remove(code string) bool
	List() []*WeightedPlanogramQuota
}

// MemoryWeightedPlanogramQuotaStore keeps records in memory, in the order they were first saved.
type MemoryWeightedPlanogramQuotaStore struct {
	Items map[string]*WeightedPlanogramQuota
	Order []string
}

var _ WeightedPlanogramQuotaStore = (*MemoryWeightedPlanogramQuotaStore)(nil)

func (m *MemoryWeightedPlanogramQuotaStore) Find(code string) (*WeightedPlanogramQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedPlanogramQuotaStore) Save(item *WeightedPlanogramQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedPlanogramQuotaStore) Remove(code string) bool {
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

func (m *MemoryWeightedPlanogramQuotaStore) List() []*WeightedPlanogramQuota {
	out := []*WeightedPlanogramQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedPlanogramQuotaStore() WeightedPlanogramQuotaStore {
	return &MemoryWeightedPlanogramQuotaStore{Items: map[string]*WeightedPlanogramQuota{}, Order: []string{}}
}

// CachedWeightedPlanogramQuotaStore serves reads from a short-lived cache in front of another store.
type CachedWeightedPlanogramQuotaStore struct {
	Inner  WeightedPlanogramQuotaStore
	Cache  *cache.TTLCache[*WeightedPlanogramQuota]
	Hits   int
	Misses int
}

var _ WeightedPlanogramQuotaStore = (*CachedWeightedPlanogramQuotaStore)(nil)

func (c *CachedWeightedPlanogramQuotaStore) Find(code string) (*WeightedPlanogramQuota, bool) {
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

func (c *CachedWeightedPlanogramQuotaStore) Save(item *WeightedPlanogramQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedPlanogramQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedPlanogramQuotaStore) List() []*WeightedPlanogramQuota {
	return c.Inner.List()
}

func NewCachedWeightedPlanogramQuotaStore(inner WeightedPlanogramQuotaStore, ttl int, clockValue clock.Clock) WeightedPlanogramQuotaStore {
	return &CachedWeightedPlanogramQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedPlanogramQuota](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedPlanogramQuotaQuery selects weighted planogram quotas. Empty fields match all.
type WeightedPlanogramQuotaQuery struct {
	Label              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (w *WeightedPlanogramQuotaQuery) Matches(item *WeightedPlanogramQuota) bool {
	if w.Label != "" && text.Normalize(item.Label) != text.Normalize(w.Label) {
		return false
	}
	if item.DurationMinutes < w.MinDurationMinutes {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedPlanogramQuotaQuery) Apply(items []*WeightedPlanogramQuota) []*WeightedPlanogramQuota {
	matched := collections.Filter(items, func(candidate *WeightedPlanogramQuota) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedPlanogramQuotas(store WeightedPlanogramQuotaStore, query *WeightedPlanogramQuotaQuery) []*WeightedPlanogramQuota {
	return query.Apply(store.List())
}

// WeightedPlanogramQuotaReport totals of weighted planogram quotas by label.
type WeightedPlanogramQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedPlanogramQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedPlanogramQuotaReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedPlanogramQuotaReport(title string, items []*WeightedPlanogramQuota, clockValue clock.Clock) *WeightedPlanogramQuotaReport {
	groups := collections.GroupBy(items, func(entry *WeightedPlanogramQuota) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedPlanogramQuota) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedPlanogramQuotaReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedPlanogramQuotaWorkflow moves weighted planogram quotas through their life cycle and keeps a journal
// of what it did.
type WeightedPlanogramQuotaWorkflow struct {
	Store     WeightedPlanogramQuotaStore
	Validator *WeightedPlanogramQuotaValidator
	Clock     clock.Clock
	Journal   []string
}

func (w *WeightedPlanogramQuotaWorkflow) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedPlanogramQuotaWorkflow) Submit(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted planogram quota %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedPlanogramQuotaStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (w *WeightedPlanogramQuotaWorkflow) Finish(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted planogram quota %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedPlanogramQuotaStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (w *WeightedPlanogramQuotaWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedPlanogramQuotaWorkflow(store WeightedPlanogramQuotaStore, clockValue clock.Clock) *WeightedPlanogramQuotaWorkflow {
	return &WeightedPlanogramQuotaWorkflow{
		Store:     store,
		Validator: DefaultWeightedPlanogramQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func WeightedPlanogramQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func WeightedPlanogramQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeWeightedPlanogramQuotaCode puts a weighted planogram quota code in its canonical WPQ- form.
func NormalizeWeightedPlanogramQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WPQ-") {
		return clean
	}
	return fmt.Sprintf("WPQ-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeWeightedPlanogramQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
