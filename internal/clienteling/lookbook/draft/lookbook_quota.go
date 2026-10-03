package draft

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

// LookbookQuotaStatus where a lookbook quota is in its life cycle.
type LookbookQuotaStatus string

const (
	LookbookQuotaStatusProposed  LookbookQuotaStatus = "proposed"
	LookbookQuotaStatusApproved  LookbookQuotaStatus = "approved"
	LookbookQuotaStatusRejected  LookbookQuotaStatus = "rejected"
	LookbookQuotaStatusWithdrawn LookbookQuotaStatus = "withdrawn"
)

// LookbookQuota is one lookbook quota, with what the planners need to act on it.
type LookbookQuota struct {
	Code      string
	Name      string
	Margin    float64
	Source    string
	Quantity  int
	Score     float64
	ShelfCode string
	Status    LookbookQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookQuota) IsTerminal() bool {
	switch l.Status {
	case LookbookQuotaStatusWithdrawn:
		return true
	}
	return false
}

func (l *LookbookQuota) CanMoveTo(next LookbookQuotaStatus) bool {
	switch l.Status {
	case LookbookQuotaStatusProposed:
		return next == LookbookQuotaStatusApproved || next == LookbookQuotaStatusRejected
	case LookbookQuotaStatusApproved:
		switch next {
		case LookbookQuotaStatusWithdrawn:
			return true
		}
		return false
	case LookbookQuotaStatusRejected:
		return next == LookbookQuotaStatusWithdrawn
	}
	return false
}

func (l *LookbookQuota) MoveTo(next LookbookQuotaStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook quota %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LookbookQuota) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *LookbookQuota) AdjustedVolume() float64 {
	return math.Round((float64(l.Quantity)+l.Score)*100) / 100
}

func (l *LookbookQuota) Copy() *LookbookQuota {
	return &LookbookQuota{
		Code:      l.Code,
		Name:      l.Name,
		Margin:    l.Margin,
		Source:    l.Source,
		Quantity:  l.Quantity,
		Score:     l.Score,
		ShelfCode: l.ShelfCode,
		Status:    l.Status,
	}
}

func (l *LookbookQuota) GroupKey() string {
	return text.Normalize(l.Source)
}

// NewLookbookQuota starts a lookbook quota in status proposed.
func NewLookbookQuota(code string, name string) *LookbookQuota {
	return &LookbookQuota{
		Code:      code,
		Name:      name,
		Margin:    0.0,
		Source:    "",
		Quantity:  0,
		Score:     0.0,
		ShelfCode: "",
		Status:    LookbookQuotaStatusProposed,
	}
}

// LookbookQuotaRule is a rule a lookbook quota must pass. Check returns its problems, or none.
type LookbookQuotaRule interface {
	Check(item *LookbookQuota) []string
}

type LookbookQuotaRequiredNameRule struct {
	Message string
}

var _ LookbookQuotaRule = (*LookbookQuotaRequiredNameRule)(nil)

func (l *LookbookQuotaRequiredNameRule) Check(item *LookbookQuota) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookQuotaScoreRangeRule struct {
	Min float64
	Max float64
}

var _ LookbookQuotaRule = (*LookbookQuotaScoreRangeRule)(nil)

func (l *LookbookQuotaScoreRangeRule) Check(item *LookbookQuota) []string {
	value := item.Score
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, l.Max))
	}
	return problems
}

type LookbookQuotaSourceLengthRule struct {
	MaxLength int
}

var _ LookbookQuotaRule = (*LookbookQuotaSourceLengthRule)(nil)

