package ledger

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

// ScorecardBaselineStatus where a scorecard baseline is in its life cycle.
type ScorecardBaselineStatus string

const (
	ScorecardBaselineStatusNew     ScorecardBaselineStatus = "new"
	ScorecardBaselineStatusQueued  ScorecardBaselineStatus = "queued"
	ScorecardBaselineStatusRunning ScorecardBaselineStatus = "running"
	ScorecardBaselineStatusDone    ScorecardBaselineStatus = "done"
	ScorecardBaselineStatusFailed  ScorecardBaselineStatus = "failed"
)

// ScorecardBaseline is one scorecard baseline, with what the planners need to act on it.
type ScorecardBaseline struct {
	Code        string
	Title       string
	UpdatedAt   int
	Retries     int
	Capacity    int
	VendorID    string
	Description string
	Category    string
	Country     string
	Discount    float64
	OwnerID     string
	Status      ScorecardBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardBaseline) IsTerminal() bool {
	switch s.Status {
	case ScorecardBaselineStatusFailed:
		return true
	}
	return false
}

func (s *ScorecardBaseline) CanMoveTo(next ScorecardBaselineStatus) bool {
	switch s.Status {
	case ScorecardBaselineStatusNew:
		return next == ScorecardBaselineStatusDone || next == ScorecardBaselineStatusFailed
	case ScorecardBaselineStatusQueued:
		return next == ScorecardBaselineStatusRunning || next == ScorecardBaselineStatusDone
	case ScorecardBaselineStatusRunning:
		switch next {
		case ScorecardBaselineStatusFailed:
			return true
		}
		return false
	case ScorecardBaselineStatusDone:
		switch next {
		case ScorecardBaselineStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *ScorecardBaseline) MoveTo(next ScorecardBaselineStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard baseline %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *ScorecardBaseline) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *ScorecardBaseline) AdjustedExposure() float64 {
	return math.Round((float64(s.Retries)-float64(s.Capacity))*100) / 100
}

func (s *ScorecardBaseline) Copy() *ScorecardBaseline {
	return &ScorecardBaseline{
		Code:        s.Code,
		Title:       s.Title,
		UpdatedAt:   s.UpdatedAt,
		Retries:     s.Retries,
		Capacity:    s.Capacity,
		VendorID:    s.VendorID,
		Description: s.Description,
		Category:    s.Category,
		Country:     s.Country,
		Discount:    s.Discount,
		OwnerID:     s.OwnerID,
		Status:      s.Status,
	}
}

func (s *ScorecardBaseline) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewScorecardBaseline starts a scorecard baseline in status new.
func NewScorecardBaseline(code string, title string) *ScorecardBaseline {
	return &ScorecardBaseline{
		Code:        code,
		Title:       title,
		UpdatedAt:   0,
		Retries:     0,
		Capacity:    0,
		VendorID:    "",
		Description: "",
		Category:    "",
		Country:     "",
		Discount:    0.0,
		OwnerID:     "",
		Status:      ScorecardBaselineStatusNew,
	}
}

// ScorecardBaselineRule is a rule a scorecard baseline must pass. Check returns its problems, or none.
type ScorecardBaselineRule interface {
	Check(item *ScorecardBaseline) []string
}

type ScorecardBaselineRequiredTitleRule struct {
	Message string
}

var _ ScorecardBaselineRule = (*ScorecardBaselineRequiredTitleRule)(nil)

func (s *ScorecardBaselineRequiredTitleRule) Check(item *ScorecardBaseline) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardBaselineCodePrefixRule struct {
	Prefix string
}

var _ ScorecardBaselineRule = (*ScorecardBaselineCodePrefixRule)(nil)

func (s *ScorecardBaselineCodePrefixRule) Check(item *ScorecardBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScorecardBaselineTitleLengthRule struct {
	MaxLength int
}

var _ ScorecardBaselineRule = (*ScorecardBaselineTitleLengthRule)(nil)

func (s *ScorecardBaselineTitleLengthRule) Check(item *ScorecardBaseline) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardBaselineAllowedCategoryRule struct {
	Allowed []string
}

var _ ScorecardBaselineRule = (*ScorecardBaselineAllowedCategoryRule)(nil)

func (s *ScorecardBaselineAllowedCategoryRule) Check(item *ScorecardBaseline) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Category)) {
		return []string{fmt.Sprintf("category %v is duplicated", item.Category)}
	}
	return []string{}
}

type ScorecardBaselineRequiredDescriptionRule struct {
	Message string
}

var _ ScorecardBaselineRule = (*ScorecardBaselineRequiredDescriptionRule)(nil)

func (s *ScorecardBaselineRequiredDescriptionRule) Check(item *ScorecardBaseline) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardBaselineCodeLengthRule struct {
	MaxLength int
}

var _ ScorecardBaselineRule = (*ScorecardBaselineCodeLengthRule)(nil)

func (s *ScorecardBaselineCodeLengthRule) Check(item *ScorecardBaseline) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScorecardBaselineValidator runs every rule of a scorecard baseline.
type ScorecardBaselineValidator struct {
	Rules []ScorecardBaselineRule
}

