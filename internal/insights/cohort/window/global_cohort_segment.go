package window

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

// GlobalCohortSegmentStatus where a global cohort segment is in its life cycle.
type GlobalCohortSegmentStatus string

const (
	GlobalCohortSegmentStatusProposed  GlobalCohortSegmentStatus = "proposed"
	GlobalCohortSegmentStatusApproved  GlobalCohortSegmentStatus = "approved"
	GlobalCohortSegmentStatusRejected  GlobalCohortSegmentStatus = "rejected"
	GlobalCohortSegmentStatusWithdrawn GlobalCohortSegmentStatus = "withdrawn"
)

// GlobalCohortSegment is a global cohort segment. Its code is unique within a tenant.
type GlobalCohortSegment struct {
	Code        string
	Name        string
	CreatedAt   int
	Version     int
	Description string
	MarginRate  float64
	BasketSize  int
	Approved    bool
	UpdatedAt   int
	Segment     string
	Unit        string
	Status      GlobalCohortSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalCohortSegment) IsTerminal() bool {
	switch g.Status {
	case GlobalCohortSegmentStatusWithdrawn:
		return true
	}
	return false
}

func (g *GlobalCohortSegment) CanMoveTo(next GlobalCohortSegmentStatus) bool {
	switch g.Status {
	case GlobalCohortSegmentStatusProposed:
		switch next {
		case GlobalCohortSegmentStatusApproved:
			return true
		}
		return false
	case GlobalCohortSegmentStatusApproved:
		switch next {
		case GlobalCohortSegmentStatusRejected:
			return true
		}
		return false
	case GlobalCohortSegmentStatusRejected:
		return next == GlobalCohortSegmentStatusWithdrawn
	}
	return false
}

func (g *GlobalCohortSegment) MoveTo(next GlobalCohortSegmentStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global cohort segment %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.CreatedAt = int(time.Now().Unix())
	g.Version += 1
	return nil
}

func (g *GlobalCohortSegment) Label() string {
	return fmt.Sprintf("%v %v", "global cohort segment", g.Code)
}

func (g *GlobalCohortSegment) WeightedVolume() float64 {
	return math.Round((float64(g.UpdatedAt)+float64(g.Version))*100) / 100
}

func (g *GlobalCohortSegment) Copy() *GlobalCohortSegment {
	return &GlobalCohortSegment{
		Code:        g.Code,
		Name:        g.Name,
		CreatedAt:   g.CreatedAt,
		Version:     g.Version,
		Description: g.Description,
		MarginRate:  g.MarginRate,
		BasketSize:  g.BasketSize,
		Approved:    g.Approved,
		UpdatedAt:   g.UpdatedAt,
		Segment:     g.Segment,
		Unit:        g.Unit,
		Status:      g.Status,
	}
}

func (g *GlobalCohortSegment) GroupKey() string {
	return text.Normalize(g.Segment)
}

// NewGlobalCohortSegment starts a global cohort segment in status proposed.
func NewGlobalCohortSegment(code string, name string) *GlobalCohortSegment {
	return &GlobalCohortSegment{
		Code:        code,
		Name:        name,
		CreatedAt:   0,
		Version:     0,
		Description: "",
		MarginRate:  0.0,
		BasketSize:  0,
		Approved:    false,
		UpdatedAt:   0,
		Segment:     "",
		Unit:        "",
		Status:      GlobalCohortSegmentStatusProposed,
	}
}

// GlobalCohortSegmentRule is a rule a global cohort segment must pass. Check returns its problems, or none.
type GlobalCohortSegmentRule interface {
	Check(item *GlobalCohortSegment) []string
}

type GlobalCohortSegmentCodePrefixRule struct {
	Prefix string
}

var _ GlobalCohortSegmentRule = (*GlobalCohortSegmentCodePrefixRule)(nil)

