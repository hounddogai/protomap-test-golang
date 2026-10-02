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

// DemandPreferenceStatus where a demand preference is in its life cycle.
type DemandPreferenceStatus string

const (
	DemandPreferenceStatusRequested DemandPreferenceStatus = "requested"
	DemandPreferenceStatusGranted   DemandPreferenceStatus = "granted"
	DemandPreferenceStatusRevoked   DemandPreferenceStatus = "revoked"
	DemandPreferenceStatusExpired   DemandPreferenceStatus = "expired"
)

// DemandPreference is the record of a demand preference and its current status.
type DemandPreference struct {
	Code      string
	Label     string
	Ratio     float64
	ExpiresAt int
	PackSize  int
	Priority  int
	Title     string
	Archived  bool
	Status    DemandPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandPreference) IsTerminal() bool {
	switch d.Status {
	case DemandPreferenceStatusExpired:
		return true
	}
	return false
}

func (d *DemandPreference) CanMoveTo(next DemandPreferenceStatus) bool {
	switch d.Status {
	case DemandPreferenceStatusRequested:
		return next == DemandPreferenceStatusRevoked || next == DemandPreferenceStatusExpired
	case DemandPreferenceStatusGranted:
		switch next {
		case DemandPreferenceStatusRevoked:
			return true
		}
		return false
	case DemandPreferenceStatusRevoked:
		return next == DemandPreferenceStatusExpired
	}
	return false
}

func (d *DemandPreference) MoveTo(next DemandPreferenceStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand preference %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (d *DemandPreference) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Label)
}

func (d *DemandPreference) AdjustedValue() float64 {
	return math.Round((float64(d.PackSize)+float64(d.Priority))*100) / 100
}

func (d *DemandPreference) Copy() *DemandPreference {
	return &DemandPreference{
		Code:      d.Code,
		Label:     d.Label,
		Ratio:     d.Ratio,
		ExpiresAt: d.ExpiresAt,
		PackSize:  d.PackSize,
		Priority:  d.Priority,
		Title:     d.Title,
		Archived:  d.Archived,
		Status:    d.Status,
	}
}

func (d *DemandPreference) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDemandPreference starts a demand preference in status requested.
func NewDemandPreference(code string, label string) *DemandPreference {
	return &DemandPreference{
		Code:      code,
		Label:     label,
		Ratio:     0.0,
		ExpiresAt: 0,
		PackSize:  0,
		Priority:  0,
		Title:     "",
		Archived:  false,
		Status:    DemandPreferenceStatusRequested,
	}
}

// DemandPreferenceRule is a rule a demand preference must pass. Check returns its problems, or none.
type DemandPreferenceRule interface {
	Check(item *DemandPreference) []string
}

type DemandPreferenceRequiredCodeRule struct {
	Message string
}

var _ DemandPreferenceRule = (*DemandPreferenceRequiredCodeRule)(nil)

func (d *DemandPreferenceRequiredCodeRule) Check(item *DemandPreference) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandPreferenceArchivedGuardRule struct {
	Limit float64
}

var _ DemandPreferenceRule = (*DemandPreferenceArchivedGuardRule)(nil)

func (d *DemandPreferenceArchivedGuardRule) Check(item *DemandPreference) []string {
	if item.Archived && item.Ratio > d.Limit {
		return []string{fmt.Sprintf("ratio %v exceeds %v while archived", item.Ratio, d.Limit)}
	}
	return []string{}
}

type DemandPreferenceExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ DemandPreferenceRule = (*DemandPreferenceExpiresAtRangeRule)(nil)

func (d *DemandPreferenceExpiresAtRangeRule) Check(item *DemandPreference) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, d.Max))
	}
	return problems
}

type DemandPreferenceLabelLengthRule struct {
	MaxLength int
}

var _ DemandPreferenceRule = (*DemandPreferenceLabelLengthRule)(nil)

func (d *DemandPreferenceLabelLengthRule) Check(item *DemandPreference) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandPreferenceRequiredTitleRule struct {
	Message string
}

var _ DemandPreferenceRule = (*DemandPreferenceRequiredTitleRule)(nil)

