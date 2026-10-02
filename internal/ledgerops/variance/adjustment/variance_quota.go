package adjustment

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

// VarianceQuotaStatus where a variance quota is in its life cycle.
type VarianceQuotaStatus string

const (
	VarianceQuotaStatusProposed  VarianceQuotaStatus = "proposed"
	VarianceQuotaStatusApproved  VarianceQuotaStatus = "approved"
	VarianceQuotaStatusRejected  VarianceQuotaStatus = "rejected"
	VarianceQuotaStatusWithdrawn VarianceQuotaStatus = "withdrawn"
)

// VarianceQuota is the record of a variance quota and its current status.
type VarianceQuota struct {
	Code     string
	Title    string
	Currency string
	Active   bool
	Cost     float64
	Approved bool
	Ceiling  float64
	Channel  string
	Summary  string
	Status   VarianceQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceQuota) IsTerminal() bool {
	switch v.Status {
	case VarianceQuotaStatusWithdrawn:
		return true
	}
	return false
}

func (v *VarianceQuota) CanMoveTo(next VarianceQuotaStatus) bool {
	switch v.Status {
	case VarianceQuotaStatusProposed:
		switch next {
		case VarianceQuotaStatusRejected, VarianceQuotaStatusWithdrawn:
			return true
		}
		return false
	case VarianceQuotaStatusApproved:
		switch next {
		case VarianceQuotaStatusRejected, VarianceQuotaStatusWithdrawn:
			return true
		}
		return false
	case VarianceQuotaStatusRejected:
		return next == VarianceQuotaStatusWithdrawn
	}
	return false
}

func (v *VarianceQuota) MoveTo(next VarianceQuotaStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance quota %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceQuota) Label() string {
	return fmt.Sprintf("%v: %v", v.Code, v.Title)
}

func (v *VarianceQuota) ProjectedValue() float64 {
	return math.Round(v.Ceiling*v.Cost*100) / 100
}

func (v *VarianceQuota) Copy() *VarianceQuota {
	return &VarianceQuota{
		Code:     v.Code,
		Title:    v.Title,
		Currency: v.Currency,
		Active:   v.Active,
		Cost:     v.Cost,
		Approved: v.Approved,
		Ceiling:  v.Ceiling,
		Channel:  v.Channel,
		Summary:  v.Summary,
		Status:   v.Status,
	}
}

func (v *VarianceQuota) GroupKey() string {
	return text.Normalize(v.Channel)
}

// NewVarianceQuota starts a variance quota in status proposed.
func NewVarianceQuota(code string, title string) *VarianceQuota {
	return &VarianceQuota{
		Code:     code,
		Title:    title,
		Currency: "",
		Active:   false,
		Cost:     0.0,
		Approved: false,
		Ceiling:  0.0,
		Channel:  "",
		Summary:  "",
		Status:   VarianceQuotaStatusProposed,
	}
}

// VarianceQuotaRule is a rule a variance quota must pass. Check returns its problems, or none.
type VarianceQuotaRule interface {
	Check(item *VarianceQuota) []string
}

type VarianceQuotaRequiredCurrencyRule struct {
	Message string
}

var _ VarianceQuotaRule = (*VarianceQuotaRequiredCurrencyRule)(nil)

func (v *VarianceQuotaRequiredCurrencyRule) Check(item *VarianceQuota) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceQuotaRequiredTitleRule struct {
	Message string
}

var _ VarianceQuotaRule = (*VarianceQuotaRequiredTitleRule)(nil)

func (v *VarianceQuotaRequiredTitleRule) Check(item *VarianceQuota) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceQuotaCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ VarianceQuotaRule = (*VarianceQuotaCeilingRangeRule)(nil)

func (v *VarianceQuotaCeilingRangeRule) Check(item *VarianceQuota) []string {
	value := item.Ceiling
	if value < v.Min || value > v.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, v.Min, v.Max)}
	}
	return []string{}
}

type VarianceQuotaTitleLengthRule struct {
	MaxLength int
}

var _ VarianceQuotaRule = (*VarianceQuotaTitleLengthRule)(nil)

