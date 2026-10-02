// Package entry holds the delisting entry records of assortment's delisting work, and the rules, stores, and
// calculations around them.
package entry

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

// DelistingEntryStatus where a delisting entry is in its life cycle.
type DelistingEntryStatus string

const (
	DelistingEntryStatusNew     DelistingEntryStatus = "new"
	DelistingEntryStatusQueued  DelistingEntryStatus = "queued"
	DelistingEntryStatusRunning DelistingEntryStatus = "running"
	DelistingEntryStatusDone    DelistingEntryStatus = "done"
	DelistingEntryStatusFailed  DelistingEntryStatus = "failed"
)

// DelistingEntry is a delisting entry. Its code is unique within a tenant.
type DelistingEntry struct {
	Code     string
	Name     string
	Revision int
	Approved bool
	Summary  string
	Sequence int
	Country  string
	Status   DelistingEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingEntry) IsTerminal() bool {
	switch d.Status {
	case DelistingEntryStatusFailed:
		return true
	}
	return false
}

func (d *DelistingEntry) CanMoveTo(next DelistingEntryStatus) bool {
	switch d.Status {
	case DelistingEntryStatusNew:
		switch next {
		case DelistingEntryStatusRunning, DelistingEntryStatusFailed:
			return true
		}
		return false
	case DelistingEntryStatusQueued:
		return next == DelistingEntryStatusRunning || next == DelistingEntryStatusFailed
	case DelistingEntryStatusRunning:
		switch next {
		case DelistingEntryStatusDone, DelistingEntryStatusFailed:
			return true
		}
		return false
	case DelistingEntryStatusDone:
		switch next {
		case DelistingEntryStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingEntry) MoveTo(next DelistingEntryStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting entry %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Revision += 1
	return nil
}

func (d *DelistingEntry) Label() string {
	return fmt.Sprintf("%v %v", "delisting entry", d.Code)
}

func (d *DelistingEntry) ProjectedVolume() float64 {
	return math.Round(float64(d.Sequence)*float64(d.Revision)*100) / 100
}

func (d *DelistingEntry) Copy() *DelistingEntry {
	return &DelistingEntry{
		Code:     d.Code,
		Name:     d.Name,
		Revision: d.Revision,
		Approved: d.Approved,
		Summary:  d.Summary,
		Sequence: d.Sequence,
		Country:  d.Country,
		Status:   d.Status,
	}
}

func (d *DelistingEntry) GroupKey() string {
	return text.Normalize(d.Country)
}

// NewDelistingEntry starts a delisting entry in status new.
func NewDelistingEntry(code string, name string) *DelistingEntry {
	return &DelistingEntry{
		Code:     code,
		Name:     name,
		Revision: 0,
		Approved: false,
		Summary:  "",
		Sequence: 0,
		Country:  "",
		Status:   DelistingEntryStatusNew,
	}
}

// DelistingEntryRule is a rule a delisting entry must pass. Check returns its problems, or none.
type DelistingEntryRule interface {
	Check(item *DelistingEntry) []string
}

type DelistingEntryCountryLengthRule struct {
	MaxLength int
}

var _ DelistingEntryRule = (*DelistingEntryCountryLengthRule)(nil)

func (d *DelistingEntryCountryLengthRule) Check(item *DelistingEntry) []string {
	size := len(item.Country)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingEntryNameLengthRule struct {
	MaxLength int
}

var _ DelistingEntryRule = (*DelistingEntryNameLengthRule)(nil)

func (d *DelistingEntryNameLengthRule) Check(item *DelistingEntry) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingEntryRequiredCodeRule struct {
	Message string
}

var _ DelistingEntryRule = (*DelistingEntryRequiredCodeRule)(nil)

func (d *DelistingEntryRequiredCodeRule) Check(item *DelistingEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DelistingEntryValidator runs every rule of a delisting entry.
type DelistingEntryValidator struct {
	Rules []DelistingEntryRule
}

func (d *DelistingEntryValidator) Validate(item *DelistingEntry) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DelistingEntryValidator) RequireValid(item *DelistingEntry) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingEntryValidator) ValidateAll(items []*DelistingEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingEntryValidator() *DelistingEntryValidator {
	return &DelistingEntryValidator{
		Rules: []DelistingEntryRule{
			&DelistingEntryCountryLengthRule{MaxLength: 86400},
			&DelistingEntryNameLengthRule{MaxLength: 16},
			&DelistingEntryRequiredCodeRule{Message: "delisting entry needs this field"},
		},
	}
}

// DelistingEntryStore keeps delisting entries by code.
type DelistingEntryStore interface {
	Find(code string) (*DelistingEntry, bool)
	Save(item *DelistingEntry)
	Remove(code string) bool
	List() []*DelistingEntry
}

// MemoryDelistingEntryStore keeps records in memory, in the order they were first saved.
type MemoryDelistingEntryStore struct {
	Items map[string]*DelistingEntry
	Order []string
}

var _ DelistingEntryStore = (*MemoryDelistingEntryStore)(nil)

func (m *MemoryDelistingEntryStore) Find(code string) (*DelistingEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingEntryStore) Save(item *DelistingEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingEntryStore) Remove(code string) bool {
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

func (m *MemoryDelistingEntryStore) List() []*DelistingEntry {
	out := []*DelistingEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingEntryStore() DelistingEntryStore {
	return &MemoryDelistingEntryStore{Items: map[string]*DelistingEntry{}, Order: []string{}}
}

// CachedDelistingEntryStore serves reads from a short-lived cache in front of another store.
type CachedDelistingEntryStore struct {
	Inner  DelistingEntryStore
	Cache  *cache.TTLCache[*DelistingEntry]
	Hits   int
	Misses int
}

var _ DelistingEntryStore = (*CachedDelistingEntryStore)(nil)

func (c *CachedDelistingEntryStore) Find(code string) (*DelistingEntry, bool) {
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

func (c *CachedDelistingEntryStore) Save(item *DelistingEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingEntryStore) List() []*DelistingEntry {
	return c.Inner.List()
}

func NewCachedDelistingEntryStore(inner DelistingEntryStore, ttl int, clockValue clock.Clock) DelistingEntryStore {
	return &CachedDelistingEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingEntry](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingEntryQuery selects delisting entries. Empty fields match all.
type DelistingEntryQuery struct {
	Country     string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (d *DelistingEntryQuery) Matches(item *DelistingEntry) bool {
	if d.Country != "" && text.Normalize(item.Country) != text.Normalize(d.Country) {
		return false
	}
	if item.Sequence < d.MinSequence {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingEntryQuery) Apply(items []*DelistingEntry) []*DelistingEntry {
	matched := collections.Filter(items, func(candidate *DelistingEntry) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingEntries(store DelistingEntryStore, query *DelistingEntryQuery) []*DelistingEntry {
	return query.Apply(store.List())
}

// DelistingEntryAdjuster is one step of the delisting entry calculation.
type DelistingEntryAdjuster interface {
	Describe() string
	Adjust(item *DelistingEntry, value float64) float64
}

type RoundingDelistingEntryAdjuster struct {
	Step float64
}

var _ DelistingEntryAdjuster = (*RoundingDelistingEntryAdjuster)(nil)

func (r *RoundingDelistingEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDelistingEntryAdjuster) Adjust(item *DelistingEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredDelistingEntryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DelistingEntryAdjuster = (*TieredDelistingEntryAdjuster)(nil)

func (tdea *TieredDelistingEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdea.Bounds))
}

func (tdea *TieredDelistingEntryAdjuster) Adjust(item *DelistingEntry, value float64) float64 {
	for index := range len(tdea.Bounds) {
		if value <= tdea.Bounds[index] && index < len(tdea.Rates) {
			return value * tdea.Rates[index]
		}
	}
	return value
}

type FlaggedDelistingEntryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingEntryAdjuster = (*FlaggedDelistingEntryAdjuster)(nil)

func (f *FlaggedDelistingEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingEntryAdjuster) Adjust(item *DelistingEntry, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// DelistingEntryEngine runs the delisting entry steps in order and keeps a trace of each.
type DelistingEntryEngine struct {
	Steps   []DelistingEntryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingEntryEngine) Compute(item *DelistingEntry) float64 {
	current := item.ProjectedVolume()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DelistingEntryEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingEntryEngine) EvaluateAll(items []*DelistingEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDelistingEntryEngine(flagsValue *flags.Registry) *DelistingEntryEngine {
	return &DelistingEntryEngine{
		Steps: []DelistingEntryAdjuster{
			&RoundingDelistingEntryAdjuster{Step: 0.1},
			&TieredDelistingEntryAdjuster{Bounds: []float64{1336.0, 8607.0}, Rates: []float64{1.16, 1.17}},
			&FlaggedDelistingEntryAdjuster{Flags: flagsValue, Flag: "delisting-entry-strict", Percent: -6.8},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 65274.1,
	}
}

// DelistingEntryView how screens and exports show a delisting entry.
type DelistingEntryView struct {
	CodeText     string
	Name         string
	RevisionText string
	Approved     string
	Summary      string
	Sequence     string
	Country      string
	StatusLabel  string
}

func ToDelistingEntryView(item *DelistingEntry) *DelistingEntryView {
	return &DelistingEntryView{
		CodeText:     item.Code,
		Name:         item.Name,
		RevisionText: strconv.Itoa(item.Revision),
		Approved:     fmt.Sprintf("%v", item.Approved),
		Summary:      item.Summary,
		Sequence:     strconv.Itoa(item.Sequence),
		Country:      text.Truncate(item.Country, 40),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingEntryViews(items []*DelistingEntry) []*DelistingEntryView {
	views := []*DelistingEntryView{}
	for _, item := range items {
		views = append(views, ToDelistingEntryView(item))
	}
	return views
}

func SumDelistingEntryView(view *DelistingEntryView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedRevision) + float64(parsedSequence), nil
}

// DelistingEntryReport totals of delisting entries by country.
type DelistingEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingEntryReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"country", "count", "total", "share"})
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

func BuildDelistingEntryReport(title string, items []*DelistingEntry, clockValue clock.Clock) *DelistingEntryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &DelistingEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DelistingEntryWorkflow moves delisting entries through their life cycle and keeps a journal of what it did.
type DelistingEntryWorkflow struct {
	Store     DelistingEntryStore
	Validator *DelistingEntryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DelistingEntryEngine
}

func (d *DelistingEntryWorkflow) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DelistingEntryWorkflow) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting entry %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DelistingEntryStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (d *DelistingEntryWorkflow) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting entry %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DelistingEntryStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (d *DelistingEntryWorkflow) Evaluate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("delisting entry %v not found", code)
	}
	result := d.Engine.Compute(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DelistingEntryWorkflow) Sweep(cutoff int) int {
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

func NewDelistingEntryWorkflow(store DelistingEntryStore, clockValue clock.Clock, flagsValue *flags.Registry) *DelistingEntryWorkflow {
	return &DelistingEntryWorkflow{
		Store:     store,
		Validator: DefaultDelistingEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDelistingEntryEngine(flagsValue),
	}
}

// NormalizeDelistingEntryCode puts a delisting entry code in its canonical DE- form.
func NormalizeDelistingEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DE-") {
		return clean
	}
	return fmt.Sprintf("DE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DelistingEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.77
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeDelistingEntry runs the default retry policy against a probe that succeeds late.
func ProbeDelistingEntry() int {
	policy := retry.DefaultPolicy("delisting-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