func (g *GlobalCohortSegmentCodePrefixRule) Check(item *GlobalCohortSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

type GlobalCohortSegmentRequiredSegmentRule struct {
	Message string
}

var _ GlobalCohortSegmentRule = (*GlobalCohortSegmentRequiredSegmentRule)(nil)

func (g *GlobalCohortSegmentRequiredSegmentRule) Check(item *GlobalCohortSegment) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalCohortSegmentCodeLengthRule struct {
	MaxLength int
}

var _ GlobalCohortSegmentRule = (*GlobalCohortSegmentCodeLengthRule)(nil)

func (g *GlobalCohortSegmentCodeLengthRule) Check(item *GlobalCohortSegment) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalCohortSegmentNameLengthRule struct {
	MaxLength int
}

var _ GlobalCohortSegmentRule = (*GlobalCohortSegmentNameLengthRule)(nil)

func (g *GlobalCohortSegmentNameLengthRule) Check(item *GlobalCohortSegment) []string {
	size := len(item.Name)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalCohortSegmentVersionRangeRule struct {
	Min int
	Max int
}

var _ GlobalCohortSegmentRule = (*GlobalCohortSegmentVersionRangeRule)(nil)

func (g *GlobalCohortSegmentVersionRangeRule) Check(item *GlobalCohortSegment) []string {
	value := item.Version
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, g.Max))
	}
	return problems
}

// GlobalCohortSegmentValidator runs every rule of a global cohort segment.
type GlobalCohortSegmentValidator struct {
	Rules []GlobalCohortSegmentRule
}

