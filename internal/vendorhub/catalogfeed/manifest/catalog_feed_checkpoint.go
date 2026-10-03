package manifest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedCheckpointStatus where a catalog feed checkpoint is in its life cycle.
type CatalogFeedCheckpointStatus string

const (
	CatalogFeedCheckpointStatusCreated   CatalogFeedCheckpointStatus = "created"
	CatalogFeedCheckpointStatusValidated CatalogFeedCheckpointStatus = "validated"
	CatalogFeedCheckpointStatusPublished CatalogFeedCheckpointStatus = "published"
	CatalogFeedCheckpointStatusRetired   CatalogFeedCheckpointStatus = "retired"
)

// CatalogFeedCheckpoint is a catalog feed checkpoint. Its code is unique within a tenant.
type CatalogFeedCheckpoint struct {
	Code      string
	Name      string
	Aisle     string
	ShelfCode string
	Sequence  int
	Region    string
	StartsAt  int
	Amount    float64
	Ratio     float64
	Margin    float64
	Phone     string
	Status    CatalogFeedCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedCheckpoint) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedCheckpointStatusRetired:
		return true
	}
	return false
}

func (c *CatalogFeedCheckpoint) CanMoveTo(next CatalogFeedCheckpointStatus) bool {
	switch c.Status {
	case CatalogFeedCheckpointStatusCreated:
		return next == CatalogFeedCheckpointStatusPublished
	case CatalogFeedCheckpointStatusValidated:
		switch next {
		case CatalogFeedCheckpointStatusPublished, CatalogFeedCheckpointStatusRetired:
			return true
		}
		return false
	case CatalogFeedCheckpointStatusPublished:
		return next == CatalogFeedCheckpointStatusRetired
	}
	return false
}

func (c *CatalogFeedCheckpoint) MoveTo(next CatalogFeedCheckpointStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed checkpoint %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *CatalogFeedCheckpoint) Label() string {
	return fmt.Sprintf("%v %v", "catalog feed checkpoint", c.Code)
}

func (c *CatalogFeedCheckpoint) ProjectedLoad() float64 {
	return math.Round((c.Margin-c.Ratio)*100) / 100
}

func (c *CatalogFeedCheckpoint) Copy() *CatalogFeedCheckpoint {
	return &CatalogFeedCheckpoint{
		Code:      c.Code,
		Name:      c.Name,
		Aisle:     c.Aisle,
		ShelfCode: c.ShelfCode,
		Sequence:  c.Sequence,
		Region:    c.Region,
		StartsAt:  c.StartsAt,
		Amount:    c.Amount,
		Ratio:     c.Ratio,
		Margin:    c.Margin,
		Phone:     c.Phone,
		Status:    c.Status,
	}
}

func (c *CatalogFeedCheckpoint) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewCatalogFeedCheckpoint starts a catalog feed checkpoint in status created.
func NewCatalogFeedCheckpoint(code string, name string) *CatalogFeedCheckpoint {
	return &CatalogFeedCheckpoint{
		Code:      code,
		Name:      name,
		Aisle:     "",
		ShelfCode: "",
		Sequence:  0,
		Region:    "",
		StartsAt:  0,
		Amount:    0.0,
		Ratio:     0.0,
		Margin:    0.0,
		Phone:     "",
		Status:    CatalogFeedCheckpointStatusCreated,
	}
}

// CatalogFeedCheckpointRule is a rule a catalog feed checkpoint must pass. Check returns its problems, or
// none.
type CatalogFeedCheckpointRule interface {
	Check(item *CatalogFeedCheckpoint) []string
}

type CatalogFeedCheckpointStartsAtRangeRule struct {
	Min int
	Max int
}

var _ CatalogFeedCheckpointRule = (*CatalogFeedCheckpointStartsAtRangeRule)(nil)

func (c *CatalogFeedCheckpointStartsAtRangeRule) Check(item *CatalogFeedCheckpoint) []string {
	value := item.StartsAt
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, c.Max))
	}
	return problems
}

type CatalogFeedCheckpointRatioRangeRule struct {
	Min float64
	Max float64
}

var _ CatalogFeedCheckpointRule = (*CatalogFeedCheckpointRatioRangeRule)(nil)