func (d *DemandPreferenceRequiredTitleRule) Check(item *DemandPreference) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandPreferencePackSizeRangeRule struct {
	Min int
	Max int
}

var _ DemandPreferenceRule = (*DemandPreferencePackSizeRangeRule)(nil)

func (d *DemandPreferencePackSizeRangeRule) Check(item *DemandPreference) []string {
	value := item.PackSize
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

// DemandPreferenceValidator runs every rule of a demand preference.
type DemandPreferenceValidator struct {
	Rules []DemandPreferenceRule
}

func (d *DemandPreferenceValidator) Validate(item *DemandPreference) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandPreferenceValidator) RequireValid(item *DemandPreference) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandPreferenceValidator) ValidateAll(items []*DemandPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandPreferenceValidator() *DemandPreferenceValidator {
	return &DemandPreferenceValidator{
		Rules: []DemandPreferenceRule{
			&DemandPreferenceRequiredCodeRule{Message: "demand preference needs an entry"},
			&DemandPreferenceArchivedGuardRule{Limit: 3.9},
			&DemandPreferenceExpiresAtRangeRule{Min: 80, Max: 80},
			&DemandPreferenceLabelLengthRule{MaxLength: 16},
			&DemandPreferenceRequiredTitleRule{Message: "demand preference needs an entry"},
			&DemandPreferencePackSizeRangeRule{Min: 64, Max: 80},
		},
	}
}

// DemandPreferenceStore keeps demand preferences by code.
type DemandPreferenceStore interface {
	Find(code string) (*DemandPreference, bool)
	Save(item *DemandPreference)
	Remove(code string) bool
	List() []*DemandPreference
}

// MemoryDemandPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryDemandPreferenceStore struct {
	Items map[string]*DemandPreference
	Order []string
}

var _ DemandPreferenceStore = (*MemoryDemandPreferenceStore)(nil)

