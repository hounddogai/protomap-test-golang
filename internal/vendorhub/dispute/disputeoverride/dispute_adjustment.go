package disputeoverride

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

// DisputeAdjustmentStatus where a dispute adjustment is in its life cycle.
type DisputeAdjustmentStatus string

const (
	DisputeAdjustmentStatusCreated   DisputeAdjustmentStatus = "created"
	DisputeAdjustmentStatusValidated DisputeAdjustmentStatus = "validated"
	DisputeAdjustmentStatusPublished DisputeAdjustmentStatus = "published"
	DisputeAdjustmentStatusRetired   DisputeAdjustmentStatus = "retired"
)

// DisputeAdjustment is one dispute adjustment, with what the planners need to act on it.
type DisputeAdjustment struct {
	Code       string
	Name       string
	Margin     float64
	Checksum   string
	Score      float64
	Summary    string
	BasketSize int
	Version    int
	Status     DisputeAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeAdjustment) IsTerminal() bool {
	switch d.Status {
	case DisputeAdjustmentStatusRetired:
		return true
	}
	return false
}

func (d *DisputeAdjustment) CanMoveTo(next DisputeAdjustmentStatus) bool {
	switch d.Status {
	case DisputeAdjustmentStatusCreated:
		switch next {
		case DisputeAdjustmentStatusRetired:
			return true
		}
		return false
	case DisputeAdjustmentStatusValidated:
		switch next {
		case DisputeAdjustmentStatusPublished:
			return true
		}
		return false
	case DisputeAdjustmentStatusPublished:
		return next == DisputeAdjustmentStatusRetired
	}
	return false
}

func (d *DisputeAdjustment) MoveTo(next DisputeAdjustmentStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute adjustment %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Version += 1
	return nil
}

func (d *DisputeAdjustment) Label() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Name)
}

func (d *DisputeAdjustment) EffectiveTotal() float64 {
	return math.Round((float64(d.Version)-float64(d.BasketSize))*100) / 100
}

func (d *DisputeAdjustment) Copy() *DisputeAdjustment {
	return &DisputeAdjustment{
		Code:       d.Code,
		Name:       d.Name,
		Margin:     d.Margin,
		Checksum:   d.Checksum,
		Score:      d.Score,
		Summary:    d.Summary,
		BasketSize: d.BasketSize,
		Version:    d.Version,
		Status:     d.Status,
	}
}

func (d *DisputeAdjustment) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDisputeAdjustment starts a dispute adjustment in status created.
func NewDisputeAdjustment(code string, name string) *DisputeAdjustment {
	return &DisputeAdjustment{
		Code:       code,
		Name:       name,
		Margin:     0.0,
		Checksum:   "",
		Score:      0.0,
		Summary:    "",
		BasketSize: 0,
		Version:    0,
		Status:     DisputeAdjustmentStatusCreated,
	}
}

// DisputeAdjustmentRule is a rule a dispute adjustment must pass. Check returns its problems, or none.
type DisputeAdjustmentRule interface {
	Check(item *DisputeAdjustment) []string
}

type DisputeAdjustmentChecksumLengthRule struct {
	MaxLength int
}

var _ DisputeAdjustmentRule = (*DisputeAdjustmentChecksumLengthRule)(nil)

