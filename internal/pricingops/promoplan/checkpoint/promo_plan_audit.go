package checkpoint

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PromoPlanAuditStatus where a promo plan audit is in its life cycle.
type PromoPlanAuditStatus string

const (
	PromoPlanAuditStatusDraft     PromoPlanAuditStatus = "draft"
	PromoPlanAuditStatusPending   PromoPlanAuditStatus = "pending"
	PromoPlanAuditStatusActive    PromoPlanAuditStatus = "active"
	PromoPlanAuditStatusSuspended PromoPlanAuditStatus = "suspended"
	PromoPlanAuditStatusClosed    PromoPlanAuditStatus = "closed"
)

// PromoPlanAudit is a promo plan audit. Its code is unique within a tenant.
type PromoPlanAudit struct {
	Code     string
	Name     string
	EndsAt   int
	Title    string
	Brand    string
	Pinned   bool
	Checksum string
	Status   PromoPlanAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanAudit) IsTerminal() bool {
	switch p.Status {
	case PromoPlanAuditStatusClosed:
		return true
	}
	return false
}

func (p *PromoPlanAudit) CanMoveTo(next PromoPlanAuditStatus) bool {
	switch p.Status {
	case PromoPlanAuditStatusDraft:
		switch next {
		case PromoPlanAuditStatusActive:
			return true
		}
		return false
	case PromoPlanAuditStatusPending:
		switch next {
		case PromoPlanAuditStatusSuspended, PromoPlanAuditStatusClosed:
			return true
		}
		return false
	case PromoPlanAuditStatusActive:
		switch next {
		case PromoPlanAuditStatusSuspended, PromoPlanAuditStatusClosed:
			return true
		}
		return false
	case PromoPlanAuditStatusSuspended:
		return next == PromoPlanAuditStatusClosed
	}
	return false
}

func (p *PromoPlanAudit) MoveTo(next PromoPlanAuditStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan audit %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PromoPlanAudit) Label() string {
	return fmt.Sprintf("%v %v", "promo plan audit", p.Code)
}

func (p *PromoPlanAudit) MeasuredValue() float64 {
	return float64(p.EndsAt)
}

func (p *PromoPlanAudit) Copy() *PromoPlanAudit {
	return &PromoPlanAudit{
		Code:     p.Code,
		Name:     p.Name,
		EndsAt:   p.EndsAt,
		Title:    p.Title,
		Brand:    p.Brand,
		Pinned:   p.Pinned,
		Checksum: p.Checksum,
		Status:   p.Status,
	}
}

func (p *PromoPlanAudit) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPromoPlanAudit starts a promo plan audit in status draft.
func NewPromoPlanAudit(code string, name string) *PromoPlanAudit {
	return &PromoPlanAudit{
		Code:     code,
		Name:     name,
		EndsAt:   0,
		Title:    "",
		Brand:    "",
		Pinned:   false,
		Checksum: "",
		Status:   PromoPlanAuditStatusDraft,
	}
}

// PromoPlanAuditRule is a rule a promo plan audit must pass. Check returns its problems, or none.
type PromoPlanAuditRule interface {
	Check(item *PromoPlanAudit) []string
}

type PromoPlanAuditNameLengthRule struct {
	MaxLength int
}

var _ PromoPlanAuditRule = (*PromoPlanAuditNameLengthRule)(nil)

func (p *PromoPlanAuditNameLengthRule) Check(item *PromoPlanAudit) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanAuditCodePrefixRule struct {
	Prefix string
}

var _ PromoPlanAuditRule = (*PromoPlanAuditCodePrefixRule)(nil)

func (p *PromoPlanAuditCodePrefixRule) Check(item *PromoPlanAudit) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PromoPlanAuditRequiredTitleRule struct {
	Message string
}

var _ PromoPlanAuditRule = (*PromoPlanAuditRequiredTitleRule)(nil)

func (p *PromoPlanAuditRequiredTitleRule) Check(item *PromoPlanAudit) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PromoPlanAuditValidator runs every rule of a promo plan audit.
type PromoPlanAuditValidator struct {
	Rules []PromoPlanAuditRule
}

func (p *PromoPlanAuditValidator) Validate(item *PromoPlanAudit) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PromoPlanAuditValidator) RequireValid(item *PromoPlanAudit) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanAuditValidator) ValidateAll(items []*PromoPlanAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanAuditValidator() *PromoPlanAuditValidator {
	return &PromoPlanAuditValidator{
		Rules: []PromoPlanAuditRule{
			&PromoPlanAuditNameLengthRule{MaxLength: 86400},
			&PromoPlanAuditCodePrefixRule{Prefix: "Q"},
			&PromoPlanAuditRequiredTitleRule{Message: "promo plan audit needs a value"},
		},
	}
}

// PromoPlanAuditStore keeps promo plan audits by code.
type PromoPlanAuditStore interface {
	Find(code string) (*PromoPlanAudit, bool)
	Save(item *PromoPlanAudit)
	Remove(code string) bool
	List() []*PromoPlanAudit
}

// MemoryPromoPlanAuditStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanAuditStore struct {
	Items map[string]*PromoPlanAudit
	Order []string
}

var _ PromoPlanAuditStore = (*MemoryPromoPlanAuditStore)(nil)

func (m *MemoryPromoPlanAuditStore) Find(code string) (*PromoPlanAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanAuditStore) Save(item *PromoPlanAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanAuditStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanAuditStore) List() []*PromoPlanAudit {
	out := []*PromoPlanAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanAuditStore() PromoPlanAuditStore {
	return &MemoryPromoPlanAuditStore{Items: map[string]*PromoPlanAudit{}, Order: []string{}}
}

// CachedPromoPlanAuditStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanAuditStore struct {
	Inner  PromoPlanAuditStore
	Cache  *cache.TTLCache[*PromoPlanAudit]
	Hits   int
	Misses int
}

