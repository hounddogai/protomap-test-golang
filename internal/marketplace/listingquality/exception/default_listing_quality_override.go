package exception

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

// DefaultListingQualityOverrideStatus where a default listing quality override is in its life cycle.
type DefaultListingQualityOverrideStatus string

const (
	DefaultListingQualityOverrideStatusNew     DefaultListingQualityOverrideStatus = "new"
	DefaultListingQualityOverrideStatusQueued  DefaultListingQualityOverrideStatus = "queued"
	DefaultListingQualityOverrideStatusRunning DefaultListingQualityOverrideStatus = "running"
	DefaultListingQualityOverrideStatusDone    DefaultListingQualityOverrideStatus = "done"
	DefaultListingQualityOverrideStatusFailed  DefaultListingQualityOverrideStatus = "failed"
)

// DefaultListingQualityOverride is a default listing quality override. Its code is unique within a tenant.
type DefaultListingQualityOverride struct {
	Code         string
	Label        string
	Reviewer     string
	GraceDays    int
	ReorderPoint int
	LeadTimeDays int
	Visible      bool
	Attempts     int
	Status       DefaultListingQualityOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultListingQualityOverride) IsTerminal() bool {
	switch d.Status {
	case DefaultListingQualityOverrideStatusFailed:
		return true
	}
	return false
}

func (d *DefaultListingQualityOverride) CanMoveTo(next DefaultListingQualityOverrideStatus) bool {
	switch d.Status {
	case DefaultListingQualityOverrideStatusNew:
		switch next {
		case DefaultListingQualityOverrideStatusQueued, DefaultListingQualityOverrideStatusRunning:
			return true
		}
		return false
	case DefaultListingQualityOverrideStatusQueued:
		switch next {
		case DefaultListingQualityOverrideStatusRunning, DefaultListingQualityOverrideStatusFailed:
			return true
		}
		return false
	case DefaultListingQualityOverrideStatusRunning:
		switch next {
		case DefaultListingQualityOverrideStatusFailed:
			return true
		}
		return false
	case DefaultListingQualityOverrideStatusDone:
		return next == DefaultListingQualityOverrideStatusFailed
	}
	return false
}

func (d *DefaultListingQualityOverride) MoveTo(next DefaultListingQualityOverrideStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default listing quality override %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultListingQualityOverride) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Label)
}

func (d *DefaultListingQualityOverride) WeightedExposure() float64 {
	return math.Round(float64(d.GraceDays)*float64(d.Attempts)*100) / 100
}

func (d *DefaultListingQualityOverride) Copy() *DefaultListingQualityOverride {
	return &DefaultListingQualityOverride{
		Code:         d.Code,
		Label:        d.Label,
		Reviewer:     d.Reviewer,
		GraceDays:    d.GraceDays,
		ReorderPoint: d.ReorderPoint,
		LeadTimeDays: d.LeadTimeDays,
		Visible:      d.Visible,
		Attempts:     d.Attempts,
		Status:       d.Status,
	}
}

func (d *DefaultListingQualityOverride) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDefaultListingQualityOverride starts a default listing quality override in status new.
func NewDefaultListingQualityOverride(code string, label string) *DefaultListingQualityOverride {
	return &DefaultListingQualityOverride{
		Code:         code,
		Label:        label,
		Reviewer:     "",
		GraceDays:    0,
		ReorderPoint: 0,
		LeadTimeDays: 0,
		Visible:      false,
		Attempts:     0,
		Status:       DefaultListingQualityOverrideStatusNew,
	}
}

// DefaultListingQualityOverrideRule is a rule a default listing quality override must pass. Check returns its
// problems, or none.
type DefaultListingQualityOverrideRule interface {
	Check(item *DefaultListingQualityOverride) []string
}

type DefaultListingQualityOverrideCodeLengthRule struct {
	MaxLength int
}

var _ DefaultListingQualityOverrideRule = (*DefaultListingQualityOverrideCodeLengthRule)(nil)

func (d *DefaultListingQualityOverrideCodeLengthRule) Check(item *DefaultListingQualityOverride) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultListingQualityOverrideRequiredReviewerRule struct {
	Message string
}

var _ DefaultListingQualityOverrideRule = (*DefaultListingQualityOverrideRequiredReviewerRule)(nil)

func (d *DefaultListingQualityOverrideRequiredReviewerRule) Check(item *DefaultListingQualityOverride) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultListingQualityOverrideAllowedReviewerRule struct {
	Allowed []string
}

var _ DefaultListingQualityOverrideRule = (*DefaultListingQualityOverrideAllowedReviewerRule)(nil)

func (d *DefaultListingQualityOverrideAllowedReviewerRule) Check(item *DefaultListingQualityOverride) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is unknown", item.Reviewer)}
	}
	return []string{}
}

type DefaultListingQualityOverrideReviewerLengthRule struct {
	MaxLength int
}

var _ DefaultListingQualityOverrideRule = (*DefaultListingQualityOverrideReviewerLengthRule)(nil)

