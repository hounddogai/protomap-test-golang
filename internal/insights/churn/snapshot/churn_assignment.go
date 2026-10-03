package snapshot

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

// ChurnAssignmentStatus where a churn assignment is in its life cycle.
type ChurnAssignmentStatus string

const (
	ChurnAssignmentStatusRequested ChurnAssignmentStatus = "requested"
	ChurnAssignmentStatusGranted   ChurnAssignmentStatus = "granted"
	ChurnAssignmentStatusRevoked   ChurnAssignmentStatus = "revoked"
	ChurnAssignmentStatusExpired   ChurnAssignmentStatus = "expired"
)

// ChurnAssignment is a churn assignment as the churn team keeps it.
type ChurnAssignment struct {
	Code      string
	Title     string
	CreatedAt int
	Ceiling   float64
	PromoCode string
	Notes     string
	Status    ChurnAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnAssignment) IsTerminal() bool {
	switch c.Status {
	case ChurnAssignmentStatusExpired:
		return true
	}
	return false
}

func (c *ChurnAssignment) CanMoveTo(next ChurnAssignmentStatus) bool {
	switch c.Status {
	case ChurnAssignmentStatusRequested:
		return next == ChurnAssignmentStatusGranted || next == ChurnAssignmentStatusRevoked
	case ChurnAssignmentStatusGranted:
		switch next {
		case ChurnAssignmentStatusRevoked:
			return true
		}
		return false
	case ChurnAssignmentStatusRevoked:
		return next == ChurnAssignmentStatusExpired
	}
	return false
}

func (c *ChurnAssignment) MoveTo(next ChurnAssignmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn assignment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *ChurnAssignment) Label() string {
	return fmt.Sprintf("%v %v", "churn assignment", c.Code)
}

func (c *ChurnAssignment) EffectiveValue() float64 {
	return math.Round((c.Ceiling+float64(c.CreatedAt))*100) / 100
}

func (c *ChurnAssignment) Copy() *ChurnAssignment {
	return &ChurnAssignment{
		Code:      c.Code,
		Title:     c.Title,
		CreatedAt: c.CreatedAt,
		Ceiling:   c.Ceiling,
		PromoCode: c.PromoCode,
		Notes:     c.Notes,
		Status:    c.Status,
	}
}

func (c *ChurnAssignment) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewChurnAssignment starts a churn assignment in status requested.
func NewChurnAssignment(code string, title string) *ChurnAssignment {
	return &ChurnAssignment{
		Code:      code,
		Title:     title,
		CreatedAt: 0,
		Ceiling:   0.0,
		PromoCode: "",
		Notes:     "",
		Status:    ChurnAssignmentStatusRequested,
	}
}

// ChurnAssignmentRule is a rule a churn assignment must pass. Check returns its problems, or none.
type ChurnAssignmentRule interface {
	Check(item *ChurnAssignment) []string
}

type ChurnAssignmentRequiredNotesRule struct {
	Message string
}

var _ ChurnAssignmentRule = (*ChurnAssignmentRequiredNotesRule)(nil)

func (c *ChurnAssignmentRequiredNotesRule) Check(item *ChurnAssignment) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnAssignmentRequiredPromoCodeRule struct {
	Message string
}

var _ ChurnAssignmentRule = (*ChurnAssignmentRequiredPromoCodeRule)(nil)

func (c *ChurnAssignmentRequiredPromoCodeRule) Check(item *ChurnAssignment) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnAssignmentAllowedCodeRule struct {
	Allowed []string
}

var _ ChurnAssignmentRule = (*ChurnAssignmentAllowedCodeRule)(nil)

func (c *ChurnAssignmentAllowedCodeRule) Check(item *ChurnAssignment) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is duplicated", item.Code)}
	}
	return []string{}
}

type ChurnAssignmentTitleLengthRule struct {
	MaxLength int
}

var _ ChurnAssignmentRule = (*ChurnAssignmentTitleLengthRule)(nil)

func (c *ChurnAssignmentTitleLengthRule) Check(item *ChurnAssignment) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ChurnAssignmentValidator runs every rule of a churn assignment.
type ChurnAssignmentValidator struct {
	Rules []ChurnAssignmentRule
}

func (c *ChurnAssignmentValidator) Validate(item *ChurnAssignment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChurnAssignmentValidator) RequireValid(item *ChurnAssignment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnAssignmentValidator) ValidateAll(items []*ChurnAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnAssignmentValidator() *ChurnAssignmentValidator {
	return &ChurnAssignmentValidator{
		Rules: []ChurnAssignmentRule{
			&ChurnAssignmentRequiredNotesRule{Message: "churn assignment needs an entry"},
			&ChurnAssignmentRequiredPromoCodeRule{Message: "churn assignment needs an entry"},
			&ChurnAssignmentAllowedCodeRule{Allowed: []string{"weighted", "adaptive", "tiered"}},
			&ChurnAssignmentTitleLengthRule{MaxLength: 3600},
		},
	}
}

// ChurnAssignmentStore keeps churn assignments by code.
type ChurnAssignmentStore interface {
	Find(code string) (*ChurnAssignment, bool)
	Save(item *ChurnAssignment)
	Remove(code string) bool
	List() []*ChurnAssignment
}

// MemoryChurnAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryChurnAssignmentStore struct {
	Items map[string]*ChurnAssignment
	Order []string
}

