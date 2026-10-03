package plan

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalDisputeCheckpointStatus where a global dispute checkpoint is in its life cycle.
type GlobalDisputeCheckpointStatus string

const (
	GlobalDisputeCheckpointStatusRequested GlobalDisputeCheckpointStatus = "requested"
	GlobalDisputeCheckpointStatusGranted   GlobalDisputeCheckpointStatus = "granted"
	GlobalDisputeCheckpointStatusRevoked   GlobalDisputeCheckpointStatus = "revoked"
	GlobalDisputeCheckpointStatusExpired   GlobalDisputeCheckpointStatus = "expired"
)

// GlobalDisputeCheckpoint is a global dispute checkpoint as the dispute team keeps it.
type GlobalDisputeCheckpoint struct {
	Code     string
	Name     string
	Summary  string
	Budget   float64
	Currency string
	Ceiling  float64
	Maximum  float64
	Pinned   bool
	EndsAt   int
	Score    float64
	Retries  int
	Status   GlobalDisputeCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalDisputeCheckpoint) IsTerminal() bool {
	switch g.Status {
	case GlobalDisputeCheckpointStatusExpired:
		return true
	}
	return false
}

func (g *GlobalDisputeCheckpoint) CanMoveTo(next GlobalDisputeCheckpointStatus) bool {
	switch g.Status {
	case GlobalDisputeCheckpointStatusRequested:
		switch next {
		case GlobalDisputeCheckpointStatusGranted, GlobalDisputeCheckpointStatusExpired:
			return true
		}
		return false
	case GlobalDisputeCheckpointStatusGranted:
		return next == GlobalDisputeCheckpointStatusRevoked || next == GlobalDisputeCheckpointStatusExpired
	case GlobalDisputeCheckpointStatusRevoked:
		return next == GlobalDisputeCheckpointStatusExpired
	}
	return false
}

func (g *GlobalDisputeCheckpoint) MoveTo(next GlobalDisputeCheckpointStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global dispute checkpoint %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.EndsAt = int(time.Now().Unix())
	return nil
}

func (g *GlobalDisputeCheckpoint) Label() string {
	return fmt.Sprintf("%v: %v", g.Code, g.Name)
}

func (g *GlobalDisputeCheckpoint) NetLoad() float64 {
	return math.Round((g.Budget-float64(g.Retries))*100) / 100
}

func (g *GlobalDisputeCheckpoint) Copy() *GlobalDisputeCheckpoint {
	return &GlobalDisputeCheckpoint{
		Code:     g.Code,
		Name:     g.Name,
		Summary:  g.Summary,
		Budget:   g.Budget,
		Currency: g.Currency,
		Ceiling:  g.Ceiling,
		Maximum:  g.Maximum,
		Pinned:   g.Pinned,
		EndsAt:   g.EndsAt,
		Score:    g.Score,
		Retries:  g.Retries,
		Status:   g.Status,
	}
}

func (g *GlobalDisputeCheckpoint) GroupKey() string {
	return text.Normalize(g.Name)
}

// NewGlobalDisputeCheckpoint starts a global dispute checkpoint in status requested.
func NewGlobalDisputeCheckpoint(code string, name string) *GlobalDisputeCheckpoint {
	return &GlobalDisputeCheckpoint{
		Code:     code,
		Name:     name,
		Summary:  "",
		Budget:   0.0,
		Currency: "",
		Ceiling:  0.0,
		Maximum:  0.0,
		Pinned:   false,
		EndsAt:   0,
		Score:    0.0,
		Retries:  0,
		Status:   GlobalDisputeCheckpointStatusRequested,
	}
}

// GlobalDisputeCheckpointRule is a rule a global dispute checkpoint must pass. Check returns its problems, or
// none.
type GlobalDisputeCheckpointRule interface {
	Check(item *GlobalDisputeCheckpoint) []string
}

type GlobalDisputeCheckpointEndsAtRangeRule struct {
	Min int
	Max int
}

var _ GlobalDisputeCheckpointRule = (*GlobalDisputeCheckpointEndsAtRangeRule)(nil)

func (g *GlobalDisputeCheckpointEndsAtRangeRule) Check(item *GlobalDisputeCheckpoint) []string {
	value := item.EndsAt
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, g.Max))
	}
	return problems
}

type GlobalDisputeCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ GlobalDisputeCheckpointRule = (*GlobalDisputeCheckpointCodeLengthRule)(nil)

func (g *GlobalDisputeCheckpointCodeLengthRule) Check(item *GlobalDisputeCheckpoint) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalDisputeCheckpointCurrencyLengthRule struct {
	MaxLength int
}

var _ GlobalDisputeCheckpointRule = (*GlobalDisputeCheckpointCurrencyLengthRule)(nil)