func (d *DisputeAdjustmentChecksumLengthRule) Check(item *DisputeAdjustment) []string {
	size := len(item.Checksum)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeAdjustmentRequiredNameRule struct {
	Message string
}

var _ DisputeAdjustmentRule = (*DisputeAdjustmentRequiredNameRule)(nil)

func (d *DisputeAdjustmentRequiredNameRule) Check(item *DisputeAdjustment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeAdjustmentNameLengthRule struct {
	MaxLength int
}

var _ DisputeAdjustmentRule = (*DisputeAdjustmentNameLengthRule)(nil)

func (d *DisputeAdjustmentNameLengthRule) Check(item *DisputeAdjustment) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DisputeAdjustmentValidator runs every rule of a dispute adjustment.
type DisputeAdjustmentValidator struct {
	Rules []DisputeAdjustmentRule
}

func (d *DisputeAdjustmentValidator) Validate(item *DisputeAdjustment) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DisputeAdjustmentValidator) RequireValid(item *DisputeAdjustment) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeAdjustmentValidator) ValidateAll(items []*DisputeAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeAdjustmentValidator() *DisputeAdjustmentValidator {
	return &DisputeAdjustmentValidator{
		Rules: []DisputeAdjustmentRule{
			&DisputeAdjustmentChecksumLengthRule{MaxLength: 64},
			&DisputeAdjustmentRequiredNameRule{Message: "dispute adjustment needs an entry"},
			&DisputeAdjustmentNameLengthRule{MaxLength: 120},
		},
	}
}

// DisputeAdjustmentStore keeps dispute adjustments by code.
type DisputeAdjustmentStore interface {
	Find(code string) (*DisputeAdjustment, bool)
	Save(item *DisputeAdjustment)
	Remove(code string) bool
	List() []*DisputeAdjustment
}

// MemoryDisputeAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryDisputeAdjustmentStore struct {
	Items map[string]*DisputeAdjustment
	Order []string
}

var _ DisputeAdjustmentStore = (*MemoryDisputeAdjustmentStore)(nil)

func (m *MemoryDisputeAdjustmentStore) Find(code string) (*DisputeAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeAdjustmentStore) Save(item *DisputeAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryDisputeAdjustmentStore) List() []*DisputeAdjustment {
	out := []*DisputeAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeAdjustmentStore() DisputeAdjustmentStore {
	return &MemoryDisputeAdjustmentStore{Items: map[string]*DisputeAdjustment{}, Order: []string{}}
}

// CachedDisputeAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedDisputeAdjustmentStore struct {
	Inner  DisputeAdjustmentStore
	Cache  *cache.TTLCache[*DisputeAdjustment]
	Hits   int
	Misses int
}

var _ DisputeAdjustmentStore = (*CachedDisputeAdjustmentStore)(nil)