func (g *GlobalCohortSegmentValidator) Validate(item *GlobalCohortSegment) []string {
	problems := []string{}
	for _, rule := range g.Rules {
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

func (g *GlobalCohortSegmentValidator) RequireValid(item *GlobalCohortSegment) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalCohortSegmentValidator) ValidateAll(items []*GlobalCohortSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalCohortSegmentValidator() *GlobalCohortSegmentValidator {
	return &GlobalCohortSegmentValidator{
		Rules: []GlobalCohortSegmentRule{
			&GlobalCohortSegmentCodePrefixRule{Prefix: "Q"},
			&GlobalCohortSegmentRequiredSegmentRule{Message: "global cohort segment needs a value"},
			&GlobalCohortSegmentCodeLengthRule{MaxLength: 80},
			&GlobalCohortSegmentNameLengthRule{MaxLength: 120},
			&GlobalCohortSegmentVersionRangeRule{Min: 120, Max: 120},
		},
	}
}

// GlobalCohortSegmentStore keeps global cohort segments by code.
type GlobalCohortSegmentStore interface {
	Find(code string) (*GlobalCohortSegment, bool)
	Save(item *GlobalCohortSegment)
	Remove(code string) bool
	List() []*GlobalCohortSegment
}

// MemoryGlobalCohortSegmentStore keeps records in memory, in the order they were first saved.
type MemoryGlobalCohortSegmentStore struct {
	Items map[string]*GlobalCohortSegment
	Order []string
}

var _ GlobalCohortSegmentStore = (*MemoryGlobalCohortSegmentStore)(nil)

func (m *MemoryGlobalCohortSegmentStore) Find(code string) (*GlobalCohortSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalCohortSegmentStore) Save(item *GlobalCohortSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalCohortSegmentStore) Remove(code string) bool {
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

func (m *MemoryGlobalCohortSegmentStore) List() []*GlobalCohortSegment {
	out := []*GlobalCohortSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalCohortSegmentStore() GlobalCohortSegmentStore {
	return &MemoryGlobalCohortSegmentStore{Items: map[string]*GlobalCohortSegment{}, Order: []string{}}
}

// CachedGlobalCohortSegmentStore serves reads from a short-lived cache in front of another store.
type CachedGlobalCohortSegmentStore struct {
	Inner  GlobalCohortSegmentStore
	Cache  *cache.TTLCache[*GlobalCohortSegment]
	Hits   int
	Misses int
}

var _ GlobalCohortSegmentStore = (*CachedGlobalCohortSegmentStore)(nil)

func (c *CachedGlobalCohortSegmentStore) Find(code string) (*GlobalCohortSegment, bool) {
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

func (c *CachedGlobalCohortSegmentStore) Save(item *GlobalCohortSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalCohortSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalCohortSegmentStore) List() []*GlobalCohortSegment {
	return c.Inner.List()
}

func NewCachedGlobalCohortSegmentStore(inner GlobalCohortSegmentStore, ttl int, clockValue clock.Clock) GlobalCohortSegmentStore {
	return &CachedGlobalCohortSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalCohortSegment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalCohortSegmentQuery selects global cohort segments. Empty fields match all.
type GlobalCohortSegmentQuery struct {
	Segment    string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (g *GlobalCohortSegmentQuery) Matches(item *GlobalCohortSegment) bool {
	if g.Segment != "" && text.Normalize(item.Segment) != text.Normalize(g.Segment) {
		return false
	}
	if item.Version < g.MinVersion {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalCohortSegmentQuery) Apply(items []*GlobalCohortSegment) []*GlobalCohortSegment {
	matched := collections.Filter(items, func(candidate *GlobalCohortSegment) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalCohortSegments(store GlobalCohortSegmentStore, query *GlobalCohortSegmentQuery) []*GlobalCohortSegment {
	return query.Apply(store.List())
}

// GlobalCohortSegmentView how screens and exports show a global cohort segment.
type GlobalCohortSegmentView struct {
	CodeText    string
	Name        string
	CreatedAt   string
	Version     string
	Description string
	MarginRate  string
	BasketSize  string
	Approved    string
	UpdatedAt   string
	SegmentText string
	Unit        string
	StatusLabel string
}

func ToGlobalCohortSegmentView(item *GlobalCohortSegment) *GlobalCohortSegmentView {
	return &GlobalCohortSegmentView{
		CodeText:    text.Truncate(item.Code, 80),
		Name:        text.Truncate(item.Name, 40),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Version:     strconv.Itoa(item.Version),
		Description: item.Description,
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		BasketSize:  strconv.Itoa(item.BasketSize),
		Approved:    fmt.Sprintf("%v", item.Approved),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		SegmentText: text.Truncate(item.Segment, 40),
		Unit:        text.Truncate(item.Unit, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalCohortSegmentViews(items []*GlobalCohortSegment) []*GlobalCohortSegmentView {
	views := []*GlobalCohortSegmentView{}
	for _, item := range items {
		views = append(views, ToGlobalCohortSegmentView(item))
	}
	return views
}

func SumGlobalCohortSegmentView(view *GlobalCohortSegmentView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedCreatedAt) + float64(parsedVersion) + parsedMarginRate, nil
}

// GlobalCohortSegmentReport totals of global cohort segments by segment.
type GlobalCohortSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalCohortSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalCohortSegmentReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalCohortSegmentReport(title string, items []*GlobalCohortSegment, clockValue clock.Clock) *GlobalCohortSegmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedVolume()
		counts[key] += 1
	}
	return &GlobalCohortSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalCohortSegmentDesk moves global cohort segments through their life cycle and keeps a journal of what
// it did.
type GlobalCohortSegmentDesk struct {
	Store     GlobalCohortSegmentStore
	Validator *GlobalCohortSegmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (g *GlobalCohortSegmentDesk) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalCohortSegmentDesk) Open(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global cohort segment %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalCohortSegmentStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (g *GlobalCohortSegmentDesk) Complete(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global cohort segment %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalCohortSegmentStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (g *GlobalCohortSegmentDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := g.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		g.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewGlobalCohortSegmentDesk(store GlobalCohortSegmentStore, clockValue clock.Clock) *GlobalCohortSegmentDesk {
	return &GlobalCohortSegmentDesk{
		Store:     store,
		Validator: DefaultGlobalCohortSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeGlobalCohortSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func GlobalCohortSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func GlobalCohortSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.37
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func GlobalCohortSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
