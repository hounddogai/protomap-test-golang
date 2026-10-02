package bundle

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedTemplateStatus where a catalog feed template is in its life cycle.
type CatalogFeedTemplateStatus string

const (
	CatalogFeedTemplateStatusOpen     CatalogFeedTemplateStatus = "open"
	CatalogFeedTemplateStatusInReview CatalogFeedTemplateStatus = "in_review"
	CatalogFeedTemplateStatusResolved CatalogFeedTemplateStatus = "resolved"
	CatalogFeedTemplateStatusReopened CatalogFeedTemplateStatus = "reopened"
	CatalogFeedTemplateStatusArchived CatalogFeedTemplateStatus = "archived"
)

// CatalogFeedTemplate is a catalog feed template as the catalog feed team keeps it.
type CatalogFeedTemplate struct {
	Code       string
	Name       string
	WindowDays int
	Attempts   int
	OwnerID    string
	Summary    string
	CreatedAt  int
	Minimum    float64
	Status     CatalogFeedTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedTemplate) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedTemplateStatusArchived:
		return true
	}
	return false
}

func (c *CatalogFeedTemplate) CanMoveTo(next CatalogFeedTemplateStatus) bool {
	switch c.Status {
	case CatalogFeedTemplateStatusOpen:
		switch next {
		case CatalogFeedTemplateStatusReopened:
			return true
		}
		return false
	case CatalogFeedTemplateStatusInReview:
		switch next {
		case CatalogFeedTemplateStatusReopened:
			return true
		}
		return false
	case CatalogFeedTemplateStatusResolved:
		return next == CatalogFeedTemplateStatusReopened || next == CatalogFeedTemplateStatusArchived
	case CatalogFeedTemplateStatusReopened:
		switch next {
		case CatalogFeedTemplateStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *CatalogFeedTemplate) MoveTo(next CatalogFeedTemplateStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed template %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	return nil
}

func (c *CatalogFeedTemplate) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Name)
}

func (c *CatalogFeedTemplate) WeightedTotal() float64 {
	return math.Round((float64(c.WindowDays)+float64(c.CreatedAt))*100) / 100
}

func (c *CatalogFeedTemplate) Copy() *CatalogFeedTemplate {
	return &CatalogFeedTemplate{
		Code:       c.Code,
		Name:       c.Name,
		WindowDays: c.WindowDays,
		Attempts:   c.Attempts,
		OwnerID:    c.OwnerID,
		Summary:    c.Summary,
		CreatedAt:  c.CreatedAt,
		Minimum:    c.Minimum,
		Status:     c.Status,
	}
}

func (c *CatalogFeedTemplate) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCatalogFeedTemplate starts a catalog feed template in status open.
func NewCatalogFeedTemplate(code string, name string) *CatalogFeedTemplate {
	return &CatalogFeedTemplate{
		Code:       code,
		Name:       name,
		WindowDays: 0,
		Attempts:   0,
		OwnerID:    "",
		Summary:    "",
		CreatedAt:  0,
		Minimum:    0.0,
		Status:     CatalogFeedTemplateStatusOpen,
	}
}

// CatalogFeedTemplateModifier is one step of the catalog feed template calculation.
type CatalogFeedTemplateModifier interface {
	Describe() string
	Adjust(item *CatalogFeedTemplate, value float64) float64
}

type NameCatalogFeedTemplateAdjuster struct {
	Factors map[string]float64
}

var _ CatalogFeedTemplateModifier = (*NameCatalogFeedTemplateAdjuster)(nil)

func (n *NameCatalogFeedTemplateAdjuster) Describe() string {
	return "by name"
}