func (m *MemoryDemandPreferenceStore) Find(code string) (*DemandPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandPreferenceStore) Save(item *DemandPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandPreferenceStore) Remove(code string) bool {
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

func (m *MemoryDemandPreferenceStore) List() []*DemandPreference {
	out := []*DemandPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandPreferenceStore() DemandPreferenceStore {
	return &MemoryDemandPreferenceStore{Items: map[string]*DemandPreference{}, Order: []string{}}
}

// CachedDemandPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedDemandPreferenceStore struct {
	Inner  DemandPreferenceStore
	Cache  *cache.TTLCache[*DemandPreference]
	Hits   int
	Misses int
}

var _ DemandPreferenceStore = (*CachedDemandPreferenceStore)(nil)

func (c *CachedDemandPreferenceStore) Find(code string) (*DemandPreference, bool) {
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

func (c *CachedDemandPreferenceStore) Save(item *DemandPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandPreferenceStore) List() []*DemandPreference {
	return c.Inner.List()
}

func NewCachedDemandPreferenceStore(inner DemandPreferenceStore, ttl int, clockValue clock.Clock) DemandPreferenceStore {
	return &CachedDemandPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandPreference](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandPreferenceQuery selects demand preferences. Empty fields match all.
type DemandPreferenceQuery struct {
	Label       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (d *DemandPreferenceQuery) Matches(item *DemandPreference) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.Priority < d.MinPriority {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandPreferenceQuery) Apply(items []*DemandPreference) []*DemandPreference {
	matched := collections.Filter(items, func(candidate *DemandPreference) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandPreferences(store DemandPreferenceStore, query *DemandPreferenceQuery) []*DemandPreference {
	return query.Apply(store.List())
}

// DemandPreferenceAdjuster is one step of the demand preference calculation.
type DemandPreferenceAdjuster interface {
	Describe() string
	Adjust(item *DemandPreference, value float64) float64
}

type RoundingDemandPreferenceAdjuster struct {
	Step float64
}

var _ DemandPreferenceAdjuster = (*RoundingDemandPreferenceAdjuster)(nil)

func (r *RoundingDemandPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDemandPreferenceAdjuster) Adjust(item *DemandPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentDemandPreferenceAdjuster struct {
	Percent float64
}

var _ DemandPreferenceAdjuster = (*PercentDemandPreferenceAdjuster)(nil)

func (p *PercentDemandPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDemandPreferenceAdjuster) Adjust(item *DemandPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapDemandPreferenceAdjuster struct {
	Cap float64
}

var _ DemandPreferenceAdjuster = (*CapDemandPreferenceAdjuster)(nil)

func (c *CapDemandPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDemandPreferenceAdjuster) Adjust(item *DemandPreference, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumDemandPreferenceAdjuster struct {
	Minimum float64
}

var _ DemandPreferenceAdjuster = (*MinimumDemandPreferenceAdjuster)(nil)

func (m *MinimumDemandPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDemandPreferenceAdjuster) Adjust(item *DemandPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DemandPreferenceEngine runs the demand preference steps in order and keeps a trace of each.
type DemandPreferenceEngine struct {
	Steps   []DemandPreferenceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandPreferenceEngine) Run(item *DemandPreference) float64 {
	current := item.AdjustedValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DemandPreferenceEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandPreferenceEngine) EvaluateAll(items []*DemandPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDemandPreferenceEngine() *DemandPreferenceEngine {
	return &DemandPreferenceEngine{
		Steps: []DemandPreferenceAdjuster{
			&RoundingDemandPreferenceAdjuster{Step: 1.0},
			&PercentDemandPreferenceAdjuster{Percent: -8.9},
			&CapDemandPreferenceAdjuster{Cap: 45438.0},
			&MinimumDemandPreferenceAdjuster{Minimum: 0.2},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 26671.3,
	}
}

// DemandPreferenceView how screens and exports show a demand preference.
type DemandPreferenceView struct {
	Code          string
	Label         string
	RatioText     string
	ExpiresAtText string
	PackSize      string
	Priority      string
	Title         string
	Archived      string
	StatusLabel   string
}

func ToDemandPreferenceView(item *DemandPreference) *DemandPreferenceView {
	return &DemandPreferenceView{
		Code:          item.Code,
		Label:         text.Truncate(item.Label, 80),
		RatioText:     strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		PackSize:      strconv.Itoa(item.PackSize),
		Priority:      strconv.Itoa(item.Priority),
		Title:         item.Title,
		Archived:      fmt.Sprintf("%v", item.Archived),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToDemandPreferenceViews(items []*DemandPreference) []*DemandPreferenceView {
	views := []*DemandPreferenceView{}
	for _, item := range items {
		views = append(views, ToDemandPreferenceView(item))
	}
	return views
}

func SumDemandPreferenceView(view *DemandPreferenceView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedRatio + float64(parsedExpiresAt) + float64(parsedPackSize), nil
}

// DemandPreferenceReport totals of demand preferences by label.
type DemandPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DemandPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DemandPreferenceReport) Render() string {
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

func BuildDemandPreferenceReport(title string, items []*DemandPreference, clockValue clock.Clock) *DemandPreferenceReport {
	groups := collections.GroupBy(items, func(entry *DemandPreference) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DemandPreference) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &DemandPreferenceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DemandPreferenceDesk moves demand preferences through their life cycle and keeps a journal of what it did.
type DemandPreferenceDesk struct {
	Store     DemandPreferenceStore
	Validator *DemandPreferenceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DemandPreferenceEngine
}

func (d *DemandPreferenceDesk) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DemandPreferenceDesk) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand preference %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DemandPreferenceStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (d *DemandPreferenceDesk) Finish(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand preference %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DemandPreferenceStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (d *DemandPreferenceDesk) Evaluate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("demand preference %v not found", code)
	}
	result := d.Engine.Run(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DemandPreferenceDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewDemandPreferenceDesk(store DemandPreferenceStore, clockValue clock.Clock) *DemandPreferenceDesk {
	return &DemandPreferenceDesk{
		Store:     store,
		Validator: DefaultDemandPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDemandPreferenceEngine(),
	}
}

func DemandPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// DemandPreferenceBudgetFit counts how many amounts fit in a budget of 65887.0, in order.
func DemandPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 65887.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DemandPreferenceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.67
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
