package adjustment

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

// PendingChurnScheduleStatus where a pending churn schedule is in its life cycle.
type PendingChurnScheduleStatus string

const (
	PendingChurnScheduleStatusPlanned    PendingChurnScheduleStatus = "planned"
	PendingChurnScheduleStatusScheduled  PendingChurnScheduleStatus = "scheduled"
	PendingChurnScheduleStatusInProgress PendingChurnScheduleStatus = "in_progress"
	PendingChurnScheduleStatusCompleted  PendingChurnScheduleStatus = "completed"
	PendingChurnScheduleStatusCancelled  PendingChurnScheduleStatus = "cancelled"
)

// PendingChurnSchedule is a pending churn schedule. Its code is unique within a tenant.
type PendingChurnSchedule struct {
	Code       string
	Name       string
	TaxCode    string
	Brand      string
	Category   string
	EndsAt     int
	BasketSize int
	Pinned     bool
	Archived   bool
	Aisle      string
	Phone      string
	Status     PendingChurnScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingChurnSchedule) IsTerminal() bool {
	switch p.Status {
	case PendingChurnScheduleStatusCancelled:
		return true
	}
	return false
}

func (p *PendingChurnSchedule) CanMoveTo(next PendingChurnScheduleStatus) bool {
	switch p.Status {
	case PendingChurnScheduleStatusPlanned:
		return next == PendingChurnScheduleStatusInProgress || next == PendingChurnScheduleStatusCompleted
	case PendingChurnScheduleStatusScheduled:
		switch next {
		case PendingChurnScheduleStatusCancelled:
			return true
		}
		return false
	case PendingChurnScheduleStatusInProgress:
		switch next {
		case PendingChurnScheduleStatusCompleted, PendingChurnScheduleStatusCancelled:
			return true
		}
		return false
	case PendingChurnScheduleStatusCompleted:
		return next == PendingChurnScheduleStatusCancelled
	}
	return false
}

func (p *PendingChurnSchedule) MoveTo(next PendingChurnScheduleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending churn schedule %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PendingChurnSchedule) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Name)
}

func (p *PendingChurnSchedule) ProjectedTotal() float64 {
	return math.Round((float64(p.EndsAt)+float64(p.BasketSize))*100) / 100
}

func (p *PendingChurnSchedule) Copy() *PendingChurnSchedule {
	return &PendingChurnSchedule{
		Code:       p.Code,
		Name:       p.Name,
		TaxCode:    p.TaxCode,
		Brand:      p.Brand,
		Category:   p.Category,
		EndsAt:     p.EndsAt,
		BasketSize: p.BasketSize,
		Pinned:     p.Pinned,
		Archived:   p.Archived,
		Aisle:      p.Aisle,
		Phone:      p.Phone,
		Status:     p.Status,
	}
}

func (p *PendingChurnSchedule) GroupKey() string {
	return text.Normalize(p.Category)
}

// NewPendingChurnSchedule starts a pending churn schedule in status planned.
func NewPendingChurnSchedule(code string, name string) *PendingChurnSchedule {
	return &PendingChurnSchedule{
		Code:       code,
		Name:       name,
		TaxCode:    "",
		Brand:      "",
		Category:   "",
		EndsAt:     0,
		BasketSize: 0,
		Pinned:     false,
		Archived:   false,
		Aisle:      "",
		Phone:      "",
		Status:     PendingChurnScheduleStatusPlanned,
	}
}

// PendingChurnScheduleRule is a rule a pending churn schedule must pass. Check returns its problems, or none.
type PendingChurnScheduleRule interface {
	Check(item *PendingChurnSchedule) []string
}

type PendingChurnScheduleCodePrefixRule struct {
	Prefix string
}

var _ PendingChurnScheduleRule = (*PendingChurnScheduleCodePrefixRule)(nil)