func (n *NameCatalogFeedTemplateAdjuster) Adjust(item *CatalogFeedTemplate, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapCatalogFeedTemplateAdjuster struct {
	Cap float64
}

var _ CatalogFeedTemplateModifier = (*CapCatalogFeedTemplateAdjuster)(nil)

func (c *CapCatalogFeedTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCatalogFeedTemplateAdjuster) Adjust(item *CatalogFeedTemplate, value float64) float64 {
	return min(value, c.Cap)
}

type PercentCatalogFeedTemplateAdjuster struct {
	Percent float64
}

var _ CatalogFeedTemplateModifier = (*PercentCatalogFeedTemplateAdjuster)(nil)

func (p *PercentCatalogFeedTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCatalogFeedTemplateAdjuster) Adjust(item *CatalogFeedTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredCatalogFeedTemplateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CatalogFeedTemplateModifier = (*TieredCatalogFeedTemplateAdjuster)(nil)

func (tcfta *TieredCatalogFeedTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcfta.Bounds))
}

func (tcfta *TieredCatalogFeedTemplateAdjuster) Adjust(item *CatalogFeedTemplate, value float64) float64 {
	for index := range len(tcfta.Bounds) {
		if value <= tcfta.Bounds[index] && index < len(tcfta.Rates) {
			return value * tcfta.Rates[index]
		}
	}
	return value
}

// CatalogFeedTemplateEngine runs the catalog feed template steps in order and keeps a trace of each.
type CatalogFeedTemplateEngine struct {
	Steps   []CatalogFeedTemplateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedTemplateEngine) Compute(item *CatalogFeedTemplate) float64 {
	current := item.WeightedTotal()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CatalogFeedTemplateEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedTemplateEngine) EvaluateAll(items []*CatalogFeedTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCatalogFeedTemplateEngine() *CatalogFeedTemplateEngine {
	return &CatalogFeedTemplateEngine{
		Steps: []CatalogFeedTemplateModifier{
			&NameCatalogFeedTemplateAdjuster{Factors: map[string]float64{"retail": 1.17}},
			&CapCatalogFeedTemplateAdjuster{Cap: 19448.0},
			&PercentCatalogFeedTemplateAdjuster{Percent: -1.2},
			&TieredCatalogFeedTemplateAdjuster{
				Bounds: []float64{1674.0, 1845.0, 9999.0},
				Rates:  []float64{0.86, 1.06, 0.84},
			},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 24553.0,
	}
}

// CatalogFeedTemplateView how screens and exports show a catalog feed template.
type CatalogFeedTemplateView struct {
	Code         string
	NameText     string
	WindowDays   string
	AttemptsText string
	OwnerID      string
	Summary      string
	CreatedAt    string
	Minimum      string
	StatusLabel  string
}

func ToCatalogFeedTemplateView(item *CatalogFeedTemplate) *CatalogFeedTemplateView {
	return &CatalogFeedTemplateView{
		Code:         item.Code,
		NameText:     item.Name,
		WindowDays:   strconv.Itoa(item.WindowDays),
		AttemptsText: strconv.Itoa(item.Attempts),
		OwnerID:      item.OwnerID,
		Summary:      item.Summary,
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCatalogFeedTemplateViews(items []*CatalogFeedTemplate) []*CatalogFeedTemplateView {
	views := []*CatalogFeedTemplateView{}
	for _, item := range items {
		views = append(views, ToCatalogFeedTemplateView(item))
	}
	return views
}

func SumCatalogFeedTemplateView(view *CatalogFeedTemplateView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedAttempts) + float64(parsedCreatedAt), nil
}

// CatalogFeedTemplateReport totals of catalog feed templates by name.
type CatalogFeedTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CatalogFeedTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CatalogFeedTemplateReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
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

func BuildCatalogFeedTemplateReport(title string, items []*CatalogFeedTemplate, clockValue clock.Clock) *CatalogFeedTemplateReport {
	groups := collections.GroupBy(items, func(entry *CatalogFeedTemplate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CatalogFeedTemplate) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &CatalogFeedTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeCatalogFeedTemplateCode puts a catalog feed template code in its canonical CFT- form.
func NormalizeCatalogFeedTemplateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CFT-") {
		return clean
	}
	return fmt.Sprintf("CFT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeCatalogFeedTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
