package preference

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

// PrimaryClickReserveWindowStatus where a primary click reserve window is in its life cycle.
type PrimaryClickReserveWindowStatus string

const (
	PrimaryClickReserveWindowStatusIdle     PrimaryClickReserveWindowStatus = "idle"
	PrimaryClickReserveWindowStatusWarming  PrimaryClickReserveWindowStatus = "warming"
	PrimaryClickReserveWindowStatusReady    PrimaryClickReserveWindowStatus = "ready"
	PrimaryClickReserveWindowStatusDraining PrimaryClickReserveWindowStatus = "draining"
	PrimaryClickReserveWindowStatusStopped  PrimaryClickReserveWindowStatus = "stopped"
)

// PrimaryClickReserveWindow is a primary click reserve window as the click reserve team keeps it.
type PrimaryClickReserveWindow struct {
	Code      string
	Label     string
	Checksum  string
	Threshold float64
	Title     string
	Status    PrimaryClickReserveWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryClickReserveWindow) IsTerminal() bool {
	switch p.Status {
	case PrimaryClickReserveWindowStatusStopped:
		return true
	}
	return false
}

func (p *PrimaryClickReserveWindow) CanMoveTo(next PrimaryClickReserveWindowStatus) bool {
	switch p.Status {
	case PrimaryClickReserveWindowStatusIdle:
		switch next {
		case PrimaryClickReserveWindowStatusStopped:
			return true
		}
		return false
	case PrimaryClickReserveWindowStatusWarming:
		switch next {
		case PrimaryClickReserveWindowStatusDraining:
			return true
		}
		return false
	case PrimaryClickReserveWindowStatusReady:
		return next == PrimaryClickReserveWindowStatusDraining || next == PrimaryClickReserveWindowStatusStopped
	case PrimaryClickReserveWindowStatusDraining:
		return next == PrimaryClickReserveWindowStatusStopped
	}
	return false
}

func (p *PrimaryClickReserveWindow) MoveTo(next PrimaryClickReserveWindowStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary click reserve window %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryClickReserveWindow) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PrimaryClickReserveWindow) MeasuredValue() float64 {
	return p.Threshold
}

func (p *PrimaryClickReserveWindow) Copy() *PrimaryClickReserveWindow {
	return &PrimaryClickReserveWindow{
		Code:      p.Code,
		Label:     p.Label,
		Checksum:  p.Checksum,
		Threshold: p.Threshold,
		Title:     p.Title,
		Status:    p.Status,
	}
}

func (p *PrimaryClickReserveWindow) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPrimaryClickReserveWindow starts a primary click reserve window in status idle.
func NewPrimaryClickReserveWindow(code string, label string) *PrimaryClickReserveWindow {
	return &PrimaryClickReserveWindow{
		Code:      code,
		Label:     label,
		Checksum:  "",
		Threshold: 0.0,
		Title:     "",
		Status:    PrimaryClickReserveWindowStatusIdle,
	}
}

// PrimaryClickReserveWindowRule is a rule a primary click reserve window must pass. Check returns its
// problems, or none.
type PrimaryClickReserveWindowRule interface {
	Check(item *PrimaryClickReserveWindow) []string
}

type PrimaryClickReserveWindowCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryClickReserveWindowRule = (*PrimaryClickReserveWindowCodeLengthRule)(nil)

func (p *PrimaryClickReserveWindowCodeLengthRule) Check(item *PrimaryClickReserveWindow) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryClickReserveWindowRequiredTitleRule struct {
	Message string
}

var _ PrimaryClickReserveWindowRule = (*PrimaryClickReserveWindowRequiredTitleRule)(nil)

func (p *PrimaryClickReserveWindowRequiredTitleRule) Check(item *PrimaryClickReserveWindow) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryClickReserveWindowRequiredCodeRule struct {
	Message string
}

var _ PrimaryClickReserveWindowRule = (*PrimaryClickReserveWindowRequiredCodeRule)(nil)

func (p *PrimaryClickReserveWindowRequiredCodeRule) Check(item *PrimaryClickReserveWindow) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryClickReserveWindowAllowedLabelRule struct {
	Allowed []string
}

var _ PrimaryClickReserveWindowRule = (*PrimaryClickReserveWindowAllowedLabelRule)(nil)

func (p *PrimaryClickReserveWindowAllowedLabelRule) Check(item *PrimaryClickReserveWindow) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is blocked", item.Label)}
	}
	return []string{}
}

type PrimaryClickReserveWindowRequiredLabelRule struct {
	Message string
}

var _ PrimaryClickReserveWindowRule = (*PrimaryClickReserveWindowRequiredLabelRule)(nil)

func (p *PrimaryClickReserveWindowRequiredLabelRule) Check(item *PrimaryClickReserveWindow) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PrimaryClickReserveWindowValidator runs every rule of a primary click reserve window.
type PrimaryClickReserveWindowValidator struct {
	Rules []PrimaryClickReserveWindowRule
}