func (c *CachedDisputeAdjustmentStore) Find(code string) (*DisputeAdjustment, bool) {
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

func (c *CachedDisputeAdjustmentStore) Save(item *DisputeAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeAdjustmentStore) List() []*DisputeAdjustment {
	return c.Inner.List()
}

func NewCachedDisputeAdjustmentStore(inner DisputeAdjustmentStore, ttl int, clockValue clock.Clock) DisputeAdjustmentStore {
	return &CachedDisputeAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeAdjustment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeAdjustmentQuery selects dispute adjustments. Empty fields match all.
type DisputeAdjustmentQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (d *DisputeAdjustmentQuery) Matches(item *DisputeAdjustment) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
		return false
	}
	if item.Margin < d.MinMargin {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeAdjustmentQuery) Apply(items []*DisputeAdjustment) []*DisputeAdjustment {
	matched := collections.Filter(items, func(candidate *DisputeAdjustment) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeAdjustments(store DisputeAdjustmentStore, query *DisputeAdjustmentQuery) []*DisputeAdjustment {
	return query.Apply(store.List())
}

// DisputeAdjustmentStep is one step of the dispute adjustment calculation.
type DisputeAdjustmentStep interface {
	Describe() string
	Adjust(item *DisputeAdjustment, value float64) float64
}

type CapDisputeAdjustmentAdjuster struct {
	Cap float64
}

var _ DisputeAdjustmentStep = (*CapDisputeAdjustmentAdjuster)(nil)

func (c *CapDisputeAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDisputeAdjustmentAdjuster) Adjust(item *DisputeAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

type TieredDisputeAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DisputeAdjustmentStep = (*TieredDisputeAdjustmentAdjuster)(nil)

func (tdaa *TieredDisputeAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdaa.Bounds))
}

func (tdaa *TieredDisputeAdjustmentAdjuster) Adjust(item *DisputeAdjustment, value float64) float64 {
	for index := range len(tdaa.Bounds) {
		if value <= tdaa.Bounds[index] && index < len(tdaa.Rates) {
			return value * tdaa.Rates[index]
		}
	}
	return value
}

type DisputeAdjustmentVersionOffsetAdjuster struct {
	Weight float64
}

var _ DisputeAdjustmentStep = (*DisputeAdjustmentVersionOffsetAdjuster)(nil)

func (d *DisputeAdjustmentVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", d.Weight)
}

func (d *DisputeAdjustmentVersionOffsetAdjuster) Adjust(item *DisputeAdjustment, value float64) float64 {
	return value + float64(item.Version)*d.Weight
}

// DisputeAdjustmentEngine runs the dispute adjustment steps in order and keeps a trace of each.
type DisputeAdjustmentEngine struct {
	Steps   []DisputeAdjustmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeAdjustmentEngine) Price(item *DisputeAdjustment) float64 {
	current := item.EffectiveTotal()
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

func (d *DisputeAdjustmentEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeAdjustmentEngine) EvaluateAll(items []*DisputeAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDisputeAdjustmentEngine() *DisputeAdjustmentEngine {
	return &DisputeAdjustmentEngine{
		Steps: []DisputeAdjustmentStep{
			&CapDisputeAdjustmentAdjuster{Cap: 30702.0},
			&TieredDisputeAdjustmentAdjuster{
				Bounds: []float64{5869.0, 7442.0, 7866.0, 8283.0},
				Rates:  []float64{0.91, 1.12, 0.88, 0.8},
			},
			&DisputeAdjustmentVersionOffsetAdjuster{Weight: 1.06},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 98576.6,
	}
}

// DisputeAdjustmentView how screens and exports show a dispute adjustment.
type DisputeAdjustmentView struct {
	Code           string
	Name           string
	MarginText     string
	Checksum       string
	Score          string
	Summary        string
	BasketSizeText string
	Version        string
	StatusLabel    string
}

func ToDisputeAdjustmentView(item *DisputeAdjustment) *DisputeAdjustmentView {
	return &DisputeAdjustmentView{
		Code:           text.Truncate(item.Code, 64),
		Name:           text.Truncate(item.Name, 64),
		MarginText:     strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Checksum:       item.Checksum,
		Score:          strconv.FormatFloat(item.Score, 'f', 2, 64),
		Summary:        item.Summary,
		BasketSizeText: strconv.Itoa(item.BasketSize),
		Version:        strconv.Itoa(item.Version),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeAdjustmentViews(items []*DisputeAdjustment) []*DisputeAdjustmentView {
	views := []*DisputeAdjustmentView{}
	for _, item := range items {
		views = append(views, ToDisputeAdjustmentView(item))
	}
	return views
}

func SumDisputeAdjustmentView(view *DisputeAdjustmentView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedMargin + parsedScore + float64(parsedBasketSize), nil
}

// DisputeAdjustmentReport totals of dispute adjustments by name.
type DisputeAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeAdjustmentReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"name", "count", "total", "share"})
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

func BuildDisputeAdjustmentReport(title string, items []*DisputeAdjustment, clockValue clock.Clock) *DisputeAdjustmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &DisputeAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DisputeAdjustmentService moves dispute adjustments through their life cycle and keeps a journal of what it
// did.
type DisputeAdjustmentService struct {
	Store     DisputeAdjustmentStore
	Validator *DisputeAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DisputeAdjustmentEngine
}

func (d *DisputeAdjustmentService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DisputeAdjustmentService) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute adjustment %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DisputeAdjustmentStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (d *DisputeAdjustmentService) Finish(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute adjustment %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DisputeAdjustmentStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (d *DisputeAdjustmentService) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("dispute adjustment %v not found", code)
	}
	result := d.Engine.Price(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DisputeAdjustmentService) ReviewStale(cutoff int) int {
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

func NewDisputeAdjustmentService(store DisputeAdjustmentStore, clockValue clock.Clock) *DisputeAdjustmentService {
	return &DisputeAdjustmentService{
		Store:     store,
		Validator: DefaultDisputeAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDisputeAdjustmentEngine(),
	}
}

// ClassifyDisputeAdjustment names the band a dispute adjustment score falls in.
func ClassifyDisputeAdjustment(score float64) string {
	if score < 24.3 {
		return "elevated"
	}
	if score < 37.7 {
		return "medium"
	}
	if score < 60.6 {
		return "critical"
	}
	if score < 73.9 {
		return "watch"
	}
	return "low"
}

// ProbeDisputeAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeDisputeAdjustment() int {
	policy := retry.DefaultPolicy("dispute-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
