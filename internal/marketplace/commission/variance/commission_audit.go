package variance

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CommissionAuditStatus where a commission audit is in its life cycle.
type CommissionAuditStatus string

const (
	CommissionAuditStatusDraft     CommissionAuditStatus = "draft"
	CommissionAuditStatusPending   CommissionAuditStatus = "pending"
	CommissionAuditStatusActive    CommissionAuditStatus = "active"
	CommissionAuditStatusSuspended CommissionAuditStatus = "suspended"
	CommissionAuditStatusClosed    CommissionAuditStatus = "closed"
)

// CommissionAudit is a commission audit. Its code is unique within a tenant.
type CommissionAudit struct {
	Code       string
	Label      string
	MarginRate float64
	Channel    string
	Visible    bool
	Rate       float64
	Version    int
	Sequence   int
	Revision   int
	UnitPrice  float64
	Status     CommissionAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionAudit) IsTerminal() bool {
	switch c.Status {
	case CommissionAuditStatusClosed:
		return true
	}
	return false
}

func (c *CommissionAudit) CanMoveTo(next CommissionAuditStatus) bool {
	switch c.Status {
	case CommissionAuditStatusDraft:
		switch next {
		case CommissionAuditStatusPending, CommissionAuditStatusClosed:
			return true
		}
		return false
	case CommissionAuditStatusPending:
		switch next {
		case CommissionAuditStatusActive, CommissionAuditStatusSuspended:
			return true
		}
		return false
	case CommissionAuditStatusActive:
		switch next {
		case CommissionAuditStatusClosed:
			return true
		}
		return false
	case CommissionAuditStatusSuspended:
		switch next {
		case CommissionAuditStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionAudit) MoveTo(next CommissionAuditStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission audit %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Version += 1
	return nil
}

func (c *CommissionAudit) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CommissionAudit) NetExposure() float64 {
	return math.Round((float64(c.Sequence)+c.UnitPrice)*100) / 100
}

func (c *CommissionAudit) Copy() *CommissionAudit {
	return &CommissionAudit{
		Code:       c.Code,
		Label:      c.Label,
		MarginRate: c.MarginRate,
		Channel:    c.Channel,
		Visible:    c.Visible,
		Rate:       c.Rate,
		Version:    c.Version,
		Sequence:   c.Sequence,
		Revision:   c.Revision,
		UnitPrice:  c.UnitPrice,
		Status:     c.Status,
	}
}

func (c *CommissionAudit) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewCommissionAudit starts a commission audit in status draft.
func NewCommissionAudit(code string, label string) *CommissionAudit {
	return &CommissionAudit{
		Code:       code,
		Label:      label,
		MarginRate: 0.0,
		Channel:    "",
		Visible:    false,
		Rate:       0.0,
		Version:    0,
		Sequence:   0,
		Revision:   0,
		UnitPrice:  0.0,
		Status:     CommissionAuditStatusDraft,
	}
}

// CommissionAuditRule is a rule a commission audit must pass. Check returns its problems, or none.
type CommissionAuditRule interface {
	Check(item *CommissionAudit) []string
}

type CommissionAuditSequenceRangeRule struct {
	Min int
	Max int
}

var _ CommissionAuditRule = (*CommissionAuditSequenceRangeRule)(nil)

func (c *CommissionAuditSequenceRangeRule) Check(item *CommissionAudit) []string {
	value := item.Sequence
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionAuditRateRangeRule struct {
	Min float64
	Max float64
}

var _ CommissionAuditRule = (*CommissionAuditRateRangeRule)(nil)

func (c *CommissionAuditRateRangeRule) Check(item *CommissionAudit) []string {
	value := item.Rate
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionAuditLabelLengthRule struct {
	MaxLength int
}

var _ CommissionAuditRule = (*CommissionAuditLabelLengthRule)(nil)

func (c *CommissionAuditLabelLengthRule) Check(item *CommissionAudit) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionAuditAllowedLabelRule struct {
	Allowed []string
}

var _ CommissionAuditRule = (*CommissionAuditAllowedLabelRule)(nil)

func (c *CommissionAuditAllowedLabelRule) Check(item *CommissionAudit) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is out of range", item.Label)}
	}
	return []string{}
}

type CommissionAuditVersionRangeRule struct {
	Min int
	Max int
}

var _ CommissionAuditRule = (*CommissionAuditVersionRangeRule)(nil)

func (c *CommissionAuditVersionRangeRule) Check(item *CommissionAudit) []string {
	value := item.Version
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CommissionAuditCodePrefixRule struct {
	Prefix string
}

var _ CommissionAuditRule = (*CommissionAuditCodePrefixRule)(nil)

func (c *CommissionAuditCodePrefixRule) Check(item *CommissionAudit) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// CommissionAuditValidator runs every rule of a commission audit.
type CommissionAuditValidator struct {
	Rules []CommissionAuditRule
}

func (c *CommissionAuditValidator) Validate(item *CommissionAudit) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CommissionAuditValidator) RequireValid(item *CommissionAudit) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionAuditValidator) ValidateAll(items []*CommissionAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionAuditValidator() *CommissionAuditValidator {
	return &CommissionAuditValidator{
		Rules: []CommissionAuditRule{
			&CommissionAuditSequenceRangeRule{Min: 16, Max: 86400},
			&CommissionAuditRateRangeRule{Min: 9.2, Max: 699.9},
			&CommissionAuditLabelLengthRule{MaxLength: 80},
			&CommissionAuditAllowedLabelRule{Allowed: []string{"scheduled", "regional", "batched"}},
			&CommissionAuditVersionRangeRule{Min: 80, Max: 1000},
			&CommissionAuditCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// CommissionAuditStore keeps commission audits by code.
type CommissionAuditStore interface {
	Find(code string) (*CommissionAudit, bool)
	Save(item *CommissionAudit)
	Remove(code string) bool
	List() []*CommissionAudit
}

// MemoryCommissionAuditStore keeps records in memory, in the order they were first saved.
type MemoryCommissionAuditStore struct {
	Items map[string]*CommissionAudit
	Order []string
}

var _ CommissionAuditStore = (*MemoryCommissionAuditStore)(nil)

func (m *MemoryCommissionAuditStore) Find(code string) (*CommissionAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionAuditStore) Save(item *CommissionAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionAuditStore) Remove(code string) bool {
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

func (m *MemoryCommissionAuditStore) List() []*CommissionAudit {
	out := []*CommissionAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionAuditStore() CommissionAuditStore {
	return &MemoryCommissionAuditStore{Items: map[string]*CommissionAudit{}, Order: []string{}}
}

// CachedCommissionAuditStore serves reads from a short-lived cache in front of another store.
type CachedCommissionAuditStore struct {
	Inner  CommissionAuditStore
	Cache  *cache.TTLCache[*CommissionAudit]
	Hits   int
	Misses int
}

var _ CommissionAuditStore = (*CachedCommissionAuditStore)(nil)

func (c *CachedCommissionAuditStore) Find(code string) (*CommissionAudit, bool) {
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

func (c *CachedCommissionAuditStore) Save(item *CommissionAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionAuditStore) List() []*CommissionAudit {
	return c.Inner.List()
}

func NewCachedCommissionAuditStore(inner CommissionAuditStore, ttl int, clockValue clock.Clock) CommissionAuditStore {
	return &CachedCommissionAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionAudit](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionAuditQuery selects commission audits. Empty fields match all.
type CommissionAuditQuery struct {
	Channel       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (c *CommissionAuditQuery) Matches(item *CommissionAudit) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
		return false
	}
	if item.MarginRate < c.MinMarginRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionAuditQuery) Apply(items []*CommissionAudit) []*CommissionAudit {
	matched := collections.Filter(items, func(candidate *CommissionAudit) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionAudits(store CommissionAuditStore, query *CommissionAuditQuery) []*CommissionAudit {
	return query.Apply(store.List())
}

// CommissionAuditAdjuster is one step of the commission audit calculation.
type CommissionAuditAdjuster interface {
	Describe() string
	Adjust(item *CommissionAudit, value float64) float64
}

type MinimumCommissionAuditAdjuster struct {
	Minimum float64
}

var _ CommissionAuditAdjuster = (*MinimumCommissionAuditAdjuster)(nil)

func (m *MinimumCommissionAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCommissionAuditAdjuster) Adjust(item *CommissionAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedCommissionAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CommissionAuditAdjuster = (*FlaggedCommissionAuditAdjuster)(nil)

func (f *FlaggedCommissionAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCommissionAuditAdjuster) Adjust(item *CommissionAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingCommissionAuditAdjuster struct {
	Step float64
}

var _ CommissionAuditAdjuster = (*RoundingCommissionAuditAdjuster)(nil)

func (r *RoundingCommissionAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCommissionAuditAdjuster) Adjust(item *CommissionAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CommissionAuditEngine runs the commission audit steps in order and keeps a trace of each.
type CommissionAuditEngine struct {
	Steps   []CommissionAuditAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionAuditEngine) Price(item *CommissionAudit) float64 {
	current := item.NetExposure()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CommissionAuditEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionAuditEngine) EvaluateAll(items []*CommissionAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCommissionAuditEngine(flagsValue *flags.Registry) *CommissionAuditEngine {
	return &CommissionAuditEngine{
		Steps: []CommissionAuditAdjuster{
			&MinimumCommissionAuditAdjuster{Minimum: 10.2},
			&FlaggedCommissionAuditAdjuster{Flags: flagsValue, Flag: "commission-audit-seasonal", Percent: -5.5},
			&RoundingCommissionAuditAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 20365.8,
	}
}

// CommissionAuditView how screens and exports show a commission audit.
type CommissionAuditView struct {
	Code         string
	LabelText    string
	MarginRate   string
	Channel      string
	Visible      string
	RateText     string
	VersionText  string
	SequenceText string
	Revision     string
	UnitPrice    string
	StatusLabel  string
}

func ToCommissionAuditView(item *CommissionAudit) *CommissionAuditView {
	return &CommissionAuditView{
		Code:         item.Code,
		LabelText:    item.Label,
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Channel:      text.Truncate(item.Channel, 40),
		Visible:      fmt.Sprintf("%v", item.Visible),
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		VersionText:  strconv.Itoa(item.Version),
		SequenceText: strconv.Itoa(item.Sequence),
		Revision:     strconv.Itoa(item.Revision),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionAuditViews(items []*CommissionAudit) []*CommissionAuditView {
	views := []*CommissionAuditView{}
	for _, item := range items {
		views = append(views, ToCommissionAuditView(item))
	}
	return views
}

func SumCommissionAuditView(view *CommissionAuditView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return parsedMarginRate + parsedRate + float64(parsedVersion), nil
}

// CommissionAuditReport totals of commission audits by channel.
type CommissionAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CommissionAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CommissionAuditReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCommissionAuditReport(title string, items []*CommissionAudit, clockValue clock.Clock) *CommissionAuditReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetExposure()
		counts[key] += 1
	}
	return &CommissionAuditReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CommissionAuditManager moves commission audits through their life cycle and keeps a journal of what it did.
type CommissionAuditManager struct {
	Store     CommissionAuditStore
	Validator *CommissionAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CommissionAuditEngine
}

func (c *CommissionAuditManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CommissionAuditManager) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission audit %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CommissionAuditStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (c *CommissionAuditManager) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission audit %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CommissionAuditStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (c *CommissionAuditManager) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("commission audit %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CommissionAuditManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCommissionAuditManager(store CommissionAuditStore, clockValue clock.Clock, flagsValue *flags.Registry) *CommissionAuditManager {
	return &CommissionAuditManager{
		Store:     store,
		Validator: DefaultCommissionAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCommissionAuditEngine(flagsValue),
	}
}

func CommissionAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.44
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeCommissionAuditCode puts a commission audit code in its canonical CA- form.
func NormalizeCommissionAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CA-") {
		return clean
	}
	return fmt.Sprintf("CA-%v", strings.ReplaceAll(clean, " ", "-"))
}