func (d *DefaultListingQualityOverrideReviewerLengthRule) Check(item *DefaultListingQualityOverride) []string {
	size := len(item.Reviewer)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultListingQualityOverrideValidator runs every rule of a default listing quality override.
type DefaultListingQualityOverrideValidator struct {
	Rules []DefaultListingQualityOverrideRule
}

func (d *DefaultListingQualityOverrideValidator) Validate(item *DefaultListingQualityOverride) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultListingQualityOverrideValidator) RequireValid(item *DefaultListingQualityOverride) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultListingQualityOverrideValidator) ValidateAll(items []*DefaultListingQualityOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultListingQualityOverrideValidator() *DefaultListingQualityOverrideValidator {
	return &DefaultListingQualityOverrideValidator{
		Rules: []DefaultListingQualityOverrideRule{
			&DefaultListingQualityOverrideCodeLengthRule{MaxLength: 255},
			&DefaultListingQualityOverrideRequiredReviewerRule{
				Message: "default listing quality override needs this field",
			},
			&DefaultListingQualityOverrideAllowedReviewerRule{Allowed: []string{"tiered", "rolling", "rolling"}},
			&DefaultListingQualityOverrideReviewerLengthRule{MaxLength: 80},
		},
	}
}

// DefaultListingQualityOverrideStore keeps default listing quality overrides by code.
type DefaultListingQualityOverrideStore interface {
	Find(code string) (*DefaultListingQualityOverride, bool)
	Save(item *DefaultListingQualityOverride)
	Remove(code string) bool
	List() []*DefaultListingQualityOverride
}

// MemoryDefaultListingQualityOverrideStore keeps records in memory, in the order they were first saved.
type MemoryDefaultListingQualityOverrideStore struct {
	Items map[string]*DefaultListingQualityOverride
	Order []string
}

var _ DefaultListingQualityOverrideStore = (*MemoryDefaultListingQualityOverrideStore)(nil)

func (m *MemoryDefaultListingQualityOverrideStore) Find(code string) (*DefaultListingQualityOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultListingQualityOverrideStore) Save(item *DefaultListingQualityOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultListingQualityOverrideStore) Remove(code string) bool {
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

func (m *MemoryDefaultListingQualityOverrideStore) List() []*DefaultListingQualityOverride {
	out := []*DefaultListingQualityOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultListingQualityOverrideStore() DefaultListingQualityOverrideStore {
	return &MemoryDefaultListingQualityOverrideStore{
		Items: map[string]*DefaultListingQualityOverride{},
		Order: []string{},
	}
}

// CachedDefaultListingQualityOverrideStore serves reads from a short-lived cache in front of another store.
type CachedDefaultListingQualityOverrideStore struct {
	Inner  DefaultListingQualityOverrideStore
	Cache  *cache.TTLCache[*DefaultListingQualityOverride]
	Hits   int
	Misses int
}

var _ DefaultListingQualityOverrideStore = (*CachedDefaultListingQualityOverrideStore)(nil)

func (c *CachedDefaultListingQualityOverrideStore) Find(code string) (*DefaultListingQualityOverride, bool) {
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

func (c *CachedDefaultListingQualityOverrideStore) Save(item *DefaultListingQualityOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultListingQualityOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultListingQualityOverrideStore) List() []*DefaultListingQualityOverride {
	return c.Inner.List()
}

func NewCachedDefaultListingQualityOverrideStore(inner DefaultListingQualityOverrideStore, ttl int, clockValue clock.Clock) DefaultListingQualityOverrideStore {
	return &CachedDefaultListingQualityOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultListingQualityOverride](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultListingQualityOverrideQuery selects default listing quality overrides. Empty fields match all.
type DefaultListingQualityOverrideQuery struct {
	Label           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (d *DefaultListingQualityOverrideQuery) Matches(item *DefaultListingQualityOverride) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.LeadTimeDays < d.MinLeadTimeDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultListingQualityOverrideQuery) Apply(items []*DefaultListingQualityOverride) []*DefaultListingQualityOverride {
	matched := collections.Filter(items, func(candidate *DefaultListingQualityOverride) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultListingQualityOverrides(store DefaultListingQualityOverrideStore, query *DefaultListingQualityOverrideQuery) []*DefaultListingQualityOverride {
	return query.Apply(store.List())
}

// DefaultListingQualityOverrideStep is one step of the default listing quality override calculation.
type DefaultListingQualityOverrideStep interface {
	Describe() string
	Adjust(item *DefaultListingQualityOverride, value float64) float64
}

type PercentDefaultListingQualityOverrideAdjuster struct {
	Percent float64
}

var _ DefaultListingQualityOverrideStep = (*PercentDefaultListingQualityOverrideAdjuster)(nil)

func (p *PercentDefaultListingQualityOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultListingQualityOverrideAdjuster) Adjust(item *DefaultListingQualityOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredDefaultListingQualityOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultListingQualityOverrideStep = (*TieredDefaultListingQualityOverrideAdjuster)(nil)

func (tdlqoa *TieredDefaultListingQualityOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdlqoa.Bounds))
}

func (tdlqoa *TieredDefaultListingQualityOverrideAdjuster) Adjust(item *DefaultListingQualityOverride, value float64) float64 {
	for index := range len(tdlqoa.Bounds) {
		if value <= tdlqoa.Bounds[index] && index < len(tdlqoa.Rates) {
			return value * tdlqoa.Rates[index]
		}
	}
	return value
}

type LabelDefaultListingQualityOverrideAdjuster struct {
	Factors map[string]float64
}

var _ DefaultListingQualityOverrideStep = (*LabelDefaultListingQualityOverrideAdjuster)(nil)

func (l *LabelDefaultListingQualityOverrideAdjuster) Describe() string {
	return "by label"
}

func (l *LabelDefaultListingQualityOverrideAdjuster) Adjust(item *DefaultListingQualityOverride, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// DefaultListingQualityOverrideEngine runs the default listing quality override steps in order and keeps a
// trace of each.
type DefaultListingQualityOverrideEngine struct {
	Steps   []DefaultListingQualityOverrideStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultListingQualityOverrideEngine) Evaluate(item *DefaultListingQualityOverride) float64 {
	current := item.WeightedExposure()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultListingQualityOverrideEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultListingQualityOverrideEngine) EvaluateAll(items []*DefaultListingQualityOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDefaultListingQualityOverrideEngine() *DefaultListingQualityOverrideEngine {
	return &DefaultListingQualityOverrideEngine{
		Steps: []DefaultListingQualityOverrideStep{
			&PercentDefaultListingQualityOverrideAdjuster{Percent: -21.3},
			&TieredDefaultListingQualityOverrideAdjuster{
				Bounds: []float64{7139.0, 7283.0, 8784.0},
				Rates:  []float64{0.98, 0.85, 0.86},
			},
			&LabelDefaultListingQualityOverrideAdjuster{
				Factors: map[string]float64{"north": 0.87, "west": 0.71, "retail": 1.2},
			},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 11337.1,
	}
}

// DefaultListingQualityOverrideView how screens and exports show a default listing quality override.
type DefaultListingQualityOverrideView struct {
	Code             string
	LabelText        string
	Reviewer         string
	GraceDays        string
	ReorderPointText string
	LeadTimeDays     string
	Visible          string
	Attempts         string
	StatusLabel      string
}

func ToDefaultListingQualityOverrideView(item *DefaultListingQualityOverride) *DefaultListingQualityOverrideView {
	return &DefaultListingQualityOverrideView{
		Code:             item.Code,
		LabelText:        item.Label,
		Reviewer:         item.Reviewer,
		GraceDays:        strconv.Itoa(item.GraceDays),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		LeadTimeDays:     strconv.Itoa(item.LeadTimeDays),
		Visible:          fmt.Sprintf("%v", item.Visible),
		Attempts:         strconv.Itoa(item.Attempts),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultListingQualityOverrideViews(items []*DefaultListingQualityOverride) []*DefaultListingQualityOverrideView {
	views := []*DefaultListingQualityOverrideView{}
	for _, item := range items {
		views = append(views, ToDefaultListingQualityOverrideView(item))
	}
	return views
}

func SumDefaultListingQualityOverrideView(view *DefaultListingQualityOverrideView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedReorderPoint) + float64(parsedLeadTimeDays), nil
}

// DefaultListingQualityOverrideReport totals of default listing quality overrides by label.
type DefaultListingQualityOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultListingQualityOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultListingQualityOverrideReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultListingQualityOverrideReport(title string, items []*DefaultListingQualityOverride, clockValue clock.Clock) *DefaultListingQualityOverrideReport {
	groups := collections.GroupBy(items, func(entry *DefaultListingQualityOverride) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultListingQualityOverride) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultListingQualityOverrideReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultListingQualityOverrideManager moves default listing quality overrides through their life cycle and
// keeps a journal of what it did.
type DefaultListingQualityOverrideManager struct {
	Store     DefaultListingQualityOverrideStore
	Validator *DefaultListingQualityOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultListingQualityOverrideEngine
}

func (d *DefaultListingQualityOverrideManager) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultListingQualityOverrideManager) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default listing quality override %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultListingQualityOverrideStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (d *DefaultListingQualityOverrideManager) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default listing quality override %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultListingQualityOverrideStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (d *DefaultListingQualityOverrideManager) Evaluate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default listing quality override %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultListingQualityOverrideManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDefaultListingQualityOverrideManager(store DefaultListingQualityOverrideStore, clockValue clock.Clock) *DefaultListingQualityOverrideManager {
	return &DefaultListingQualityOverrideManager{
		Store:     store,
		Validator: DefaultDefaultListingQualityOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultListingQualityOverrideEngine(),
	}
}

// NormalizeDefaultListingQualityOverrideCode puts a default listing quality override code in its canonical
// DLQO- form.
func NormalizeDefaultListingQualityOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DLQO-") {
		return clean
	}
	return fmt.Sprintf("DLQO-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DefaultListingQualityOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// DefaultListingQualityOverrideBudgetFit counts how many amounts fit in a budget of 3810.0, in order.
func DefaultListingQualityOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 3810.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
