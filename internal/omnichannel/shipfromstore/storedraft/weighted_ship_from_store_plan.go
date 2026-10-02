package storedraft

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

// WeightedShipFromStorePlanStatus where a weighted ship from store plan is in its life cycle.
type WeightedShipFromStorePlanStatus string

const (
	WeightedShipFromStorePlanStatusRequested WeightedShipFromStorePlanStatus = "requested"
	WeightedShipFromStorePlanStatusGranted   WeightedShipFromStorePlanStatus = "granted"
	WeightedShipFromStorePlanStatusRevoked   WeightedShipFromStorePlanStatus = "revoked"
	WeightedShipFromStorePlanStatusExpired   WeightedShipFromStorePlanStatus = "expired"
)

// WeightedShipFromStorePlan is a weighted ship from store plan. Its code is unique within a tenant.
type WeightedShipFromStorePlan struct {
	Code      string
	Label     string
	Region    string
	Minimum   float64
	ShelfCode string
	Sequence  int
	Summary   string
	Visible   bool
	Phone     string
	Status    WeightedShipFromStorePlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedShipFromStorePlan) IsTerminal() bool {
	switch w.Status {
	case WeightedShipFromStorePlanStatusExpired:
		return true
	}
	return false
}

func (w *WeightedShipFromStorePlan) CanMoveTo(next WeightedShipFromStorePlanStatus) bool {
	switch w.Status {
	case WeightedShipFromStorePlanStatusRequested:
		switch next {
		case WeightedShipFromStorePlanStatusExpired:
			return true
		}
		return false
	case WeightedShipFromStorePlanStatusGranted:
		switch next {
		case WeightedShipFromStorePlanStatusRevoked:
			return true
		}
		return false
	case WeightedShipFromStorePlanStatusRevoked:
		switch next {
		case WeightedShipFromStorePlanStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedShipFromStorePlan) MoveTo(next WeightedShipFromStorePlanStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted ship from store plan %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedShipFromStorePlan) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Label)
}

func (w *WeightedShipFromStorePlan) NetVolume() float64 {
	return math.Round((w.Minimum-float64(w.Sequence))*100) / 100
}

func (w *WeightedShipFromStorePlan) Copy() *WeightedShipFromStorePlan {
	return &WeightedShipFromStorePlan{
		Code:      w.Code,
		Label:     w.Label,
		Region:    w.Region,
		Minimum:   w.Minimum,
		ShelfCode: w.ShelfCode,
		Sequence:  w.Sequence,
		Summary:   w.Summary,
		Visible:   w.Visible,
		Phone:     w.Phone,
		Status:    w.Status,
	}
}

func (w *WeightedShipFromStorePlan) GroupKey() string {
	return text.Normalize(w.Region)
}

// NewWeightedShipFromStorePlan starts a weighted ship from store plan in status requested.
func NewWeightedShipFromStorePlan(code string, label string) *WeightedShipFromStorePlan {
	return &WeightedShipFromStorePlan{
		Code:      code,
		Label:     label,
		Region:    "",
		Minimum:   0.0,
		ShelfCode: "",
		Sequence:  0,
		Summary:   "",
		Visible:   false,
		Phone:     "",
		Status:    WeightedShipFromStorePlanStatusRequested,
	}
}

// WeightedShipFromStorePlanRule is a rule a weighted ship from store plan must pass. Check returns its
// problems, or none.
type WeightedShipFromStorePlanRule interface {
	Check(item *WeightedShipFromStorePlan) []string
}

type WeightedShipFromStorePlanRegionLengthRule struct {
	MaxLength int
}

var _ WeightedShipFromStorePlanRule = (*WeightedShipFromStorePlanRegionLengthRule)(nil)