var _ PromoPlanAuditStore = (*CachedPromoPlanAuditStore)(nil)

func (c *CachedPromoPlanAuditStore) Find(code string) (*PromoPlanAudit, bool) {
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

func (c *CachedPromoPlanAuditStore) Save(item *PromoPlanAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanAuditStore) List() []*PromoPlanAudit {
	return c.Inner.List()
}

func NewCachedPromoPlanAuditStore(inner PromoPlanAuditStore, ttl int, clockValue clock.Clock) PromoPlanAuditStore {
	return &CachedPromoPlanAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanAudit](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanAuditQuery selects promo plan audits. Empty fields match all.
type PromoPlanAuditQuery struct {
	Name      string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (p *PromoPlanAuditQuery) Matches(item *PromoPlanAudit) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.EndsAt < p.MinEndsAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanAuditQuery) Apply(items []*PromoPlanAudit) []*PromoPlanAudit {
	matched := collections.Filter(items, func(candidate *PromoPlanAudit) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanAudits(store PromoPlanAuditStore, query *PromoPlanAuditQuery) []*PromoPlanAudit {
	return query.Apply(store.List())
}

// PromoPlanAuditStep is one step of the promo plan audit calculation.
type PromoPlanAuditStep interface {
	Describe() string
	Adjust(item *PromoPlanAudit, value float64) float64
}

type FlaggedPromoPlanAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PromoPlanAuditStep = (*FlaggedPromoPlanAuditAdjuster)(nil)

func (f *FlaggedPromoPlanAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPromoPlanAuditAdjuster) Adjust(item *PromoPlanAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NamePromoPlanAuditAdjuster struct {
	Factors map[string]float64
}

var _ PromoPlanAuditStep = (*NamePromoPlanAuditAdjuster)(nil)

func (n *NamePromoPlanAuditAdjuster) Describe() string {
	return "by name"
}

func (n *NamePromoPlanAuditAdjuster) Adjust(item *PromoPlanAudit, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PromoPlanAuditEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ PromoPlanAuditStep = (*PromoPlanAuditEndsAtOffsetAdjuster)(nil)

func (p *PromoPlanAuditEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", p.Weight)
}

func (p *PromoPlanAuditEndsAtOffsetAdjuster) Adjust(item *PromoPlanAudit, value float64) float64 {
	return value + float64(item.EndsAt)*p.Weight
}

type PercentPromoPlanAuditAdjuster struct {
	Percent float64
}

var _ PromoPlanAuditStep = (*PercentPromoPlanAuditAdjuster)(nil)

func (p *PercentPromoPlanAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPromoPlanAuditAdjuster) Adjust(item *PromoPlanAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PromoPlanAuditEngine runs the promo plan audit steps in order and keeps a trace of each.
type PromoPlanAuditEngine struct {
	Steps   []PromoPlanAuditStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanAuditEngine) Evaluate(item *PromoPlanAudit) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PromoPlanAuditEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanAuditEngine) EvaluateAll(items []*PromoPlanAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPromoPlanAuditEngine(flagsValue *flags.Registry) *PromoPlanAuditEngine {
	return &PromoPlanAuditEngine{
		Steps: []PromoPlanAuditStep{
			&FlaggedPromoPlanAuditAdjuster{Flags: flagsValue, Flag: "promo-plan-audit-lenient", Percent: -1.7},
			&NamePromoPlanAuditAdjuster{Factors: map[string]float64{"east": 0.94, "central": 1.01}},
			&PromoPlanAuditEndsAtOffsetAdjuster{Weight: 1.85},
			&PercentPromoPlanAuditAdjuster{Percent: -10.9},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 20685.0,
	}
}

// PromoPlanAuditView how screens and exports show a promo plan audit.
type PromoPlanAuditView struct {
	Code        string
	NameText    string
	EndsAtText  string
	TitleText   string
	BrandText   string
	Pinned      string
	Checksum    string
	StatusLabel string
}

func ToPromoPlanAuditView(item *PromoPlanAudit) *PromoPlanAuditView {
	return &PromoPlanAuditView{
		Code:        item.Code,
		NameText:    item.Name,
		EndsAtText:  strconv.Itoa(item.EndsAt),
		TitleText:   item.Title,
		BrandText:   text.Truncate(item.Brand, 80),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		Checksum:    text.Truncate(item.Checksum, 80),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanAuditViews(items []*PromoPlanAudit) []*PromoPlanAuditView {
	views := []*PromoPlanAuditView{}
	for _, item := range items {
		views = append(views, ToPromoPlanAuditView(item))
	}
	return views
}

func SumPromoPlanAuditView(view *PromoPlanAuditView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedEndsAt), nil
}

// PromoPlanAuditReport totals of promo plan audits by name.
type PromoPlanAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanAuditReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPromoPlanAuditReport(title string, items []*PromoPlanAudit, clockValue clock.Clock) *PromoPlanAuditReport {
	groups := collections.GroupBy(items, func(entry *PromoPlanAudit) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PromoPlanAudit) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PromoPlanAuditReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizePromoPlanAuditCode puts a promo plan audit code in its canonical PPA- form.
func NormalizePromoPlanAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PPA-") {
		return clean
	}
	return fmt.Sprintf("PPA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PromoPlanAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.18
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PromoPlanAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbePromoPlanAudit runs the default retry policy against a probe that succeeds late.
func ProbePromoPlanAudit() int {
	policy := retry.DefaultPolicy("promo-plan-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
