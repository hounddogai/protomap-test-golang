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

// DelistingNoticeStatus where a delisting notice is in its life cycle.
type DelistingNoticeStatus string

const (
	DelistingNoticeStatusIdle     DelistingNoticeStatus = "idle"
	DelistingNoticeStatusWarming  DelistingNoticeStatus = "warming"
	DelistingNoticeStatusReady    DelistingNoticeStatus = "ready"
	DelistingNoticeStatusDraining DelistingNoticeStatus = "draining"
	DelistingNoticeStatusStopped  DelistingNoticeStatus = "stopped"
)

// DelistingNotice is one delisting notice, with what the planners need to act on it.
type DelistingNotice struct {
	Code         string
	Label        string
	LeadTimeDays int
	Attempts     int
	Retries      int
	Status       DelistingNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingNotice) IsTerminal() bool {
	switch d.Status {
	case DelistingNoticeStatusStopped:
		return true
	}
	return false
}

func (d *DelistingNotice) CanMoveTo(next DelistingNoticeStatus) bool {
	switch d.Status {
	case DelistingNoticeStatusIdle:
		return next == DelistingNoticeStatusReady
	case DelistingNoticeStatusWarming:
		return next == DelistingNoticeStatusStopped
	case DelistingNoticeStatusReady:
		switch next {
		case DelistingNoticeStatusDraining:
			return true
		}
		return false
	case DelistingNoticeStatusDraining:
		switch next {
		case DelistingNoticeStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingNotice) MoveTo(next DelistingNoticeStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting notice %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingNotice) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "delisting notice", d.Code)
}

func (d *DelistingNotice) WeightedTotal() float64 {
	return math.Round((float64(d.Attempts)+float64(d.LeadTimeDays))*100) / 100
}

func (d *DelistingNotice) Copy() *DelistingNotice {
	return &DelistingNotice{
		Code:         d.Code,
		Label:        d.Label,
		LeadTimeDays: d.LeadTimeDays,
		Attempts:     d.Attempts,
		Retries:      d.Retries,
		Status:       d.Status,
	}
}

func (d *DelistingNotice) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDelistingNotice starts a delisting notice in status idle.
func NewDelistingNotice(code string, label string) *DelistingNotice {
	return &DelistingNotice{
		Code:         code,
		Label:        label,
		LeadTimeDays: 0,
		Attempts:     0,
		Retries:      0,
		Status:       DelistingNoticeStatusIdle,
	}
}

// DelistingNoticeRule is a rule a delisting notice must pass. Check returns its problems, or none.
type DelistingNoticeRule interface {
	Check(item *DelistingNotice) []string
}

type DelistingNoticeAllowedCodeRule struct {
	Allowed []string
}

var _ DelistingNoticeRule = (*DelistingNoticeAllowedCodeRule)(nil)

func (d *DelistingNoticeAllowedCodeRule) Check(item *DelistingNotice) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

type DelistingNoticeLabelLengthRule struct {
	MaxLength int
}

var _ DelistingNoticeRule = (*DelistingNoticeLabelLengthRule)(nil)

func (d *DelistingNoticeLabelLengthRule) Check(item *DelistingNotice) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingNoticeCodePrefixRule struct {
	Prefix string
}

var _ DelistingNoticeRule = (*DelistingNoticeCodePrefixRule)(nil)