func (c *CatalogFeedCheckpointRatioRangeRule) Check(item *CatalogFeedCheckpoint) []string {
	value := item.Ratio
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CatalogFeedCheckpointNameLengthRule struct {
	MaxLength int
}

var _ CatalogFeedCheckpointRule = (*CatalogFeedCheckpointNameLengthRule)(nil)

func (c *CatalogFeedCheckpointNameLengthRule) Check(item *CatalogFeedCheckpoint) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CatalogFeedCheckpointValidator runs every rule of a catalog feed checkpoint.
type CatalogFeedCheckpointValidator struct {
	Rules []CatalogFeedCheckpointRule
}

func (c *CatalogFeedCheckpointValidator) Validate(item *CatalogFeedCheckpoint) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CatalogFeedCheckpointValidator) RequireValid(item *CatalogFeedCheckpoint) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedCheckpointValidator) ValidateAll(items []*CatalogFeedCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedCheckpointValidator() *CatalogFeedCheckpointValidator {
	return &CatalogFeedCheckpointValidator{
		Rules: []CatalogFeedCheckpointRule{
			&CatalogFeedCheckpointStartsAtRangeRule{Min: 32, Max: 120},
			&CatalogFeedCheckpointRatioRangeRule{Min: 8.4, Max: 3388.6},
			&CatalogFeedCheckpointNameLengthRule{MaxLength: 32},
		},
	}
}

// CatalogFeedCheckpointAdjuster is one step of the catalog feed checkpoint calculation.
type CatalogFeedCheckpointAdjuster interface {
	Describe() string
	Adjust(item *CatalogFeedCheckpoint, value float64) float64
}

type CapCatalogFeedCheckpointAdjuster struct {
	Cap float64
}

var _ CatalogFeedCheckpointAdjuster = (*CapCatalogFeedCheckpointAdjuster)(nil)

func (c *CapCatalogFeedCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCatalogFeedCheckpointAdjuster) Adjust(item *CatalogFeedCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingCatalogFeedCheckpointAdjuster struct {
	Step float64
}

var _ CatalogFeedCheckpointAdjuster = (*RoundingCatalogFeedCheckpointAdjuster)(nil)

func (r *RoundingCatalogFeedCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCatalogFeedCheckpointAdjuster) Adjust(item *CatalogFeedCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CatalogFeedCheckpointSequenceOffsetAdjuster struct {
	Weight float64
}

var _ CatalogFeedCheckpointAdjuster = (*CatalogFeedCheckpointSequenceOffsetAdjuster)(nil)

func (c *CatalogFeedCheckpointSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", c.Weight)
}

func (c *CatalogFeedCheckpointSequenceOffsetAdjuster) Adjust(item *CatalogFeedCheckpoint, value float64) float64 {
	return value + float64(item.Sequence)*c.Weight
}

type PercentCatalogFeedCheckpointAdjuster struct {
	Percent float64
}

var _ CatalogFeedCheckpointAdjuster = (*PercentCatalogFeedCheckpointAdjuster)(nil)

func (p *PercentCatalogFeedCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCatalogFeedCheckpointAdjuster) Adjust(item *CatalogFeedCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedCatalogFeedCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CatalogFeedCheckpointAdjuster = (*FlaggedCatalogFeedCheckpointAdjuster)(nil)

func (f *FlaggedCatalogFeedCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCatalogFeedCheckpointAdjuster) Adjust(item *CatalogFeedCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CatalogFeedCheckpointEngine runs the catalog feed checkpoint steps in order and keeps a trace of each.
type CatalogFeedCheckpointEngine struct {
	Steps   []CatalogFeedCheckpointAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedCheckpointEngine) Evaluate(item *CatalogFeedCheckpoint) float64 {
	current := item.ProjectedLoad()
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

func (c *CatalogFeedCheckpointEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedCheckpointEngine) EvaluateAll(items []*CatalogFeedCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCatalogFeedCheckpointEngine(flagsValue *flags.Registry) *CatalogFeedCheckpointEngine {
	return &CatalogFeedCheckpointEngine{
		Steps: []CatalogFeedCheckpointAdjuster{
			&CapCatalogFeedCheckpointAdjuster{Cap: 7072.0},
			&RoundingCatalogFeedCheckpointAdjuster{Step: 0.5},
			&CatalogFeedCheckpointSequenceOffsetAdjuster{Weight: 0.47},
			&PercentCatalogFeedCheckpointAdjuster{Percent: -14.1},
			&FlaggedCatalogFeedCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "catalog-feed-checkpoint-regional",
				Percent: -0.0,
			},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 68166.1,
	}
}

// CatalogFeedCheckpointView how screens and exports show a catalog feed checkpoint.
type CatalogFeedCheckpointView struct {
	CodeText    string
	Name        string
	AisleText   string
	ShelfCode   string
	Sequence    string
	Region      string
	StartsAt    string
	Amount      string
	Ratio       string
	MarginText  string
	PhoneText   string
	StatusLabel string
}

func ToCatalogFeedCheckpointView(item *CatalogFeedCheckpoint) *CatalogFeedCheckpointView {
	return &CatalogFeedCheckpointView{
		CodeText:    text.Truncate(item.Code, 64),
		Name:        item.Name,
		AisleText:   text.Truncate(item.Aisle, 80),
		ShelfCode:   item.ShelfCode,
		Sequence:    strconv.Itoa(item.Sequence),
		Region:      item.Region,
		StartsAt:    strconv.Itoa(item.StartsAt),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		MarginText:  strconv.FormatFloat(item.Margin, 'f', 2, 64),
		PhoneText:   text.Truncate(item.Phone, 120),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCatalogFeedCheckpointViews(items []*CatalogFeedCheckpoint) []*CatalogFeedCheckpointView {
	views := []*CatalogFeedCheckpointView{}
	for _, item := range items {
		views = append(views, ToCatalogFeedCheckpointView(item))
	}
	return views
}

func SumCatalogFeedCheckpointView(view *CatalogFeedCheckpointView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return float64(parsedSequence) + float64(parsedStartsAt) + parsedAmount, nil
}

// CatalogFeedCheckpointReport totals of catalog feed checkpoints by region.
type CatalogFeedCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CatalogFeedCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CatalogFeedCheckpointReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"region", "count", "total", "share"})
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

func BuildCatalogFeedCheckpointReport(title string, items []*CatalogFeedCheckpoint, clockValue clock.Clock) *CatalogFeedCheckpointReport {
	groups := collections.GroupBy(items, func(entry *CatalogFeedCheckpoint) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CatalogFeedCheckpoint) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &CatalogFeedCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CatalogFeedCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.52
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeCatalogFeedCheckpointLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
