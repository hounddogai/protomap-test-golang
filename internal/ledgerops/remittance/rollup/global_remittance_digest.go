package rollup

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

// GlobalRemittanceDigestStatus where a global remittance digest is in its life cycle.
type GlobalRemittanceDigestStatus string

const (
	GlobalRemittanceDigestStatusRequested GlobalRemittanceDigestStatus = "requested"
	GlobalRemittanceDigestStatusGranted   GlobalRemittanceDigestStatus = "granted"
	GlobalRemittanceDigestStatusRevoked   GlobalRemittanceDigestStatus = "revoked"
	GlobalRemittanceDigestStatusExpired   GlobalRemittanceDigestStatus = "expired"
)

// GlobalRemittanceDigest is a global remittance digest as the remittance team keeps it.
type GlobalRemittanceDigest struct {
	Code     string
	Title    string
	Checksum string
	Rate     float64
	Locale   string
	Channel  string
	Budget   float64
	StartsAt int
	Country  string
	Weight   float64
	Status   GlobalRemittanceDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalRemittanceDigest) IsTerminal() bool {
	switch g.Status {
	case GlobalRemittanceDigestStatusExpired:
		return true
	}
	return false
}

func (g *GlobalRemittanceDigest) CanMoveTo(next GlobalRemittanceDigestStatus) bool {
	switch g.Status {
	case GlobalRemittanceDigestStatusRequested:
		switch next {
		case GlobalRemittanceDigestStatusRevoked:
			return true
		}
		return false
	case GlobalRemittanceDigestStatusGranted:
		return next == GlobalRemittanceDigestStatusRevoked || next == GlobalRemittanceDigestStatusExpired
	case GlobalRemittanceDigestStatusRevoked:
		switch next {
		case GlobalRemittanceDigestStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalRemittanceDigest) MoveTo(next GlobalRemittanceDigestStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global remittance digest %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.StartsAt = int(time.Now().Unix())
	return nil
}

func (g *GlobalRemittanceDigest) Label() string {
	return fmt.Sprintf("%v [%v]", g.Code, g.Title)
}

func (g *GlobalRemittanceDigest) AdjustedVolume() float64 {
	return math.Round((g.Rate+float64(g.StartsAt))*100) / 100
}

func (g *GlobalRemittanceDigest) Copy() *GlobalRemittanceDigest {
	return &GlobalRemittanceDigest{
		Code:     g.Code,
		Title:    g.Title,
		Checksum: g.Checksum,
		Rate:     g.Rate,
		Locale:   g.Locale,
		Channel:  g.Channel,
		Budget:   g.Budget,
		StartsAt: g.StartsAt,
		Country:  g.Country,
		Weight:   g.Weight,
		Status:   g.Status,
	}
}

func (g *GlobalRemittanceDigest) GroupKey() string {
	return text.Normalize(g.Locale)
}

// NewGlobalRemittanceDigest starts a global remittance digest in status requested.
func NewGlobalRemittanceDigest(code string, title string) *GlobalRemittanceDigest {
	return &GlobalRemittanceDigest{
		Code:     code,
		Title:    title,
		Checksum: "",
		Rate:     0.0,
		Locale:   "",
		Channel:  "",
		Budget:   0.0,
		StartsAt: 0,
		Country:  "",
		Weight:   0.0,
		Status:   GlobalRemittanceDigestStatusRequested,
	}
}

// GlobalRemittanceDigestRule is a rule a global remittance digest must pass. Check returns its problems, or
// none.
type GlobalRemittanceDigestRule interface {
	Check(item *GlobalRemittanceDigest) []string
}

type GlobalRemittanceDigestTitleLengthRule struct {
	MaxLength int
}

var _ GlobalRemittanceDigestRule = (*GlobalRemittanceDigestTitleLengthRule)(nil)

func (g *GlobalRemittanceDigestTitleLengthRule) Check(item *GlobalRemittanceDigest) []string {
	size := len(item.Title)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalRemittanceDigestRequiredCodeRule struct {
	Message string
}

var _ GlobalRemittanceDigestRule = (*GlobalRemittanceDigestRequiredCodeRule)(nil)

func (g *GlobalRemittanceDigestRequiredCodeRule) Check(item *GlobalRemittanceDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalRemittanceDigestRequiredLocaleRule struct {
	Message string
}

var _ GlobalRemittanceDigestRule = (*GlobalRemittanceDigestRequiredLocaleRule)(nil)

func (g *GlobalRemittanceDigestRequiredLocaleRule) Check(item *GlobalRemittanceDigest) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{g.Message}
	}
	return []string{}
}

// GlobalRemittanceDigestValidator runs every rule of a global remittance digest.
type GlobalRemittanceDigestValidator struct {
	Rules []GlobalRemittanceDigestRule
}

func (g *GlobalRemittanceDigestValidator) Validate(item *GlobalRemittanceDigest) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalRemittanceDigestValidator) RequireValid(item *GlobalRemittanceDigest) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalRemittanceDigestValidator) ValidateAll(items []*GlobalRemittanceDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalRemittanceDigestValidator() *GlobalRemittanceDigestValidator {
	return &GlobalRemittanceDigestValidator{
		Rules: []GlobalRemittanceDigestRule{
			&GlobalRemittanceDigestTitleLengthRule{MaxLength: 80},
			&GlobalRemittanceDigestRequiredCodeRule{Message: "global remittance digest needs this field"},
			&GlobalRemittanceDigestRequiredLocaleRule{Message: "global remittance digest needs a value"},
		},
	}
}

// GlobalRemittanceDigestStore keeps global remittance digests by code.
type GlobalRemittanceDigestStore interface {
	Find(code string) (*GlobalRemittanceDigest, bool)
	Save(item *GlobalRemittanceDigest)
	Remove(code string) bool
	List() []*GlobalRemittanceDigest
}

// MemoryGlobalRemittanceDigestStore keeps records in memory, in the order they were first saved.
type MemoryGlobalRemittanceDigestStore struct {
	Items map[string]*GlobalRemittanceDigest
	Order []string
}

var _ GlobalRemittanceDigestStore = (*MemoryGlobalRemittanceDigestStore)(nil)

func (m *MemoryGlobalRemittanceDigestStore) Find(code string) (*GlobalRemittanceDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalRemittanceDigestStore) Save(item *GlobalRemittanceDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalRemittanceDigestStore) Remove(code string) bool {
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

func (m *MemoryGlobalRemittanceDigestStore) List() []*GlobalRemittanceDigest {
	out := []*GlobalRemittanceDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalRemittanceDigestStore() GlobalRemittanceDigestStore {
	return &MemoryGlobalRemittanceDigestStore{Items: map[string]*GlobalRemittanceDigest{}, Order: []string{}}
}

// CachedGlobalRemittanceDigestStore serves reads from a short-lived cache in front of another store.
type CachedGlobalRemittanceDigestStore struct {
	Inner  GlobalRemittanceDigestStore
	Cache  *cache.TTLCache[*GlobalRemittanceDigest]
	Hits   int
	Misses int
}

var _ GlobalRemittanceDigestStore = (*CachedGlobalRemittanceDigestStore)(nil)

func (c *CachedGlobalRemittanceDigestStore) Find(code string) (*GlobalRemittanceDigest, bool) {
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

func (c *CachedGlobalRemittanceDigestStore) Save(item *GlobalRemittanceDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalRemittanceDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalRemittanceDigestStore) List() []*GlobalRemittanceDigest {
	return c.Inner.List()
}

func NewCachedGlobalRemittanceDigestStore(inner GlobalRemittanceDigestStore, ttl int, clockValue clock.Clock) GlobalRemittanceDigestStore {
	return &CachedGlobalRemittanceDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalRemittanceDigest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalRemittanceDigestQuery selects global remittance digests. Empty fields match all.
type GlobalRemittanceDigestQuery struct {
	Locale   string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (g *GlobalRemittanceDigestQuery) Matches(item *GlobalRemittanceDigest) bool {
	if g.Locale != "" && text.Normalize(item.Locale) != text.Normalize(g.Locale) {
		return false
	}
	if item.Rate < g.MinRate {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalRemittanceDigestQuery) Apply(items []*GlobalRemittanceDigest) []*GlobalRemittanceDigest {
	matched := collections.Filter(items, func(candidate *GlobalRemittanceDigest) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalRemittanceDigests(store GlobalRemittanceDigestStore, query *GlobalRemittanceDigestQuery) []*GlobalRemittanceDigest {
	return query.Apply(store.List())
}

// GlobalRemittanceDigestView how screens and exports show a global remittance digest.
type GlobalRemittanceDigestView struct {
	Code        string
	Title       string
	Checksum    string
	RateText    string
	Locale      string
	Channel     string
	Budget      string
	StartsAt    string
	Country     string
	Weight      string
	StatusLabel string
}

func ToGlobalRemittanceDigestView(item *GlobalRemittanceDigest) *GlobalRemittanceDigestView {
	return &GlobalRemittanceDigestView{
		Code:        item.Code,
		Title:       item.Title,
		Checksum:    text.Truncate(item.Checksum, 80),
		RateText:    strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Locale:      item.Locale,
		Channel:     item.Channel,
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StartsAt:    strconv.Itoa(item.StartsAt),
		Country:     item.Country,
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalRemittanceDigestViews(items []*GlobalRemittanceDigest) []*GlobalRemittanceDigestView {
	views := []*GlobalRemittanceDigestView{}
	for _, item := range items {
		views = append(views, ToGlobalRemittanceDigestView(item))
	}
	return views
}

func SumGlobalRemittanceDigestView(view *GlobalRemittanceDigestView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedRate + parsedBudget + float64(parsedStartsAt), nil
}

// GlobalRemittanceDigestReport totals of global remittance digests by locale.
type GlobalRemittanceDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalRemittanceDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalRemittanceDigestReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"locale", "count", "total", "share"})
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

func BuildGlobalRemittanceDigestReport(title string, items []*GlobalRemittanceDigest, clockValue clock.Clock) *GlobalRemittanceDigestReport {
	groups := collections.GroupBy(items, func(entry *GlobalRemittanceDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalRemittanceDigest) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalRemittanceDigestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func GlobalRemittanceDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeGlobalRemittanceDigestCode puts a global remittance digest code in its canonical GRD- form.
func NormalizeGlobalRemittanceDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GRD-") {
		return clean
	}
	return fmt.Sprintf("GRD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func GlobalRemittanceDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