func (d *DelistingNoticeCodePrefixRule) Check(item *DelistingNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DelistingNoticeValidator runs every rule of a delisting notice.
type DelistingNoticeValidator struct {
	Rules []DelistingNoticeRule
}

func (d *DelistingNoticeValidator) Validate(item *DelistingNotice) []string {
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

func (d *DelistingNoticeValidator) RequireValid(item *DelistingNotice) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingNoticeValidator) ValidateAll(items []*DelistingNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingNoticeValidator() *DelistingNoticeValidator {
	return &DelistingNoticeValidator{
		Rules: []DelistingNoticeRule{
			&DelistingNoticeAllowedCodeRule{Allowed: []string{"strict", "lenient", "regional"}},
			&DelistingNoticeLabelLengthRule{MaxLength: 120},
			&DelistingNoticeCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// DelistingNoticeStore keeps delisting notices by code.
type DelistingNoticeStore interface {
	Find(code string) (*DelistingNotice, bool)
	Save(item *DelistingNotice)
	Remove(code string) bool
	List() []*DelistingNotice
}

// MemoryDelistingNoticeStore keeps records in memory, in the order they were first saved.
type MemoryDelistingNoticeStore struct {
	Items map[string]*DelistingNotice
	Order []string
}

var _ DelistingNoticeStore = (*MemoryDelistingNoticeStore)(nil)

func (m *MemoryDelistingNoticeStore) Find(code string) (*DelistingNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingNoticeStore) Save(item *DelistingNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingNoticeStore) Remove(code string) bool {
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

func (m *MemoryDelistingNoticeStore) List() []*DelistingNotice {
	out := []*DelistingNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingNoticeStore() DelistingNoticeStore {
	return &MemoryDelistingNoticeStore{Items: map[string]*DelistingNotice{}, Order: []string{}}
}

// CachedDelistingNoticeStore serves reads from a short-lived cache in front of another store.
type CachedDelistingNoticeStore struct {
	Inner  DelistingNoticeStore
	Cache  *cache.TTLCache[*DelistingNotice]
	Hits   int
	Misses int
}

var _ DelistingNoticeStore = (*CachedDelistingNoticeStore)(nil)

func (c *CachedDelistingNoticeStore) Find(code string) (*DelistingNotice, bool) {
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

func (c *CachedDelistingNoticeStore) Save(item *DelistingNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingNoticeStore) List() []*DelistingNotice {
	return c.Inner.List()
}

func NewCachedDelistingNoticeStore(inner DelistingNoticeStore, ttl int, clockValue clock.Clock) DelistingNoticeStore {
	return &CachedDelistingNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingNotice](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingNoticeQuery selects delisting notices. Empty fields match all.
type DelistingNoticeQuery struct {
	Label       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (d *DelistingNoticeQuery) Matches(item *DelistingNotice) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.Attempts < d.MinAttempts {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingNoticeQuery) Apply(items []*DelistingNotice) []*DelistingNotice {
	matched := collections.Filter(items, func(candidate *DelistingNotice) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingNotices(store DelistingNoticeStore, query *DelistingNoticeQuery) []*DelistingNotice {
	return query.Apply(store.List())
}

// DelistingNoticeStep is one step of the delisting notice calculation.
type DelistingNoticeStep interface {
	Describe() string
	Adjust(item *DelistingNotice, value float64) float64
}

type PercentDelistingNoticeAdjuster struct {
	Percent float64
}

var _ DelistingNoticeStep = (*PercentDelistingNoticeAdjuster)(nil)

func (p *PercentDelistingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDelistingNoticeAdjuster) Adjust(item *DelistingNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedDelistingNoticeAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingNoticeStep = (*FlaggedDelistingNoticeAdjuster)(nil)

func (f *FlaggedDelistingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingNoticeAdjuster) Adjust(item *DelistingNotice, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingDelistingNoticeAdjuster struct {
	Step float64
}

var _ DelistingNoticeStep = (*RoundingDelistingNoticeAdjuster)(nil)

func (r *RoundingDelistingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDelistingNoticeAdjuster) Adjust(item *DelistingNotice, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type DelistingNoticeRetriesOffsetAdjuster struct {
	Weight float64
}

var _ DelistingNoticeStep = (*DelistingNoticeRetriesOffsetAdjuster)(nil)

func (d *DelistingNoticeRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", d.Weight)
}

func (d *DelistingNoticeRetriesOffsetAdjuster) Adjust(item *DelistingNotice, value float64) float64 {
	return value + float64(item.Retries)*d.Weight
}

// DelistingNoticeEngine runs the delisting notice steps in order and keeps a trace of each.
type DelistingNoticeEngine struct {
	Steps   []DelistingNoticeStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingNoticeEngine) Evaluate(item *DelistingNotice) float64 {
	current := item.WeightedTotal()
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

func (d *DelistingNoticeEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingNoticeEngine) EvaluateAll(items []*DelistingNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDelistingNoticeEngine(flagsValue *flags.Registry) *DelistingNoticeEngine {
	return &DelistingNoticeEngine{
		Steps: []DelistingNoticeStep{
			&PercentDelistingNoticeAdjuster{Percent: -12.9},
			&FlaggedDelistingNoticeAdjuster{Flags: flagsValue, Flag: "delisting-notice-tiered", Percent: 7.7},
			&RoundingDelistingNoticeAdjuster{Step: 5.0},
			&DelistingNoticeRetriesOffsetAdjuster{Weight: 1.73},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 59049.0,
	}
}

// DelistingNoticeView how screens and exports show a delisting notice.
type DelistingNoticeView struct {
	Code         string
	LabelText    string
	LeadTimeDays string
	Attempts     string
	RetriesText  string
	StatusLabel  string
}

func ToDelistingNoticeView(item *DelistingNotice) *DelistingNoticeView {
	return &DelistingNoticeView{
		Code:         item.Code,
		LabelText:    text.Truncate(item.Label, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Attempts:     strconv.Itoa(item.Attempts),
		RetriesText:  strconv.Itoa(item.Retries),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingNoticeViews(items []*DelistingNotice) []*DelistingNoticeView {
	views := []*DelistingNoticeView{}
	for _, item := range items {
		views = append(views, ToDelistingNoticeView(item))
	}
	return views
}

func SumDelistingNoticeView(view *DelistingNoticeView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedAttempts) + float64(parsedRetries), nil
}

// DelistingNoticeReport totals of delisting notices by label.
type DelistingNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingNoticeReport) Render() string {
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

func BuildDelistingNoticeReport(title string, items []*DelistingNotice, clockValue clock.Clock) *DelistingNoticeReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &DelistingNoticeReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DelistingNoticeService moves delisting notices through their life cycle and keeps a journal of what it did.
type DelistingNoticeService struct {
	Store     DelistingNoticeStore
	Validator *DelistingNoticeValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DelistingNoticeEngine
}

func (d *DelistingNoticeService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DelistingNoticeService) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting notice %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DelistingNoticeStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (d *DelistingNoticeService) Retire(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting notice %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DelistingNoticeStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (d *DelistingNoticeService) Score(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("delisting notice %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DelistingNoticeService) Sweep(cutoff int) int {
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

func NewDelistingNoticeService(store DelistingNoticeStore, clockValue clock.Clock, flagsValue *flags.Registry) *DelistingNoticeService {
	return &DelistingNoticeService{
		Store:     store,
		Validator: DefaultDelistingNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDelistingNoticeEngine(flagsValue),
	}
}

// ProbeDelistingNotice runs the default retry policy against a probe that succeeds late.
func ProbeDelistingNotice() int {
	policy := retry.DefaultPolicy("delisting-notice")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeDelistingNoticeCode puts a delisting notice code in its canonical DN- form.
func NormalizeDelistingNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DN-") {
		return clean
	}
	return fmt.Sprintf("DN-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyDelistingNotice names the band a delisting notice score falls in.
func ClassifyDelistingNotice(score float64) string {
	if score < 27.4 {
		return "critical"
	}
	if score < 62.8 {
		return "minimal"
	}
	if score < 95.6 {
		return "low"
	}
	return "ok"
}

func DelistingNoticeWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.84
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
