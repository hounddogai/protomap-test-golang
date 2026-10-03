package tier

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

// StrictDemandAuditStatus where a strict demand audit is in its life cycle.
type StrictDemandAuditStatus string

const (
	StrictDemandAuditStatusCreated   StrictDemandAuditStatus = "created"
	StrictDemandAuditStatusValidated StrictDemandAuditStatus = "validated"
	StrictDemandAuditStatusPublished StrictDemandAuditStatus = "published"
	StrictDemandAuditStatusRetired   StrictDemandAuditStatus = "retired"
)

// StrictDemandAudit is a strict demand audit. Its code is unique within a tenant.
type StrictDemandAudit struct {
	Code        string
	Label       string
	Threshold   float64
	Description string
	UpdatedAt   int
	Category    string
	ShelfCode   string
	Country     string
	Status      StrictDemandAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictDemandAudit) IsTerminal() bool {
	switch s.Status {
	case StrictDemandAuditStatusRetired:
		return true
	}
	return false
}

func (s *StrictDemandAudit) CanMoveTo(next StrictDemandAuditStatus) bool {
	switch s.Status {
	case StrictDemandAuditStatusCreated:
		switch next {
		case StrictDemandAuditStatusPublished, StrictDemandAuditStatusRetired:
			return true
		}
		return false
	case StrictDemandAuditStatusValidated:
		return next == StrictDemandAuditStatusPublished || next == StrictDemandAuditStatusRetired
	case StrictDemandAuditStatusPublished:
		return next == StrictDemandAuditStatusRetired
	}
	return false
}

func (s *StrictDemandAudit) MoveTo(next StrictDemandAuditStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict demand audit %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *StrictDemandAudit) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *StrictDemandAudit) ProjectedTotal() float64 {
	return math.Round((s.Threshold-float64(s.UpdatedAt))*100) / 100
}

func (s *StrictDemandAudit) Copy() *StrictDemandAudit {
	return &StrictDemandAudit{
		Code:        s.Code,
		Label:       s.Label,
		Threshold:   s.Threshold,
		Description: s.Description,
		UpdatedAt:   s.UpdatedAt,
		Category:    s.Category,
		ShelfCode:   s.ShelfCode,
		Country:     s.Country,
		Status:      s.Status,
	}
}

func (s *StrictDemandAudit) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewStrictDemandAudit starts a strict demand audit in status created.
func NewStrictDemandAudit(code string, label string) *StrictDemandAudit {
	return &StrictDemandAudit{
		Code:        code,
		Label:       label,
		Threshold:   0.0,
		Description: "",
		UpdatedAt:   0,
		Category:    "",
		ShelfCode:   "",
		Country:     "",
		Status:      StrictDemandAuditStatusCreated,
	}
}

// StrictDemandAuditRule is a rule a strict demand audit must pass. Check returns its problems, or none.
type StrictDemandAuditRule interface {
	Check(item *StrictDemandAudit) []string
}

type StrictDemandAuditCategoryLengthRule struct {
	MaxLength int
}

var _ StrictDemandAuditRule = (*StrictDemandAuditCategoryLengthRule)(nil)

