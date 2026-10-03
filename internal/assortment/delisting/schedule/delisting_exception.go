package schedule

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

// DelistingExceptionStatus where a delisting exception is in its life cycle.
type DelistingExceptionStatus string

const (
	DelistingExceptionStatusProposed  DelistingExceptionStatus = "proposed"
	DelistingExceptionStatusApproved  DelistingExceptionStatus = "approved"
	DelistingExceptionStatusRejected  DelistingExceptionStatus = "rejected"
	DelistingExceptionStatusWithdrawn DelistingExceptionStatus = "withdrawn"
)

// DelistingException is the record of a delisting exception and its current status.
type DelistingException struct {
	Code      string
	Label     string
	Priority  int
	Threshold float64
	Discount  float64
	Status    DelistingExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingException) IsTerminal() bool {
	switch d.Status {
	case DelistingExceptionStatusWithdrawn:
		return true
	}
	return false
}

func (d *DelistingException) CanMoveTo(next DelistingExceptionStatus) bool {
	switch d.Status {
	case DelistingExceptionStatusProposed:
		return next == DelistingExceptionStatusApproved || next == DelistingExceptionStatusWithdrawn
	case DelistingExceptionStatusApproved:
		switch next {
		case DelistingExceptionStatusRejected, DelistingExceptionStatusWithdrawn:
			return true
		}
		return false
	case DelistingExceptionStatusRejected:
		return next == DelistingExceptionStatusWithdrawn
	}
	return false
}

func (d *DelistingException) MoveTo(next DelistingExceptionStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting exception %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingException) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "delisting exception", d.Code)
}

func (d *DelistingException) NetTotal() float64 {
	return math.Round(d.Discount*d.Threshold*100) / 100
}

func (d *DelistingException) Copy() *DelistingException {
	return &DelistingException{
		Code:      d.Code,
		Label:     d.Label,
		Priority:  d.Priority,
		Threshold: d.Threshold,
		Discount:  d.Discount,
		Status:    d.Status,
	}
}

func (d *DelistingException) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDelistingException starts a delisting exception in status proposed.
func NewDelistingException(code string, label string) *DelistingException {
	return &DelistingException{
		Code:      code,
		Label:     label,
		Priority:  0,
		Threshold: 0.0,
		Discount:  0.0,
		Status:    DelistingExceptionStatusProposed,
	}
}

// DelistingExceptionRule is a rule a delisting exception must pass. Check returns its problems, or none.
type DelistingExceptionRule interface {
	Check(item *DelistingException) []string
}

type DelistingExceptionRequiredCodeRule struct {
	Message string
}

var _ DelistingExceptionRule = (*DelistingExceptionRequiredCodeRule)(nil)

func (d *DelistingExceptionRequiredCodeRule) Check(item *DelistingException) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingExceptionThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ DelistingExceptionRule = (*DelistingExceptionThresholdRangeRule)(nil)

func (d *DelistingExceptionThresholdRangeRule) Check(item *DelistingException) []string {
	value := item.Threshold
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DelistingExceptionPriorityRangeRule struct {
	Min int
	Max int
}

var _ DelistingExceptionRule = (*DelistingExceptionPriorityRangeRule)(nil)

func (d *DelistingExceptionPriorityRangeRule) Check(item *DelistingException) []string {
	value := item.Priority
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, d.Max))
	}
	return problems
}

// DelistingExceptionValidator runs every rule of a delisting exception.
type DelistingExceptionValidator struct {
	Rules []DelistingExceptionRule
}