func (s *ScorecardBaselineValidator) Validate(item *ScorecardBaseline) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScorecardBaselineValidator) RequireValid(item *ScorecardBaseline) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardBaselineValidator) ValidateAll(items []*ScorecardBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardBaselineValidator() *ScorecardBaselineValidator {
	return &ScorecardBaselineValidator{
		Rules: []ScorecardBaselineRule{
			&ScorecardBaselineRequiredTitleRule{Message: "scorecard baseline needs a value"},
			&ScorecardBaselineCodePrefixRule{Prefix: "Q"},
			&ScorecardBaselineTitleLengthRule{MaxLength: 32},
			&ScorecardBaselineAllowedCategoryRule{Allowed: []string{"seasonal", "primary"}},
			&ScorecardBaselineRequiredDescriptionRule{Message: "scorecard baseline needs an entry"},
			&ScorecardBaselineCodeLengthRule{MaxLength: 80},
		},
	}
}

// ScorecardBaselineStore keeps scorecard baselines by code.
type ScorecardBaselineStore interface {
	Find(code string) (*ScorecardBaseline, bool)
	Save(item *ScorecardBaseline)
	Remove(code string) bool
	List() []*ScorecardBaseline
}

// MemoryScorecardBaselineStore keeps records in memory, in the order they were first saved.
type MemoryScorecardBaselineStore struct {
	Items map[string]*ScorecardBaseline
	Order []string
}

var _ ScorecardBaselineStore = (*MemoryScorecardBaselineStore)(nil)

func (m *MemoryScorecardBaselineStore) Find(code string) (*ScorecardBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardBaselineStore) Save(item *ScorecardBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardBaselineStore) Remove(code string) bool {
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

func (m *MemoryScorecardBaselineStore) List() []*ScorecardBaseline {
	out := []*ScorecardBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardBaselineStore() ScorecardBaselineStore {
	return &MemoryScorecardBaselineStore{Items: map[string]*ScorecardBaseline{}, Order: []string{}}
}

// CachedScorecardBaselineStore serves reads from a short-lived cache in front of another store.
type CachedScorecardBaselineStore struct {
	Inner  ScorecardBaselineStore
	Cache  *cache.TTLCache[*ScorecardBaseline]
	Hits   int
	Misses int
}

var _ ScorecardBaselineStore = (*CachedScorecardBaselineStore)(nil)

func (c *CachedScorecardBaselineStore) Find(code string) (*ScorecardBaseline, bool) {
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

func (c *CachedScorecardBaselineStore) Save(item *ScorecardBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardBaselineStore) List() []*ScorecardBaseline {
	return c.Inner.List()
}

func NewCachedScorecardBaselineStore(inner ScorecardBaselineStore, ttl int, clockValue clock.Clock) ScorecardBaselineStore {
	return &CachedScorecardBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardBaseline](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardBaselineQuery selects scorecard baselines. Empty fields match all.
type ScorecardBaselineQuery struct {
	Category    string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (s *ScorecardBaselineQuery) Matches(item *ScorecardBaseline) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.Capacity < s.MinCapacity {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardBaselineQuery) Apply(items []*ScorecardBaseline) []*ScorecardBaseline {
	matched := collections.Filter(items, func(candidate *ScorecardBaseline) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardBaselines(store ScorecardBaselineStore, query *ScorecardBaselineQuery) []*ScorecardBaseline {
	return query.Apply(store.List())
}

// ScorecardBaselineView how screens and exports show a scorecard baseline.
type ScorecardBaselineView struct {
	Code         string
	TitleText    string
	UpdatedAt    string
	Retries      string
	Capacity     string
	VendorID     string
	Description  string
	Category     string
	Country      string
	DiscountText string
	OwnerIDText  string
	StatusLabel  string
}

func ToScorecardBaselineView(item *ScorecardBaseline) *ScorecardBaselineView {
	return &ScorecardBaselineView{
		Code:         item.Code,
		TitleText:    item.Title,
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		Retries:      strconv.Itoa(item.Retries),
		Capacity:     strconv.Itoa(item.Capacity),
		VendorID:     item.VendorID,
		Description:  item.Description,
		Category:     item.Category,
		Country:      item.Country,
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		OwnerIDText:  text.Truncate(item.OwnerID, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardBaselineViews(items []*ScorecardBaseline) []*ScorecardBaselineView {
	views := []*ScorecardBaselineView{}
	for _, item := range items {
		views = append(views, ToScorecardBaselineView(item))
	}
	return views
}

func SumScorecardBaselineView(view *ScorecardBaselineView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return float64(parsedUpdatedAt) + float64(parsedRetries) + float64(parsedCapacity), nil
}

// ScorecardBaselineReport totals of scorecard baselines by category.
type ScorecardBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardBaselineReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildScorecardBaselineReport(title string, items []*ScorecardBaseline, clockValue clock.Clock) *ScorecardBaselineReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &ScorecardBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScorecardBaselineCoordinator moves scorecard baselines through their life cycle and keeps a journal of what
// it did.
type ScorecardBaselineCoordinator struct {
	Store     ScorecardBaselineStore
	Validator *ScorecardBaselineValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ScorecardBaselineCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScorecardBaselineCoordinator) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard baseline %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScorecardBaselineStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *ScorecardBaselineCoordinator) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard baseline %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScorecardBaselineStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *ScorecardBaselineCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewScorecardBaselineCoordinator(store ScorecardBaselineStore, clockValue clock.Clock) *ScorecardBaselineCoordinator {
	return &ScorecardBaselineCoordinator{
		Store:     store,
		Validator: DefaultScorecardBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ScorecardBaselineBudgetFit counts how many amounts fit in a budget of 44410.0, in order.
func ScorecardBaselineBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 44410.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeScorecardBaselineCode puts a scorecard baseline code in its canonical SB- form.
func NormalizeScorecardBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SB-") {
		return clean
	}
	return fmt.Sprintf("SB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyScorecardBaseline names the band a scorecard baseline score falls in.
func ClassifyScorecardBaseline(score float64) string {
	if score < 40.4 {
		return "elevated"
	}
	if score < 42.2 {
		return "watch"
	}
	if score < 59.3 {
		return "high"
	}
	return "low"
}