func (s *StrictDemandAuditCategoryLengthRule) Check(item *StrictDemandAudit) []string {
	size := len(item.Category)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictDemandAuditDescriptionLengthRule struct {
	MaxLength int
}

var _ StrictDemandAuditRule = (*StrictDemandAuditDescriptionLengthRule)(nil)

func (s *StrictDemandAuditDescriptionLengthRule) Check(item *StrictDemandAudit) []string {
	size := len(item.Description)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictDemandAuditRequiredCodeRule struct {
	Message string
}

var _ StrictDemandAuditRule = (*StrictDemandAuditRequiredCodeRule)(nil)

func (s *StrictDemandAuditRequiredCodeRule) Check(item *StrictDemandAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictDemandAuditCodePrefixRule struct {
	Prefix string
}

var _ StrictDemandAuditRule = (*StrictDemandAuditCodePrefixRule)(nil)

func (s *StrictDemandAuditCodePrefixRule) Check(item *StrictDemandAudit) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// StrictDemandAuditValidator runs every rule of a strict demand audit.
type StrictDemandAuditValidator struct {
	Rules []StrictDemandAuditRule
}

func (s *StrictDemandAuditValidator) Validate(item *StrictDemandAudit) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *StrictDemandAuditValidator) RequireValid(item *StrictDemandAudit) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictDemandAuditValidator) ValidateAll(items []*StrictDemandAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictDemandAuditValidator() *StrictDemandAuditValidator {
	return &StrictDemandAuditValidator{
		Rules: []StrictDemandAuditRule{
			&StrictDemandAuditCategoryLengthRule{MaxLength: 64},
			&StrictDemandAuditDescriptionLengthRule{MaxLength: 1000},
			&StrictDemandAuditRequiredCodeRule{Message: "strict demand audit needs this field"},
			&StrictDemandAuditCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// StrictDemandAuditStore keeps strict demand audits by code.
type StrictDemandAuditStore interface {
	Find(code string) (*StrictDemandAudit, bool)
	Save(item *StrictDemandAudit)
	Remove(code string) bool
	List() []*StrictDemandAudit
}

// MemoryStrictDemandAuditStore keeps records in memory, in the order they were first saved.
type MemoryStrictDemandAuditStore struct {
	Items map[string]*StrictDemandAudit
	Order []string
}

var _ StrictDemandAuditStore = (*MemoryStrictDemandAuditStore)(nil)

func (m *MemoryStrictDemandAuditStore) Find(code string) (*StrictDemandAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictDemandAuditStore) Save(item *StrictDemandAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictDemandAuditStore) Remove(code string) bool {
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

func (m *MemoryStrictDemandAuditStore) List() []*StrictDemandAudit {
	out := []*StrictDemandAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictDemandAuditStore() StrictDemandAuditStore {
	return &MemoryStrictDemandAuditStore{Items: map[string]*StrictDemandAudit{}, Order: []string{}}
}

// CachedStrictDemandAuditStore serves reads from a short-lived cache in front of another store.
type CachedStrictDemandAuditStore struct {
	Inner  StrictDemandAuditStore
	Cache  *cache.TTLCache[*StrictDemandAudit]
	Hits   int
	Misses int
}

var _ StrictDemandAuditStore = (*CachedStrictDemandAuditStore)(nil)

func (c *CachedStrictDemandAuditStore) Find(code string) (*StrictDemandAudit, bool) {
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

func (c *CachedStrictDemandAuditStore) Save(item *StrictDemandAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictDemandAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictDemandAuditStore) List() []*StrictDemandAudit {
	return c.Inner.List()
}

func NewCachedStrictDemandAuditStore(inner StrictDemandAuditStore, ttl int, clockValue clock.Clock) StrictDemandAuditStore {
	return &CachedStrictDemandAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictDemandAudit](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictDemandAuditQuery selects strict demand audits. Empty fields match all.
type StrictDemandAuditQuery struct {
	Category     string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (s *StrictDemandAuditQuery) Matches(item *StrictDemandAudit) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.UpdatedAt < s.MinUpdatedAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictDemandAuditQuery) Apply(items []*StrictDemandAudit) []*StrictDemandAudit {
	matched := collections.Filter(items, func(candidate *StrictDemandAudit) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictDemandAudits(store StrictDemandAuditStore, query *StrictDemandAuditQuery) []*StrictDemandAudit {
	return query.Apply(store.List())
}

// StrictDemandAuditView how screens and exports show a strict demand audit.
type StrictDemandAuditView struct {
	CodeText        string
	LabelText       string
	Threshold       string
	DescriptionText string
	UpdatedAtText   string
	Category        string
	ShelfCodeText   string
	Country         string
	StatusLabel     string
}

func ToStrictDemandAuditView(item *StrictDemandAudit) *StrictDemandAuditView {
	return &StrictDemandAuditView{
		CodeText:        text.Truncate(item.Code, 80),
		LabelText:       text.Truncate(item.Label, 120),
		Threshold:       strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		DescriptionText: item.Description,
		UpdatedAtText:   strconv.Itoa(item.UpdatedAt),
		Category:        item.Category,
		ShelfCodeText:   text.Truncate(item.ShelfCode, 80),
		Country:         text.Truncate(item.Country, 40),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToStrictDemandAuditViews(items []*StrictDemandAudit) []*StrictDemandAuditView {
	views := []*StrictDemandAuditView{}
	for _, item := range items {
		views = append(views, ToStrictDemandAuditView(item))
	}
	return views
}

func SumStrictDemandAuditView(view *StrictDemandAuditView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedThreshold + float64(parsedUpdatedAt), nil
}

// StrictDemandAuditReport totals of strict demand audits by category.
type StrictDemandAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictDemandAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictDemandAuditReport) Render() string {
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

func BuildStrictDemandAuditReport(title string, items []*StrictDemandAudit, clockValue clock.Clock) *StrictDemandAuditReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &StrictDemandAuditReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// StrictDemandAuditCoordinator moves strict demand audits through their life cycle and keeps a journal of
// what it did.
type StrictDemandAuditCoordinator struct {
	Store     StrictDemandAuditStore
	Validator *StrictDemandAuditValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *StrictDemandAuditCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StrictDemandAuditCoordinator) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict demand audit %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StrictDemandAuditStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *StrictDemandAuditCoordinator) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict demand audit %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StrictDemandAuditStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *StrictDemandAuditCoordinator) ReviewStale(cutoff int) int {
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

func NewStrictDemandAuditCoordinator(store StrictDemandAuditStore, clockValue clock.Clock) *StrictDemandAuditCoordinator {
	return &StrictDemandAuditCoordinator{
		Store:     store,
		Validator: DefaultStrictDemandAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func StrictDemandAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func StrictDemandAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