func (l *LookbookQuotaSourceLengthRule) Check(item *LookbookQuota) []string {
	size := len(item.Source)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookQuotaRequiredSourceRule struct {
	Message string
}

var _ LookbookQuotaRule = (*LookbookQuotaRequiredSourceRule)(nil)

func (l *LookbookQuotaRequiredSourceRule) Check(item *LookbookQuota) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookQuotaAllowedCodeRule struct {
	Allowed []string
}

var _ LookbookQuotaRule = (*LookbookQuotaAllowedCodeRule)(nil)

func (l *LookbookQuotaAllowedCodeRule) Check(item *LookbookQuota) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

type LookbookQuotaRequiredCodeRule struct {
	Message string
}

var _ LookbookQuotaRule = (*LookbookQuotaRequiredCodeRule)(nil)

func (l *LookbookQuotaRequiredCodeRule) Check(item *LookbookQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LookbookQuotaValidator runs every rule of a lookbook quota.
type LookbookQuotaValidator struct {
	Rules []LookbookQuotaRule
}

func (l *LookbookQuotaValidator) Validate(item *LookbookQuota) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LookbookQuotaValidator) RequireValid(item *LookbookQuota) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookQuotaValidator) ValidateAll(items []*LookbookQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookQuotaValidator() *LookbookQuotaValidator {
	return &LookbookQuotaValidator{
		Rules: []LookbookQuotaRule{
			&LookbookQuotaRequiredNameRule{Message: "lookbook quota needs an entry"},
			&LookbookQuotaScoreRangeRule{Min: 8.5, Max: 2994.9},
			&LookbookQuotaSourceLengthRule{MaxLength: 32},
			&LookbookQuotaRequiredSourceRule{Message: "lookbook quota needs a value"},
			&LookbookQuotaAllowedCodeRule{Allowed: []string{}},
			&LookbookQuotaRequiredCodeRule{Message: "lookbook quota needs a value"},
		},
	}
}

// LookbookQuotaStore keeps lookbook quotas by code.
type LookbookQuotaStore interface {
	Find(code string) (*LookbookQuota, bool)
	Save(item *LookbookQuota)
	Remove(code string) bool
	List() []*LookbookQuota
}

// MemoryLookbookQuotaStore keeps records in memory, in the order they were first saved.
type MemoryLookbookQuotaStore struct {
	Items map[string]*LookbookQuota
	Order []string
}

var _ LookbookQuotaStore = (*MemoryLookbookQuotaStore)(nil)

func (m *MemoryLookbookQuotaStore) Find(code string) (*LookbookQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookQuotaStore) Save(item *LookbookQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookQuotaStore) Remove(code string) bool {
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

func (m *MemoryLookbookQuotaStore) List() []*LookbookQuota {
	out := []*LookbookQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookQuotaStore() LookbookQuotaStore {
	return &MemoryLookbookQuotaStore{Items: map[string]*LookbookQuota{}, Order: []string{}}
}

// CachedLookbookQuotaStore serves reads from a short-lived cache in front of another store.
type CachedLookbookQuotaStore struct {
	Inner  LookbookQuotaStore
	Cache  *cache.TTLCache[*LookbookQuota]
	Hits   int
	Misses int
}

var _ LookbookQuotaStore = (*CachedLookbookQuotaStore)(nil)

func (c *CachedLookbookQuotaStore) Find(code string) (*LookbookQuota, bool) {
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

func (c *CachedLookbookQuotaStore) Save(item *LookbookQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookQuotaStore) List() []*LookbookQuota {
	return c.Inner.List()
}

func NewCachedLookbookQuotaStore(inner LookbookQuotaStore, ttl int, clockValue clock.Clock) LookbookQuotaStore {
	return &CachedLookbookQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookQuota](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookQuotaQuery selects lookbook quotas. Empty fields match all.
type LookbookQuotaQuery struct {
	Source   string
	MinScore float64
	Statuses []string
	Limit    int
}

func (l *LookbookQuotaQuery) Matches(item *LookbookQuota) bool {
	if l.Source != "" && text.Normalize(item.Source) != text.Normalize(l.Source) {
		return false
	}
	if item.Score < l.MinScore {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookQuotaQuery) Apply(items []*LookbookQuota) []*LookbookQuota {
	matched := collections.Filter(items, func(candidate *LookbookQuota) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookQuotas(store LookbookQuotaStore, query *LookbookQuotaQuery) []*LookbookQuota {
	return query.Apply(store.List())
}

// LookbookQuotaView how screens and exports show a lookbook quota.
type LookbookQuotaView struct {
	CodeText     string
	Name         string
	Margin       string
	SourceText   string
	QuantityText string
	Score        string
	ShelfCode    string
	StatusLabel  string
}

func ToLookbookQuotaView(item *LookbookQuota) *LookbookQuotaView {
	return &LookbookQuotaView{
		CodeText:     item.Code,
		Name:         item.Name,
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		SourceText:   item.Source,
		QuantityText: strconv.Itoa(item.Quantity),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		ShelfCode:    item.ShelfCode,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLookbookQuotaViews(items []*LookbookQuota) []*LookbookQuotaView {
	views := []*LookbookQuotaView{}
	for _, item := range items {
		views = append(views, ToLookbookQuotaView(item))
	}
	return views
}

func SumLookbookQuotaView(view *LookbookQuotaView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedMargin + float64(parsedQuantity) + parsedScore, nil
}

// LookbookQuotaReport totals of lookbook quotas by source.
type LookbookQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LookbookQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LookbookQuotaReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLookbookQuotaReport(title string, items []*LookbookQuota, clockValue clock.Clock) *LookbookQuotaReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &LookbookQuotaReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// LookbookQuotaService moves lookbook quotas through their life cycle and keeps a journal of what it did.
type LookbookQuotaService struct {
	Store     LookbookQuotaStore
	Validator *LookbookQuotaValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LookbookQuotaService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LookbookQuotaService) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook quota %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LookbookQuotaStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *LookbookQuotaService) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook quota %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LookbookQuotaStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *LookbookQuotaService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLookbookQuotaService(store LookbookQuotaStore, clockValue clock.Clock) *LookbookQuotaService {
	return &LookbookQuotaService{
		Store:     store,
		Validator: DefaultLookbookQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyLookbookQuota names the band a lookbook quota score falls in.
func ClassifyLookbookQuota(score float64) string {
	if score < 53.2 {
		return "high"
	}
	if score < 55.7 {
		return "minimal"
	}
	return "elevated"
}

func LookbookQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// LookbookQuotaBudgetFit counts how many amounts fit in a budget of 45324.0, in order.
func LookbookQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 45324.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