func (g *GlobalDisputeCheckpointCurrencyLengthRule) Check(item *GlobalDisputeCheckpoint) []string {
	size := len(item.Currency)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalDisputeCheckpointValidator runs every rule of a global dispute checkpoint.
type GlobalDisputeCheckpointValidator struct {
	Rules []GlobalDisputeCheckpointRule
}

func (g *GlobalDisputeCheckpointValidator) Validate(item *GlobalDisputeCheckpoint) []string {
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

func (g *GlobalDisputeCheckpointValidator) RequireValid(item *GlobalDisputeCheckpoint) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalDisputeCheckpointValidator) ValidateAll(items []*GlobalDisputeCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalDisputeCheckpointValidator() *GlobalDisputeCheckpointValidator {
	return &GlobalDisputeCheckpointValidator{
		Rules: []GlobalDisputeCheckpointRule{
			&GlobalDisputeCheckpointEndsAtRangeRule{Min: 64, Max: 80},
			&GlobalDisputeCheckpointCodeLengthRule{MaxLength: 64},
			&GlobalDisputeCheckpointCurrencyLengthRule{MaxLength: 80},
		},
	}
}

// GlobalDisputeCheckpointStore keeps global dispute checkpoints by code.
type GlobalDisputeCheckpointStore interface {
	Find(code string) (*GlobalDisputeCheckpoint, bool)
	Save(item *GlobalDisputeCheckpoint)
	Remove(code string) bool
	List() []*GlobalDisputeCheckpoint
}

// MemoryGlobalDisputeCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryGlobalDisputeCheckpointStore struct {
	Items map[string]*GlobalDisputeCheckpoint
	Order []string
}

var _ GlobalDisputeCheckpointStore = (*MemoryGlobalDisputeCheckpointStore)(nil)

func (m *MemoryGlobalDisputeCheckpointStore) Find(code string) (*GlobalDisputeCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalDisputeCheckpointStore) Save(item *GlobalDisputeCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalDisputeCheckpointStore) Remove(code string) bool {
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

func (m *MemoryGlobalDisputeCheckpointStore) List() []*GlobalDisputeCheckpoint {
	out := []*GlobalDisputeCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalDisputeCheckpointStore() GlobalDisputeCheckpointStore {
	return &MemoryGlobalDisputeCheckpointStore{Items: map[string]*GlobalDisputeCheckpoint{}, Order: []string{}}
}

// CachedGlobalDisputeCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedGlobalDisputeCheckpointStore struct {
	Inner  GlobalDisputeCheckpointStore
	Cache  *cache.TTLCache[*GlobalDisputeCheckpoint]
	Hits   int
	Misses int
}

var _ GlobalDisputeCheckpointStore = (*CachedGlobalDisputeCheckpointStore)(nil)

func (c *CachedGlobalDisputeCheckpointStore) Find(code string) (*GlobalDisputeCheckpoint, bool) {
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

func (c *CachedGlobalDisputeCheckpointStore) Save(item *GlobalDisputeCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalDisputeCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalDisputeCheckpointStore) List() []*GlobalDisputeCheckpoint {
	return c.Inner.List()
}

func NewCachedGlobalDisputeCheckpointStore(inner GlobalDisputeCheckpointStore, ttl int, clockValue clock.Clock) GlobalDisputeCheckpointStore {
	return &CachedGlobalDisputeCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalDisputeCheckpoint](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalDisputeCheckpointQuery selects global dispute checkpoints. Empty fields match all.
type GlobalDisputeCheckpointQuery struct {
	Name     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (g *GlobalDisputeCheckpointQuery) Matches(item *GlobalDisputeCheckpoint) bool {
	if g.Name != "" && text.Normalize(item.Name) != text.Normalize(g.Name) {
		return false
	}
	if item.Score < g.MinScore {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalDisputeCheckpointQuery) Apply(items []*GlobalDisputeCheckpoint) []*GlobalDisputeCheckpoint {
	matched := collections.Filter(items, func(candidate *GlobalDisputeCheckpoint) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalDisputeCheckpoints(store GlobalDisputeCheckpointStore, query *GlobalDisputeCheckpointQuery) []*GlobalDisputeCheckpoint {
	return query.Apply(store.List())
}

// GlobalDisputeCheckpointView how screens and exports show a global dispute checkpoint.
type GlobalDisputeCheckpointView struct {
	CodeText     string
	Name         string
	Summary      string
	BudgetText   string
	CurrencyText string
	Ceiling      string
	MaximumText  string
	Pinned       string
	EndsAtText   string
	ScoreText    string
	RetriesText  string
	StatusLabel  string
}

func ToGlobalDisputeCheckpointView(item *GlobalDisputeCheckpoint) *GlobalDisputeCheckpointView {
	return &GlobalDisputeCheckpointView{
		CodeText:     item.Code,
		Name:         text.Truncate(item.Name, 64),
		Summary:      item.Summary,
		BudgetText:   strconv.FormatFloat(item.Budget, 'f', 2, 64),
		CurrencyText: text.Truncate(item.Currency, 80),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		MaximumText:  strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		EndsAtText:   strconv.Itoa(item.EndsAt),
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		RetriesText:  strconv.Itoa(item.Retries),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalDisputeCheckpointViews(items []*GlobalDisputeCheckpoint) []*GlobalDisputeCheckpointView {
	views := []*GlobalDisputeCheckpointView{}
	for _, item := range items {
		views = append(views, ToGlobalDisputeCheckpointView(item))
	}
	return views
}

func SumGlobalDisputeCheckpointView(view *GlobalDisputeCheckpointView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedBudget + parsedCeiling + parsedMaximum, nil
}

// GlobalDisputeCheckpointReport totals of global dispute checkpoints by name.
type GlobalDisputeCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalDisputeCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalDisputeCheckpointReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"name", "count", "total", "share"})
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

func BuildGlobalDisputeCheckpointReport(title string, items []*GlobalDisputeCheckpoint, clockValue clock.Clock) *GlobalDisputeCheckpointReport {
	groups := collections.GroupBy(items, func(entry *GlobalDisputeCheckpoint) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalDisputeCheckpoint) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalDisputeCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalDisputeCheckpointBudgetFit counts how many amounts fit in a budget of 87939.0, in order.
func GlobalDisputeCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 87939.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeGlobalDisputeCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeGlobalDisputeCheckpoint() int {
	policy := retry.DefaultPolicy("global-dispute-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeGlobalDisputeCheckpointCode puts a global dispute checkpoint code in its canonical GDC- form.
func NormalizeGlobalDisputeCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GDC-") {
		return clean
	}
	return fmt.Sprintf("GDC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func GlobalDisputeCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