func (p *PrimaryClickReserveWindowValidator) Validate(item *PrimaryClickReserveWindow) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PrimaryClickReserveWindowValidator) RequireValid(item *PrimaryClickReserveWindow) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryClickReserveWindowValidator) ValidateAll(items []*PrimaryClickReserveWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryClickReserveWindowValidator() *PrimaryClickReserveWindowValidator {
	return &PrimaryClickReserveWindowValidator{
		Rules: []PrimaryClickReserveWindowRule{
			&PrimaryClickReserveWindowCodeLengthRule{MaxLength: 3600},
			&PrimaryClickReserveWindowRequiredTitleRule{Message: "primary click reserve window needs a value"},
			&PrimaryClickReserveWindowRequiredCodeRule{Message: "primary click reserve window needs a value"},
			&PrimaryClickReserveWindowAllowedLabelRule{Allowed: []string{}},
			&PrimaryClickReserveWindowRequiredLabelRule{
				Message: "primary click reserve window needs this field",
			},
		},
	}
}

// PrimaryClickReserveWindowStore keeps primary click reserve windows by code.
type PrimaryClickReserveWindowStore interface {
	Find(code string) (*PrimaryClickReserveWindow, bool)
	Save(item *PrimaryClickReserveWindow)
	Remove(code string) bool
	List() []*PrimaryClickReserveWindow
}

// MemoryPrimaryClickReserveWindowStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryClickReserveWindowStore struct {
	Items map[string]*PrimaryClickReserveWindow
	Order []string
}

var _ PrimaryClickReserveWindowStore = (*MemoryPrimaryClickReserveWindowStore)(nil)

func (m *MemoryPrimaryClickReserveWindowStore) Find(code string) (*PrimaryClickReserveWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryClickReserveWindowStore) Save(item *PrimaryClickReserveWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryClickReserveWindowStore) Remove(code string) bool {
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

func (m *MemoryPrimaryClickReserveWindowStore) List() []*PrimaryClickReserveWindow {
	out := []*PrimaryClickReserveWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryClickReserveWindowStore() PrimaryClickReserveWindowStore {
	return &MemoryPrimaryClickReserveWindowStore{
		Items: map[string]*PrimaryClickReserveWindow{},
		Order: []string{},
	}
}

// CachedPrimaryClickReserveWindowStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryClickReserveWindowStore struct {
	Inner  PrimaryClickReserveWindowStore
	Cache  *cache.TTLCache[*PrimaryClickReserveWindow]
	Hits   int
	Misses int
}

var _ PrimaryClickReserveWindowStore = (*CachedPrimaryClickReserveWindowStore)(nil)

func (c *CachedPrimaryClickReserveWindowStore) Find(code string) (*PrimaryClickReserveWindow, bool) {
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

func (c *CachedPrimaryClickReserveWindowStore) Save(item *PrimaryClickReserveWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryClickReserveWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryClickReserveWindowStore) List() []*PrimaryClickReserveWindow {
	return c.Inner.List()
}

func NewCachedPrimaryClickReserveWindowStore(inner PrimaryClickReserveWindowStore, ttl int, clockValue clock.Clock) PrimaryClickReserveWindowStore {
	return &CachedPrimaryClickReserveWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryClickReserveWindow](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryClickReserveWindowQuery selects primary click reserve windows. Empty fields match all.
type PrimaryClickReserveWindowQuery struct {
	Label        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (p *PrimaryClickReserveWindowQuery) Matches(item *PrimaryClickReserveWindow) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Threshold < p.MinThreshold {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryClickReserveWindowQuery) Apply(items []*PrimaryClickReserveWindow) []*PrimaryClickReserveWindow {
	matched := collections.Filter(items, func(candidate *PrimaryClickReserveWindow) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryClickReserveWindows(store PrimaryClickReserveWindowStore, query *PrimaryClickReserveWindowQuery) []*PrimaryClickReserveWindow {
	return query.Apply(store.List())
}

// PrimaryClickReserveWindowReport totals of primary click reserve windows by label.
type PrimaryClickReserveWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryClickReserveWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryClickReserveWindowReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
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

func BuildPrimaryClickReserveWindowReport(title string, items []*PrimaryClickReserveWindow, clockValue clock.Clock) *PrimaryClickReserveWindowReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &PrimaryClickReserveWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func PrimaryClickReserveWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.11
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyPrimaryClickReserveWindow names the band a primary click reserve window score falls in.
func ClassifyPrimaryClickReserveWindow(score float64) string {
	if score < 30.4 {
		return "watch"
	}
	if score < 52.7 {
		return "medium"
	}
	if score < 67.5 {
		return "high"
	}
	if score < 91.0 {
		return "minimal"
	}
	return "critical"
}

func PrimaryClickReserveWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

func MergePrimaryClickReserveWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