func (v *VarianceQuotaTitleLengthRule) Check(item *VarianceQuota) []string {
	size := len(item.Title)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceQuotaAllowedChannelRule struct {
	Allowed []string
}

var _ VarianceQuotaRule = (*VarianceQuotaAllowedChannelRule)(nil)

func (v *VarianceQuotaAllowedChannelRule) Check(item *VarianceQuota) []string {
	if len(v.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(v.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is stale", item.Channel)}
	}
	return []string{}
}

type VarianceQuotaChannelLengthRule struct {
	MaxLength int
}

var _ VarianceQuotaRule = (*VarianceQuotaChannelLengthRule)(nil)

func (v *VarianceQuotaChannelLengthRule) Check(item *VarianceQuota) []string {
	size := len(item.Channel)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

// VarianceQuotaValidator runs every rule of a variance quota.
type VarianceQuotaValidator struct {
	Rules []VarianceQuotaRule
}

func (v *VarianceQuotaValidator) Validate(item *VarianceQuota) []string {
	problems := []string{}
	for _, rule := range v.Rules {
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

func (v *VarianceQuotaValidator) RequireValid(item *VarianceQuota) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceQuotaValidator) ValidateAll(items []*VarianceQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceQuotaValidator() *VarianceQuotaValidator {
	return &VarianceQuotaValidator{
		Rules: []VarianceQuotaRule{
			&VarianceQuotaRequiredCurrencyRule{Message: "variance quota needs this field"},
			&VarianceQuotaRequiredTitleRule{Message: "variance quota needs a value"},
			&VarianceQuotaCeilingRangeRule{Min: 2.8, Max: 285.0},
			&VarianceQuotaTitleLengthRule{MaxLength: 120},
			&VarianceQuotaAllowedChannelRule{Allowed: []string{}},
			&VarianceQuotaChannelLengthRule{MaxLength: 32},
		},
	}
}

// VarianceQuotaStore keeps variance quotas by code.
type VarianceQuotaStore interface {
	Find(code string) (*VarianceQuota, bool)
	Save(item *VarianceQuota)
	Remove(code string) bool
	List() []*VarianceQuota
}

// MemoryVarianceQuotaStore keeps records in memory, in the order they were first saved.
type MemoryVarianceQuotaStore struct {
	Items map[string]*VarianceQuota
	Order []string
}

var _ VarianceQuotaStore = (*MemoryVarianceQuotaStore)(nil)

func (m *MemoryVarianceQuotaStore) Find(code string) (*VarianceQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceQuotaStore) Save(item *VarianceQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceQuotaStore) Remove(code string) bool {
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

func (m *MemoryVarianceQuotaStore) List() []*VarianceQuota {
	out := []*VarianceQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceQuotaStore() VarianceQuotaStore {
	return &MemoryVarianceQuotaStore{Items: map[string]*VarianceQuota{}, Order: []string{}}
}

// CachedVarianceQuotaStore serves reads from a short-lived cache in front of another store.
type CachedVarianceQuotaStore struct {
	Inner  VarianceQuotaStore
	Cache  *cache.TTLCache[*VarianceQuota]
	Hits   int
	Misses int
}

var _ VarianceQuotaStore = (*CachedVarianceQuotaStore)(nil)

func (c *CachedVarianceQuotaStore) Find(code string) (*VarianceQuota, bool) {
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

func (c *CachedVarianceQuotaStore) Save(item *VarianceQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceQuotaStore) List() []*VarianceQuota {
	return c.Inner.List()
}

func NewCachedVarianceQuotaStore(inner VarianceQuotaStore, ttl int, clockValue clock.Clock) VarianceQuotaStore {
	return &CachedVarianceQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceQuota](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceQuotaQuery selects variance quotas. Empty fields match all.
type VarianceQuotaQuery struct {
	Channel    string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (v *VarianceQuotaQuery) Matches(item *VarianceQuota) bool {
	if v.Channel != "" && text.Normalize(item.Channel) != text.Normalize(v.Channel) {
		return false
	}
	if item.Ceiling < v.MinCeiling {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceQuotaQuery) Apply(items []*VarianceQuota) []*VarianceQuota {
	matched := collections.Filter(items, func(candidate *VarianceQuota) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceQuotas(store VarianceQuotaStore, query *VarianceQuotaQuery) []*VarianceQuota {
	return query.Apply(store.List())
}

// VarianceQuotaStep is one step of the variance quota calculation.
type VarianceQuotaStep interface {
	Describe() string
	Adjust(item *VarianceQuota, value float64) float64
}

type CapVarianceQuotaAdjuster struct {
	Cap float64
}

var _ VarianceQuotaStep = (*CapVarianceQuotaAdjuster)(nil)

func (c *CapVarianceQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapVarianceQuotaAdjuster) Adjust(item *VarianceQuota, value float64) float64 {
	return min(value, c.Cap)
}

type ChannelVarianceQuotaAdjuster struct {
	Factors map[string]float64
}

var _ VarianceQuotaStep = (*ChannelVarianceQuotaAdjuster)(nil)

func (c *ChannelVarianceQuotaAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelVarianceQuotaAdjuster) Adjust(item *VarianceQuota, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumVarianceQuotaAdjuster struct {
	Minimum float64
}

var _ VarianceQuotaStep = (*MinimumVarianceQuotaAdjuster)(nil)

func (m *MinimumVarianceQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumVarianceQuotaAdjuster) Adjust(item *VarianceQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type VarianceQuotaCostOffsetAdjuster struct {
	Weight float64
}

var _ VarianceQuotaStep = (*VarianceQuotaCostOffsetAdjuster)(nil)

func (v *VarianceQuotaCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", v.Weight)
}

func (v *VarianceQuotaCostOffsetAdjuster) Adjust(item *VarianceQuota, value float64) float64 {
	return value + item.Cost*v.Weight
}

// VarianceQuotaEngine runs the variance quota steps in order and keeps a trace of each.
type VarianceQuotaEngine struct {
	Steps   []VarianceQuotaStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (v *VarianceQuotaEngine) Run(item *VarianceQuota) float64 {
	current := item.ProjectedValue()
	v.Trace = []string{}
	for index := range len(v.Steps) {
		step := v.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			v.Trace = append(v.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < v.Floor {
		return v.Floor
	}
	if current > v.Ceiling {
		return v.Ceiling
	}
	return current
}

func (v *VarianceQuotaEngine) Explain() string {
	return strings.Join(v.Trace, "\n")
}

func (v *VarianceQuotaEngine) EvaluateAll(items []*VarianceQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = v.Run(item)
	}
	return results
}

func DefaultVarianceQuotaEngine() *VarianceQuotaEngine {
	return &VarianceQuotaEngine{
		Steps: []VarianceQuotaStep{
			&CapVarianceQuotaAdjuster{Cap: 36983.0},
			&ChannelVarianceQuotaAdjuster{
				Factors: map[string]float64{"retail": 0.95, "central": 1.1, "east": 0.72},
			},
			&MinimumVarianceQuotaAdjuster{Minimum: 10.2},
			&VarianceQuotaCostOffsetAdjuster{Weight: 1.0},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 59395.8,
	}
}

// VarianceQuotaView how screens and exports show a variance quota.
type VarianceQuotaView struct {
	Code         string
	TitleText    string
	Currency     string
	Active       string
	Cost         string
	ApprovedText string
	Ceiling      string
	Channel      string
	Summary      string
	StatusLabel  string
}

func ToVarianceQuotaView(item *VarianceQuota) *VarianceQuotaView {
	return &VarianceQuotaView{
		Code:         item.Code,
		TitleText:    item.Title,
		Currency:     item.Currency,
		Active:       fmt.Sprintf("%v", item.Active),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Channel:      item.Channel,
		Summary:      item.Summary,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceQuotaViews(items []*VarianceQuota) []*VarianceQuotaView {
	views := []*VarianceQuotaView{}
	for _, item := range items {
		views = append(views, ToVarianceQuotaView(item))
	}
	return views
}

func SumVarianceQuotaView(view *VarianceQuotaView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedCost + parsedCeiling, nil
}

// VarianceQuotaReport totals of variance quotas by channel.
type VarianceQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (v *VarianceQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(v.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return v.Totals[key] })
	return collections.Take(ranked, count)
}

func (v *VarianceQuotaReport) Render() string {
	tableValue := table.NewTable(v.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(v.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildVarianceQuotaReport(title string, items []*VarianceQuota, clockValue clock.Clock) *VarianceQuotaReport {
	groups := collections.GroupBy(items, func(entry *VarianceQuota) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *VarianceQuota) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &VarianceQuotaReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// VarianceQuotaWorkflow moves variance quotas through their life cycle and keeps a journal of what it did.
type VarianceQuotaWorkflow struct {
	Store     VarianceQuotaStore
	Validator *VarianceQuotaValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *VarianceQuotaEngine
}

func (v *VarianceQuotaWorkflow) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceQuotaWorkflow) Start(code string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance quota %v not found", code)
	}
	if err := v.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(VarianceQuotaStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (v *VarianceQuotaWorkflow) Finish(code string, reason string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance quota %v not found", code)
	}
	if item.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(VarianceQuotaStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (v *VarianceQuotaWorkflow) Estimate(code string) (float64, error) {
	item, ok := v.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("variance quota %v not found", code)
	}
	result := v.Engine.Run(item)
	v.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (v *VarianceQuotaWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range v.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := v.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		v.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewVarianceQuotaWorkflow(store VarianceQuotaStore, clockValue clock.Clock) *VarianceQuotaWorkflow {
	return &VarianceQuotaWorkflow{
		Store:     store,
		Validator: DefaultVarianceQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultVarianceQuotaEngine(),
	}
}

// NormalizeVarianceQuotaCode puts a variance quota code in its canonical VQ- form.
func NormalizeVarianceQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "VQ-") {
		return clean
	}
	return fmt.Sprintf("VQ-%v", strings.ReplaceAll(clean, " ", "-"))
}

func VarianceQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeVarianceQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func VarianceQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
