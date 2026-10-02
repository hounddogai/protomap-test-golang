package tier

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

// PlanogramAuditStatus where a planogram audit is in its life cycle.
type PlanogramAuditStatus string

const (
	PlanogramAuditStatusNew     PlanogramAuditStatus = "new"
	PlanogramAuditStatusQueued  PlanogramAuditStatus = "queued"
	PlanogramAuditStatusRunning PlanogramAuditStatus = "running"
	PlanogramAuditStatusDone    PlanogramAuditStatus = "done"
	PlanogramAuditStatusFailed  PlanogramAuditStatus = "failed"
)

// PlanogramAudit is a planogram audit as the planogram team keeps it.
type PlanogramAudit struct {
	Code      string
	Name      string
	Summary   string
	GraceDays int
	Timezone  string
	Currency  string
	Status    PlanogramAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramAudit) IsTerminal() bool {
	switch p.Status {
	case PlanogramAuditStatusFailed:
		return true
	}
	return false
}

func (p *PlanogramAudit) CanMoveTo(next PlanogramAuditStatus) bool {
	switch p.Status {
	case PlanogramAuditStatusNew:
		switch next {
		case PlanogramAuditStatusRunning:
			return true
		}
		return false
	case PlanogramAuditStatusQueued:
		switch next {
		case PlanogramAuditStatusRunning:
			return true
		}
		return false
	case PlanogramAuditStatusRunning:
		return next == PlanogramAuditStatusDone || next == PlanogramAuditStatusFailed
	case PlanogramAuditStatusDone:
		switch next {
		case PlanogramAuditStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PlanogramAudit) MoveTo(next PlanogramAuditStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram audit %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramAudit) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Name)
}

func (p *PlanogramAudit) MeasuredValue() float64 {
	return float64(p.GraceDays)
}

func (p *PlanogramAudit) Copy() *PlanogramAudit {
	return &PlanogramAudit{
		Code:      p.Code,
		Name:      p.Name,
		Summary:   p.Summary,
		GraceDays: p.GraceDays,
		Timezone:  p.Timezone,
		Currency:  p.Currency,
		Status:    p.Status,
	}
}

func (p *PlanogramAudit) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPlanogramAudit starts a planogram audit in status new.
func NewPlanogramAudit(code string, name string) *PlanogramAudit {
	return &PlanogramAudit{
		Code:      code,
		Name:      name,
		Summary:   "",
		GraceDays: 0,
		Timezone:  "",
		Currency:  "",
		Status:    PlanogramAuditStatusNew,
	}
}

// PlanogramAuditRule is a rule a planogram audit must pass. Check returns its problems, or none.
type PlanogramAuditRule interface {
	Check(item *PlanogramAudit) []string
}

type PlanogramAuditTimezoneLengthRule struct {
	MaxLength int
}

var _ PlanogramAuditRule = (*PlanogramAuditTimezoneLengthRule)(nil)