func (w *WeightedShipFromStorePlanRegionLengthRule) Check(item *WeightedShipFromStorePlan) []string {
	size := len(item.Region)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedShipFromStorePlanRequiredShelfCodeRule struct {
	Message string
}

var _ WeightedShipFromStorePlanRule = (*WeightedShipFromStorePlanRequiredShelfCodeRule)(nil)

func (w *WeightedShipFromStorePlanRequiredShelfCodeRule) Check(item *WeightedShipFromStorePlan) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedShipFromStorePlanLabelLengthRule struct {
	MaxLength int
}

var _ WeightedShipFromStorePlanRule = (*WeightedShipFromStorePlanLabelLengthRule)(nil)

func (w *WeightedShipFromStorePlanLabelLengthRule) Check(item *WeightedShipFromStorePlan) []string {
	size := len(item.Label)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedShipFromStorePlanSequenceRangeRule struct {
	Min int
	Max int
}

var _ WeightedShipFromStorePlanRule = (*WeightedShipFromStorePlanSequenceRangeRule)(nil)

func (w *WeightedShipFromStorePlanSequenceRangeRule) Check(item *WeightedShipFromStorePlan) []string {
	value := item.Sequence
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedShipFromStorePlanRequiredCodeRule struct {
	Message string
}

var _ WeightedShipFromStorePlanRule = (*WeightedShipFromStorePlanRequiredCodeRule)(nil)

func (w *WeightedShipFromStorePlanRequiredCodeRule) Check(item *WeightedShipFromStorePlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedShipFromStorePlanRequiredRegionRule struct {
	Message string
}

var _ WeightedShipFromStorePlanRule = (*WeightedShipFromStorePlanRequiredRegionRule)(nil)

func (w *WeightedShipFromStorePlanRequiredRegionRule) Check(item *WeightedShipFromStorePlan) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WeightedShipFromStorePlanValidator runs every rule of a weighted ship from store plan.
type WeightedShipFromStorePlanValidator struct {
	Rules []WeightedShipFromStorePlanRule
}

func (w *WeightedShipFromStorePlanValidator) Validate(item *WeightedShipFromStorePlan) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedShipFromStorePlanValidator) RequireValid(item *WeightedShipFromStorePlan) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedShipFromStorePlanValidator) ValidateAll(items []*WeightedShipFromStorePlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedShipFromStorePlanValidator() *WeightedShipFromStorePlanValidator {
	return &WeightedShipFromStorePlanValidator{
		Rules: []WeightedShipFromStorePlanRule{
			&WeightedShipFromStorePlanRegionLengthRule{MaxLength: 86400},
			&WeightedShipFromStorePlanRequiredShelfCodeRule{
				Message: "weighted ship from store plan needs an entry",
			},
			&WeightedShipFromStorePlanLabelLengthRule{MaxLength: 80},
			&WeightedShipFromStorePlanSequenceRangeRule{Min: 16, Max: 120},
			&WeightedShipFromStorePlanRequiredCodeRule{Message: "weighted ship from store plan needs a value"},
			&WeightedShipFromStorePlanRequiredRegionRule{
				Message: "weighted ship from store plan needs an entry",
			},
		},
	}
}

// WeightedShipFromStorePlanStore keeps weighted ship from store plans by code.
type WeightedShipFromStorePlanStore interface {
	Find(code string) (*WeightedShipFromStorePlan, bool)
	Save(item *WeightedShipFromStorePlan)
	Remove(code string) bool
	List() []*WeightedShipFromStorePlan
}

// MemoryWeightedShipFromStorePlanStore keeps records in memory, in the order they were first saved.
type MemoryWeightedShipFromStorePlanStore struct {
	Items map[string]*WeightedShipFromStorePlan
	Order []string
}

var _ WeightedShipFromStorePlanStore = (*MemoryWeightedShipFromStorePlanStore)(nil)

func (m *MemoryWeightedShipFromStorePlanStore) Find(code string) (*WeightedShipFromStorePlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedShipFromStorePlanStore) Save(item *WeightedShipFromStorePlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedShipFromStorePlanStore) Remove(code string) bool {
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

func (m *MemoryWeightedShipFromStorePlanStore) List() []*WeightedShipFromStorePlan {
	out := []*WeightedShipFromStorePlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedShipFromStorePlanStore() WeightedShipFromStorePlanStore {
	return &MemoryWeightedShipFromStorePlanStore{
		Items: map[string]*WeightedShipFromStorePlan{},
		Order: []string{},
	}
}

// CachedWeightedShipFromStorePlanStore serves reads from a short-lived cache in front of another store.
type CachedWeightedShipFromStorePlanStore struct {
	Inner  WeightedShipFromStorePlanStore
	Cache  *cache.TTLCache[*WeightedShipFromStorePlan]
	Hits   int
	Misses int
}

var _ WeightedShipFromStorePlanStore = (*CachedWeightedShipFromStorePlanStore)(nil)

func (c *CachedWeightedShipFromStorePlanStore) Find(code string) (*WeightedShipFromStorePlan, bool) {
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

func (c *CachedWeightedShipFromStorePlanStore) Save(item *WeightedShipFromStorePlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedShipFromStorePlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedShipFromStorePlanStore) List() []*WeightedShipFromStorePlan {
	return c.Inner.List()
}

func NewCachedWeightedShipFromStorePlanStore(inner WeightedShipFromStorePlanStore, ttl int, clockValue clock.Clock) WeightedShipFromStorePlanStore {
	return &CachedWeightedShipFromStorePlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedShipFromStorePlan](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedShipFromStorePlanQuery selects weighted ship from store plans. Empty fields match all.
type WeightedShipFromStorePlanQuery struct {
	Region     string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (w *WeightedShipFromStorePlanQuery) Matches(item *WeightedShipFromStorePlan) bool {
	if w.Region != "" && text.Normalize(item.Region) != text.Normalize(w.Region) {
		return false
	}
	if item.Minimum < w.MinMinimum {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedShipFromStorePlanQuery) Apply(items []*WeightedShipFromStorePlan) []*WeightedShipFromStorePlan {
	matched := collections.Filter(items, func(candidate *WeightedShipFromStorePlan) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedShipFromStorePlans(store WeightedShipFromStorePlanStore, query *WeightedShipFromStorePlanQuery) []*WeightedShipFromStorePlan {
	return query.Apply(store.List())
}

// WeightedShipFromStorePlanView how screens and exports show a weighted ship from store plan.
type WeightedShipFromStorePlanView struct {
	Code         string
	LabelText    string
	Region       string
	Minimum      string
	ShelfCode    string
	SequenceText string
	Summary      string
	Visible      string
	Phone        string
	StatusLabel  string
}

func ToWeightedShipFromStorePlanView(item *WeightedShipFromStorePlan) *WeightedShipFromStorePlanView {
	return &WeightedShipFromStorePlanView{
		Code:         item.Code,
		LabelText:    text.Truncate(item.Label, 80),
		Region:       item.Region,
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		ShelfCode:    item.ShelfCode,
		SequenceText: strconv.Itoa(item.Sequence),
		Summary:      item.Summary,
		Visible:      fmt.Sprintf("%v", item.Visible),
		Phone:        text.Truncate(item.Phone, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedShipFromStorePlanViews(items []*WeightedShipFromStorePlan) []*WeightedShipFromStorePlanView {
	views := []*WeightedShipFromStorePlanView{}
	for _, item := range items {
		views = append(views, ToWeightedShipFromStorePlanView(item))
	}
	return views
}

func SumWeightedShipFromStorePlanView(view *WeightedShipFromStorePlanView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return parsedMinimum + float64(parsedSequence), nil
}

// WeightedShipFromStorePlanReport totals of weighted ship from store plans by region.
type WeightedShipFromStorePlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedShipFromStorePlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedShipFromStorePlanReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedShipFromStorePlanReport(title string, items []*WeightedShipFromStorePlan, clockValue clock.Clock) *WeightedShipFromStorePlanReport {
	groups := collections.GroupBy(items, func(entry *WeightedShipFromStorePlan) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedShipFromStorePlan) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedShipFromStorePlanReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeWeightedShipFromStorePlanCode puts a weighted ship from store plan code in its canonical WSFSP-
// form.
func NormalizeWeightedShipFromStorePlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WSFSP-") {
		return clean
	}
	return fmt.Sprintf("WSFSP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func WeightedShipFromStorePlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.31
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