func (d *DelistingExceptionValidator) Validate(item *DelistingException) []string {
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

func (d *DelistingExceptionValidator) RequireValid(item *DelistingException) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingExceptionValidator) ValidateAll(items []*DelistingException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingExceptionValidator() *DelistingExceptionValidator {
	return &DelistingExceptionValidator{
		Rules: []DelistingExceptionRule{
			&DelistingExceptionRequiredCodeRule{Message: "delisting exception needs a value"},
			&DelistingExceptionThresholdRangeRule{Min: 4.5, Max: 3463.6},
			&DelistingExceptionPriorityRangeRule{Min: 32, Max: 86400},
		},
	}
}

// DelistingExceptionStore keeps delisting exceptions by code.
type DelistingExceptionStore interface {
	Find(code string) (*DelistingException, bool)
	Save(item *DelistingException)
	Remove(code string) bool
	List() []*DelistingException
}

// MemoryDelistingExceptionStore keeps records in memory, in the order they were first saved.
type MemoryDelistingExceptionStore struct {
	Items map[string]*DelistingException
	Order []string
}

var _ DelistingExceptionStore = (*MemoryDelistingExceptionStore)(nil)

func (m *MemoryDelistingExceptionStore) Find(code string) (*DelistingException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingExceptionStore) Save(item *DelistingException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingExceptionStore) Remove(code string) bool {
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

func (m *MemoryDelistingExceptionStore) List() []*DelistingException {
	out := []*DelistingException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingExceptionStore() DelistingExceptionStore {
	return &MemoryDelistingExceptionStore{Items: map[string]*DelistingException{}, Order: []string{}}
}

// CachedDelistingExceptionStore serves reads from a short-lived cache in front of another store.
type CachedDelistingExceptionStore struct {
	Inner  DelistingExceptionStore
	Cache  *cache.TTLCache[*DelistingException]
	Hits   int
	Misses int
}

var _ DelistingExceptionStore = (*CachedDelistingExceptionStore)(nil)

func (c *CachedDelistingExceptionStore) Find(code string) (*DelistingException, bool) {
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

func (c *CachedDelistingExceptionStore) Save(item *DelistingException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingExceptionStore) List() []*DelistingException {
	return c.Inner.List()
}

func NewCachedDelistingExceptionStore(inner DelistingExceptionStore, ttl int, clockValue clock.Clock) DelistingExceptionStore {
	return &CachedDelistingExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingException](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingExceptionQuery selects delisting exceptions. Empty fields match all.
type DelistingExceptionQuery struct {
	Label       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (d *DelistingExceptionQuery) Matches(item *DelistingException) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.Discount < d.MinDiscount {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingExceptionQuery) Apply(items []*DelistingException) []*DelistingException {
	matched := collections.Filter(items, func(candidate *DelistingException) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingExceptions(store DelistingExceptionStore, query *DelistingExceptionQuery) []*DelistingException {
	return query.Apply(store.List())
}

// DelistingExceptionView how screens and exports show a delisting exception.
type DelistingExceptionView struct {
	Code         string
	LabelText    string
	Priority     string
	Threshold    string
	DiscountText string
	StatusLabel  string
}

func ToDelistingExceptionView(item *DelistingException) *DelistingExceptionView {
	return &DelistingExceptionView{
		Code:         item.Code,
		LabelText:    text.Truncate(item.Label, 40),
		Priority:     strconv.Itoa(item.Priority),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingExceptionViews(items []*DelistingException) []*DelistingExceptionView {
	views := []*DelistingExceptionView{}
	for _, item := range items {
		views = append(views, ToDelistingExceptionView(item))
	}
	return views
}

func SumDelistingExceptionView(view *DelistingExceptionView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedPriority) + parsedThreshold + parsedDiscount, nil
}

// DelistingExceptionReport totals of delisting exceptions by label.
type DelistingExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingExceptionReport) Render() string {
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

func BuildDelistingExceptionReport(title string, items []*DelistingException, clockValue clock.Clock) *DelistingExceptionReport {
	groups := collections.GroupBy(items, func(entry *DelistingException) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DelistingException) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &DelistingExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeDelistingExceptionCode puts a delisting exception code in its canonical DE- form.
func NormalizeDelistingExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DE-") {
		return clean
	}
	return fmt.Sprintf("DE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// DelistingExceptionBudgetFit counts how many amounts fit in a budget of 33894.0, in order.
func DelistingExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 33894.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DelistingExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func DelistingExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