var _ ChurnAssignmentStore = (*MemoryChurnAssignmentStore)(nil)

func (m *MemoryChurnAssignmentStore) Find(code string) (*ChurnAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnAssignmentStore) Save(item *ChurnAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnAssignmentStore) Remove(code string) bool {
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

func (m *MemoryChurnAssignmentStore) List() []*ChurnAssignment {
	out := []*ChurnAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnAssignmentStore() ChurnAssignmentStore {
	return &MemoryChurnAssignmentStore{Items: map[string]*ChurnAssignment{}, Order: []string{}}
}

// CachedChurnAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedChurnAssignmentStore struct {
	Inner  ChurnAssignmentStore
	Cache  *cache.TTLCache[*ChurnAssignment]
	Hits   int
	Misses int
}

var _ ChurnAssignmentStore = (*CachedChurnAssignmentStore)(nil)

func (c *CachedChurnAssignmentStore) Find(code string) (*ChurnAssignment, bool) {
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

func (c *CachedChurnAssignmentStore) Save(item *ChurnAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnAssignmentStore) List() []*ChurnAssignment {
	return c.Inner.List()
}

func NewCachedChurnAssignmentStore(inner ChurnAssignmentStore, ttl int, clockValue clock.Clock) ChurnAssignmentStore {
	return &CachedChurnAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnAssignment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnAssignmentQuery selects churn assignments. Empty fields match all.
type ChurnAssignmentQuery struct {
	Title        string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (c *ChurnAssignmentQuery) Matches(item *ChurnAssignment) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.CreatedAt < c.MinCreatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnAssignmentQuery) Apply(items []*ChurnAssignment) []*ChurnAssignment {
	matched := collections.Filter(items, func(candidate *ChurnAssignment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnAssignments(store ChurnAssignmentStore, query *ChurnAssignmentQuery) []*ChurnAssignment {
	return query.Apply(store.List())
}

// ChurnAssignmentView how screens and exports show a churn assignment.
type ChurnAssignmentView struct {
	CodeText      string
	Title         string
	CreatedAtText string
	CeilingText   string
	PromoCode     string
	Notes         string
	StatusLabel   string
}

func ToChurnAssignmentView(item *ChurnAssignment) *ChurnAssignmentView {
	return &ChurnAssignmentView{
		CodeText:      item.Code,
		Title:         item.Title,
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		CeilingText:   strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		PromoCode:     item.PromoCode,
		Notes:         text.Truncate(item.Notes, 120),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToChurnAssignmentViews(items []*ChurnAssignment) []*ChurnAssignmentView {
	views := []*ChurnAssignmentView{}
	for _, item := range items {
		views = append(views, ToChurnAssignmentView(item))
	}
	return views
}

func SumChurnAssignmentView(view *ChurnAssignmentView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return float64(parsedCreatedAt) + parsedCeiling, nil
}

// ChurnAssignmentReport totals of churn assignments by title.
type ChurnAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChurnAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChurnAssignmentReport) Render() string {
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

func BuildChurnAssignmentReport(title string, items []*ChurnAssignment, clockValue clock.Clock) *ChurnAssignmentReport {
	groups := collections.GroupBy(items, func(entry *ChurnAssignment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ChurnAssignment) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ChurnAssignmentReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ChurnAssignmentService moves churn assignments through their life cycle and keeps a journal of what it did.
type ChurnAssignmentService struct {
	Store     ChurnAssignmentStore
	Validator *ChurnAssignmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ChurnAssignmentService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChurnAssignmentService) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn assignment %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChurnAssignmentStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *ChurnAssignmentService) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn assignment %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChurnAssignmentStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *ChurnAssignmentService) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewChurnAssignmentService(store ChurnAssignmentStore, clockValue clock.Clock) *ChurnAssignmentService {
	return &ChurnAssignmentService{
		Store:     store,
		Validator: DefaultChurnAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeChurnAssignmentCode puts a churn assignment code in its canonical CA- form.
func NormalizeChurnAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CA-") {
		return clean
	}
	return fmt.Sprintf("CA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ChurnAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func ChurnAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.47
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ChurnAssignmentBudgetFit counts how many amounts fit in a budget of 527.0, in order.
func ChurnAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 527.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