func (p *PlanogramAuditTimezoneLengthRule) Check(item *PlanogramAudit) []string {
	size := len(item.Timezone)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramAuditNameLengthRule struct {
	MaxLength int
}

var _ PlanogramAuditRule = (*PlanogramAuditNameLengthRule)(nil)

func (p *PlanogramAuditNameLengthRule) Check(item *PlanogramAudit) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramAuditSummaryLengthRule struct {
	MaxLength int
}

var _ PlanogramAuditRule = (*PlanogramAuditSummaryLengthRule)(nil)

func (p *PlanogramAuditSummaryLengthRule) Check(item *PlanogramAudit) []string {
	size := len(item.Summary)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramAuditRequiredCodeRule struct {
	Message string
}

var _ PlanogramAuditRule = (*PlanogramAuditRequiredCodeRule)(nil)

func (p *PlanogramAuditRequiredCodeRule) Check(item *PlanogramAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramAuditRequiredTimezoneRule struct {
	Message string
}

var _ PlanogramAuditRule = (*PlanogramAuditRequiredTimezoneRule)(nil)

func (p *PlanogramAuditRequiredTimezoneRule) Check(item *PlanogramAudit) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramAuditRequiredNameRule struct {
	Message string
}

var _ PlanogramAuditRule = (*PlanogramAuditRequiredNameRule)(nil)

func (p *PlanogramAuditRequiredNameRule) Check(item *PlanogramAudit) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PlanogramAuditValidator runs every rule of a planogram audit.
type PlanogramAuditValidator struct {
	Rules []PlanogramAuditRule
}

func (p *PlanogramAuditValidator) Validate(item *PlanogramAudit) []string {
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

func (p *PlanogramAuditValidator) RequireValid(item *PlanogramAudit) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramAuditValidator) ValidateAll(items []*PlanogramAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramAuditValidator() *PlanogramAuditValidator {
	return &PlanogramAuditValidator{
		Rules: []PlanogramAuditRule{
			&PlanogramAuditTimezoneLengthRule{MaxLength: 255},
			&PlanogramAuditNameLengthRule{MaxLength: 86400},
			&PlanogramAuditSummaryLengthRule{MaxLength: 64},
			&PlanogramAuditRequiredCodeRule{Message: "planogram audit needs a value"},
			&PlanogramAuditRequiredTimezoneRule{Message: "planogram audit needs this field"},
			&PlanogramAuditRequiredNameRule{Message: "planogram audit needs a value"},
		},
	}
}

// PlanogramAuditStore keeps planogram audits by code.
type PlanogramAuditStore interface {
	Find(code string) (*PlanogramAudit, bool)
	Save(item *PlanogramAudit)
	Remove(code string) bool
	List() []*PlanogramAudit
}

// MemoryPlanogramAuditStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramAuditStore struct {
	Items map[string]*PlanogramAudit
	Order []string
}

var _ PlanogramAuditStore = (*MemoryPlanogramAuditStore)(nil)

func (m *MemoryPlanogramAuditStore) Find(code string) (*PlanogramAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramAuditStore) Save(item *PlanogramAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramAuditStore) Remove(code string) bool {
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

func (m *MemoryPlanogramAuditStore) List() []*PlanogramAudit {
	out := []*PlanogramAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramAuditStore() PlanogramAuditStore {
	return &MemoryPlanogramAuditStore{Items: map[string]*PlanogramAudit{}, Order: []string{}}
}

// CachedPlanogramAuditStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramAuditStore struct {
	Inner  PlanogramAuditStore
	Cache  *cache.TTLCache[*PlanogramAudit]
	Hits   int
	Misses int
}

var _ PlanogramAuditStore = (*CachedPlanogramAuditStore)(nil)

func (c *CachedPlanogramAuditStore) Find(code string) (*PlanogramAudit, bool) {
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

func (c *CachedPlanogramAuditStore) Save(item *PlanogramAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramAuditStore) List() []*PlanogramAudit {
	return c.Inner.List()
}

func NewCachedPlanogramAuditStore(inner PlanogramAuditStore, ttl int, clockValue clock.Clock) PlanogramAuditStore {
	return &CachedPlanogramAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramAudit](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramAuditQuery selects planogram audits. Empty fields match all.
type PlanogramAuditQuery struct {
	Name         string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (p *PlanogramAuditQuery) Matches(item *PlanogramAudit) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.GraceDays < p.MinGraceDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramAuditQuery) Apply(items []*PlanogramAudit) []*PlanogramAudit {
	matched := collections.Filter(items, func(candidate *PlanogramAudit) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramAudits(store PlanogramAuditStore, query *PlanogramAuditQuery) []*PlanogramAudit {
	return query.Apply(store.List())
}

// PlanogramAuditView how screens and exports show a planogram audit.
type PlanogramAuditView struct {
	Code        string
	Name        string
	Summary     string
	GraceDays   string
	Timezone    string
	Currency    string
	StatusLabel string
}

func ToPlanogramAuditView(item *PlanogramAudit) *PlanogramAuditView {
	return &PlanogramAuditView{
		Code:        item.Code,
		Name:        item.Name,
		Summary:     text.Truncate(item.Summary, 80),
		GraceDays:   strconv.Itoa(item.GraceDays),
		Timezone:    item.Timezone,
		Currency:    item.Currency,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramAuditViews(items []*PlanogramAudit) []*PlanogramAuditView {
	views := []*PlanogramAuditView{}
	for _, item := range items {
		views = append(views, ToPlanogramAuditView(item))
	}
	return views
}

func SumPlanogramAuditView(view *PlanogramAuditView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedGraceDays), nil
}

// PlanogramAuditReport totals of planogram audits by name.
type PlanogramAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PlanogramAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PlanogramAuditReport) Render() string {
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

func BuildPlanogramAuditReport(title string, items []*PlanogramAudit, clockValue clock.Clock) *PlanogramAuditReport {
	groups := collections.GroupBy(items, func(entry *PlanogramAudit) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PlanogramAudit) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PlanogramAuditReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizePlanogramAuditCode puts a planogram audit code in its canonical PA- form.
func NormalizePlanogramAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PA-") {
		return clean
	}
	return fmt.Sprintf("PA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergePlanogramAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