func (p *PendingChurnScheduleCodePrefixRule) Check(item *PendingChurnSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PendingChurnScheduleRequiredCodeRule struct {
	Message string
}

var _ PendingChurnScheduleRule = (*PendingChurnScheduleRequiredCodeRule)(nil)

func (p *PendingChurnScheduleRequiredCodeRule) Check(item *PendingChurnSchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingChurnScheduleTaxCodeLengthRule struct {
	MaxLength int
}

var _ PendingChurnScheduleRule = (*PendingChurnScheduleTaxCodeLengthRule)(nil)

func (p *PendingChurnScheduleTaxCodeLengthRule) Check(item *PendingChurnSchedule) []string {
	size := len(item.TaxCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingChurnScheduleRequiredTaxCodeRule struct {
	Message string
}

var _ PendingChurnScheduleRule = (*PendingChurnScheduleRequiredTaxCodeRule)(nil)

func (p *PendingChurnScheduleRequiredTaxCodeRule) Check(item *PendingChurnSchedule) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingChurnScheduleCodeLengthRule struct {
	MaxLength int
}

var _ PendingChurnScheduleRule = (*PendingChurnScheduleCodeLengthRule)(nil)

func (p *PendingChurnScheduleCodeLengthRule) Check(item *PendingChurnSchedule) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PendingChurnScheduleValidator runs every rule of a pending churn schedule.
type PendingChurnScheduleValidator struct {
	Rules []PendingChurnScheduleRule
}

func (p *PendingChurnScheduleValidator) Validate(item *PendingChurnSchedule) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingChurnScheduleValidator) RequireValid(item *PendingChurnSchedule) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingChurnScheduleValidator) ValidateAll(items []*PendingChurnSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingChurnScheduleValidator() *PendingChurnScheduleValidator {
	return &PendingChurnScheduleValidator{
		Rules: []PendingChurnScheduleRule{
			&PendingChurnScheduleCodePrefixRule{Prefix: "ACM"},
			&PendingChurnScheduleRequiredCodeRule{Message: "pending churn schedule needs an entry"},
			&PendingChurnScheduleTaxCodeLengthRule{MaxLength: 120},
			&PendingChurnScheduleRequiredTaxCodeRule{Message: "pending churn schedule needs this field"},
			&PendingChurnScheduleCodeLengthRule{MaxLength: 16},
		},
	}
}

// PendingChurnScheduleStore keeps pending churn schedules by code.
type PendingChurnScheduleStore interface {
	Find(code string) (*PendingChurnSchedule, bool)
	Save(item *PendingChurnSchedule)
	Remove(code string) bool
	List() []*PendingChurnSchedule
}

// MemoryPendingChurnScheduleStore keeps records in memory, in the order they were first saved.
type MemoryPendingChurnScheduleStore struct {
	Items map[string]*PendingChurnSchedule
	Order []string
}

var _ PendingChurnScheduleStore = (*MemoryPendingChurnScheduleStore)(nil)

func (m *MemoryPendingChurnScheduleStore) Find(code string) (*PendingChurnSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingChurnScheduleStore) Save(item *PendingChurnSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingChurnScheduleStore) Remove(code string) bool {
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

func (m *MemoryPendingChurnScheduleStore) List() []*PendingChurnSchedule {
	out := []*PendingChurnSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingChurnScheduleStore() PendingChurnScheduleStore {
	return &MemoryPendingChurnScheduleStore{Items: map[string]*PendingChurnSchedule{}, Order: []string{}}
}

// CachedPendingChurnScheduleStore serves reads from a short-lived cache in front of another store.
type CachedPendingChurnScheduleStore struct {
	Inner  PendingChurnScheduleStore
	Cache  *cache.TTLCache[*PendingChurnSchedule]
	Hits   int
	Misses int
}

var _ PendingChurnScheduleStore = (*CachedPendingChurnScheduleStore)(nil)

func (c *CachedPendingChurnScheduleStore) Find(code string) (*PendingChurnSchedule, bool) {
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

func (c *CachedPendingChurnScheduleStore) Save(item *PendingChurnSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingChurnScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingChurnScheduleStore) List() []*PendingChurnSchedule {
	return c.Inner.List()
}

func NewCachedPendingChurnScheduleStore(inner PendingChurnScheduleStore, ttl int, clockValue clock.Clock) PendingChurnScheduleStore {
	return &CachedPendingChurnScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingChurnSchedule](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingChurnScheduleQuery selects pending churn schedules. Empty fields match all.
type PendingChurnScheduleQuery struct {
	Category  string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (p *PendingChurnScheduleQuery) Matches(item *PendingChurnSchedule) bool {
	if p.Category != "" && text.Normalize(item.Category) != text.Normalize(p.Category) {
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

func (p *PendingChurnScheduleQuery) Apply(items []*PendingChurnSchedule) []*PendingChurnSchedule {
	matched := collections.Filter(items, func(candidate *PendingChurnSchedule) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingChurnSchedules(store PendingChurnScheduleStore, query *PendingChurnScheduleQuery) []*PendingChurnSchedule {
	return query.Apply(store.List())
}

// PendingChurnScheduleView how screens and exports show a pending churn schedule.
type PendingChurnScheduleView struct {
	Code         string
	NameText     string
	TaxCodeText  string
	Brand        string
	CategoryText string
	EndsAt       string
	BasketSize   string
	Pinned       string
	Archived     string
	Aisle        string
	Phone        string
	StatusLabel  string
}

func ToPendingChurnScheduleView(item *PendingChurnSchedule) *PendingChurnScheduleView {
	return &PendingChurnScheduleView{
		Code:         item.Code,
		NameText:     item.Name,
		TaxCodeText:  item.TaxCode,
		Brand:        item.Brand,
		CategoryText: item.Category,
		EndsAt:       strconv.Itoa(item.EndsAt),
		BasketSize:   strconv.Itoa(item.BasketSize),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		Archived:     fmt.Sprintf("%v", item.Archived),
		Aisle:        text.Truncate(item.Aisle, 80),
		Phone:        text.Truncate(item.Phone, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPendingChurnScheduleViews(items []*PendingChurnSchedule) []*PendingChurnScheduleView {
	views := []*PendingChurnScheduleView{}
	for _, item := range items {
		views = append(views, ToPendingChurnScheduleView(item))
	}
	return views
}

func SumPendingChurnScheduleView(view *PendingChurnScheduleView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedEndsAt) + float64(parsedBasketSize), nil
}

// PendingChurnScheduleReport totals of pending churn schedules by category.
type PendingChurnScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingChurnScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingChurnScheduleReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"category", "count", "total", "share"})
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

func BuildPendingChurnScheduleReport(title string, items []*PendingChurnSchedule, clockValue clock.Clock) *PendingChurnScheduleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &PendingChurnScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergePendingChurnScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizePendingChurnScheduleCode puts a pending churn schedule code in its canonical PCS- form.
func NormalizePendingChurnScheduleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PCS-") {
		return clean
	}
	return fmt.Sprintf("PCS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PendingChurnScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
