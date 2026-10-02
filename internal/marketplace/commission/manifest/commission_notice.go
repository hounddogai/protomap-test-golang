package manifest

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

// CommissionNoticeStatus where a commission notice is in its life cycle.
type CommissionNoticeStatus string

const (
	CommissionNoticeStatusCreated   CommissionNoticeStatus = "created"
	CommissionNoticeStatusValidated CommissionNoticeStatus = "validated"
	CommissionNoticeStatusPublished CommissionNoticeStatus = "published"
	CommissionNoticeStatusRetired   CommissionNoticeStatus = "retired"
)

// CommissionNotice is a commission notice as the commission team keeps it.
type CommissionNotice struct {
	Code       string
	Title      string
	Active     bool
	Name       string
	Attempts   int
	Attributes map[string]string
	GraceDays  int
	Amount     float64
	Status     CommissionNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionNotice) IsTerminal() bool {
	switch c.Status {
	case CommissionNoticeStatusRetired:
		return true
	}
	return false
}

func (c *CommissionNotice) CanMoveTo(next CommissionNoticeStatus) bool {
	switch c.Status {
	case CommissionNoticeStatusCreated:
		return next == CommissionNoticeStatusValidated || next == CommissionNoticeStatusRetired
	case CommissionNoticeStatusValidated:
		return next == CommissionNoticeStatusPublished
	case CommissionNoticeStatusPublished:
		switch next {
		case CommissionNoticeStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionNotice) MoveTo(next CommissionNoticeStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission notice %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionNotice) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Title)
}

func (c *CommissionNotice) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CommissionNotice) WeightedVolume() float64 {
	return math.Round(float64(c.GraceDays)*c.Amount*100) / 100
}

func (c *CommissionNotice) Copy() *CommissionNotice {
	return &CommissionNotice{
		Code:       c.Code,
		Title:      c.Title,
		Active:     c.Active,
		Name:       c.Name,
		Attempts:   c.Attempts,
		Attributes: c.Attributes,
		GraceDays:  c.GraceDays,
		Amount:     c.Amount,
		Status:     c.Status,
	}
}

func (c *CommissionNotice) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCommissionNotice starts a commission notice in status created.
func NewCommissionNotice(code string, title string) *CommissionNotice {
	return &CommissionNotice{
		Code:       code,
		Title:      title,
		Active:     false,
		Name:       "",
		Attempts:   0,
		Attributes: map[string]string{},
		GraceDays:  0,
		Amount:     0.0,
		Status:     CommissionNoticeStatusCreated,
	}
}

// CommissionNoticeRule is a rule a commission notice must pass. Check returns its problems, or none.
type CommissionNoticeRule interface {
	Check(item *CommissionNotice) []string
}

type CommissionNoticeCodePrefixRule struct {
	Prefix string
}

var _ CommissionNoticeRule = (*CommissionNoticeCodePrefixRule)(nil)

func (c *CommissionNoticeCodePrefixRule) Check(item *CommissionNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CommissionNoticeNameLengthRule struct {
	MaxLength int
}

var _ CommissionNoticeRule = (*CommissionNoticeNameLengthRule)(nil)

func (c *CommissionNoticeNameLengthRule) Check(item *CommissionNotice) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionNoticeActiveGuardRule struct {
	Limit int
}

var _ CommissionNoticeRule = (*CommissionNoticeActiveGuardRule)(nil)

func (c *CommissionNoticeActiveGuardRule) Check(item *CommissionNotice) []string {
	if item.Active && item.Attempts > c.Limit {
		return []string{fmt.Sprintf("attempts %v exceeds %v while active", item.Attempts, c.Limit)}
	}
	return []string{}
}

type CommissionNoticeRequiredTitleRule struct {
	Message string
}

var _ CommissionNoticeRule = (*CommissionNoticeRequiredTitleRule)(nil)

func (c *CommissionNoticeRequiredTitleRule) Check(item *CommissionNotice) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionNoticeAttemptsRangeRule struct {
	Min int
	Max int
}

var _ CommissionNoticeRule = (*CommissionNoticeAttemptsRangeRule)(nil)

func (c *CommissionNoticeAttemptsRangeRule) Check(item *CommissionNotice) []string {
	value := item.Attempts
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, c.Max))
	}
	return problems
}

// CommissionNoticeValidator runs every rule of a commission notice.
type CommissionNoticeValidator struct {
	Rules []CommissionNoticeRule
}

func (c *CommissionNoticeValidator) Validate(item *CommissionNotice) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CommissionNoticeValidator) RequireValid(item *CommissionNotice) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionNoticeValidator) ValidateAll(items []*CommissionNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionNoticeValidator() *CommissionNoticeValidator {
	return &CommissionNoticeValidator{
		Rules: []CommissionNoticeRule{
			&CommissionNoticeCodePrefixRule{Prefix: "Q"},
			&CommissionNoticeNameLengthRule{MaxLength: 1000},
			&CommissionNoticeActiveGuardRule{Limit: 120},
			&CommissionNoticeRequiredTitleRule{Message: "commission notice needs this field"},
			&CommissionNoticeAttemptsRangeRule{Min: 32, Max: 3600},
		},
	}
}

// CommissionNoticeStore keeps commission notices by code.
type CommissionNoticeStore interface {
	Find(code string) (*CommissionNotice, bool)
	Save(item *CommissionNotice)
	Remove(code string) bool
	List() []*CommissionNotice
}

// MemoryCommissionNoticeStore keeps records in memory, in the order they were first saved.
type MemoryCommissionNoticeStore struct {
	Items map[string]*CommissionNotice
	Order []string
}

var _ CommissionNoticeStore = (*MemoryCommissionNoticeStore)(nil)

func (m *MemoryCommissionNoticeStore) Find(code string) (*CommissionNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionNoticeStore) Save(item *CommissionNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionNoticeStore) Remove(code string) bool {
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

func (m *MemoryCommissionNoticeStore) List() []*CommissionNotice {
	out := []*CommissionNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionNoticeStore() CommissionNoticeStore {
	return &MemoryCommissionNoticeStore{Items: map[string]*CommissionNotice{}, Order: []string{}}
}

// CachedCommissionNoticeStore serves reads from a short-lived cache in front of another store.
type CachedCommissionNoticeStore struct {
	Inner  CommissionNoticeStore
	Cache  *cache.TTLCache[*CommissionNotice]
	Hits   int
	Misses int
}

var _ CommissionNoticeStore = (*CachedCommissionNoticeStore)(nil)

func (c *CachedCommissionNoticeStore) Find(code string) (*CommissionNotice, bool) {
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

func (c *CachedCommissionNoticeStore) Save(item *CommissionNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionNoticeStore) List() []*CommissionNotice {
	return c.Inner.List()
}

func NewCachedCommissionNoticeStore(inner CommissionNoticeStore, ttl int, clockValue clock.Clock) CommissionNoticeStore {
	return &CachedCommissionNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionNotice](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionNoticeQuery selects commission notices. Empty fields match all.
type CommissionNoticeQuery struct {
	Title        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (c *CommissionNoticeQuery) Matches(item *CommissionNotice) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.GraceDays < c.MinGraceDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionNoticeQuery) Apply(items []*CommissionNotice) []*CommissionNotice {
	matched := collections.Filter(items, func(candidate *CommissionNotice) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionNotices(store CommissionNoticeStore, query *CommissionNoticeQuery) []*CommissionNotice {
	return query.Apply(store.List())
}

// CommissionNoticeView how screens and exports show a commission notice.
type CommissionNoticeView struct {
	CodeText     string
	Title        string
	Active       string
	Name         string
	AttemptsText string
	GraceDays    string
	Amount       string
	StatusLabel  string
}

func ToCommissionNoticeView(item *CommissionNotice) *CommissionNoticeView {
	return &CommissionNoticeView{
		CodeText:     item.Code,
		Title:        item.Title,
		Active:       fmt.Sprintf("%v", item.Active),
		Name:         text.Truncate(item.Name, 64),
		AttemptsText: strconv.Itoa(item.Attempts),
		GraceDays:    strconv.Itoa(item.GraceDays),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionNoticeViews(items []*CommissionNotice) []*CommissionNoticeView {
	views := []*CommissionNoticeView{}
	for _, item := range items {
		views = append(views, ToCommissionNoticeView(item))
	}
	return views
}

func SumCommissionNoticeView(view *CommissionNoticeView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedGraceDays) + parsedAmount, nil
}

// CommissionNoticeReport totals of commission notices by title.
type CommissionNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CommissionNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CommissionNoticeReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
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

func BuildCommissionNoticeReport(title string, items []*CommissionNotice, clockValue clock.Clock) *CommissionNoticeReport {
	groups := collections.GroupBy(items, func(entry *CommissionNotice) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CommissionNotice) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &CommissionNoticeReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CommissionNoticeManager moves commission notices through their life cycle and keeps a journal of what it
// did.
type CommissionNoticeManager struct {
	Store     CommissionNoticeStore
	Validator *CommissionNoticeValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CommissionNoticeManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CommissionNoticeManager) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission notice %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CommissionNoticeStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *CommissionNoticeManager) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission notice %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CommissionNoticeStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *CommissionNoticeManager) Scan(cutoff int) int {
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

func NewCommissionNoticeManager(store CommissionNoticeStore, clockValue clock.Clock) *CommissionNoticeManager {
	return &CommissionNoticeManager{
		Store:     store,
		Validator: DefaultCommissionNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CommissionNoticeWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.12
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func CommissionNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeCommissionNoticeCode puts a commission notice code in its canonical CN- form.
func NormalizeCommissionNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CN-") {
		return clean
	}
	return fmt.Sprintf("CN-%v", strings.ReplaceAll(clean, " ", "-"))
}
