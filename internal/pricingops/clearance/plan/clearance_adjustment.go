package plan

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceAdjustmentStatus where a clearance adjustment is in its life cycle.
type ClearanceAdjustmentStatus string

const (
	ClearanceAdjustmentStatusRequested ClearanceAdjustmentStatus = "requested"
	ClearanceAdjustmentStatusGranted   ClearanceAdjustmentStatus = "granted"
	ClearanceAdjustmentStatusRevoked   ClearanceAdjustmentStatus = "revoked"
	ClearanceAdjustmentStatusExpired   ClearanceAdjustmentStatus = "expired"
)

// ClearanceAdjustment is one clearance adjustment, with what the planners need to act on it.
type ClearanceAdjustment struct {
	Code         string
	Name         string
	ReorderPoint int
	Locale       string
	Score        float64
	Segment      string
	BatchSize    int
	Budget       float64
	ContactEmail string
	Channel      string
	Status       ClearanceAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceAdjustment) IsTerminal() bool {
	switch c.Status {
	case ClearanceAdjustmentStatusExpired:
		return true
	}
	return false
}

func (c *ClearanceAdjustment) CanMoveTo(next ClearanceAdjustmentStatus) bool {
	switch c.Status {
	case ClearanceAdjustmentStatusRequested:
		return next == ClearanceAdjustmentStatusRevoked
	case ClearanceAdjustmentStatusGranted:
		return next == ClearanceAdjustmentStatusRevoked || next == ClearanceAdjustmentStatusExpired
	case ClearanceAdjustmentStatusRevoked:
		return next == ClearanceAdjustmentStatusExpired
	}
	return false
}

func (c *ClearanceAdjustment) MoveTo(next ClearanceAdjustmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance adjustment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceAdjustment) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *ClearanceAdjustment) ProjectedTotal() float64 {
	return math.Round((float64(c.BatchSize)-float64(c.ReorderPoint))*100) / 100
}

func (c *ClearanceAdjustment) Copy() *ClearanceAdjustment {
	return &ClearanceAdjustment{
		Code:         c.Code,
		Name:         c.Name,
		ReorderPoint: c.ReorderPoint,
		Locale:       c.Locale,
		Score:        c.Score,
		Segment:      c.Segment,
		BatchSize:    c.BatchSize,
		Budget:       c.Budget,
		ContactEmail: c.ContactEmail,
		Channel:      c.Channel,
		Status:       c.Status,
	}
}

func (c *ClearanceAdjustment) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewClearanceAdjustment starts a clearance adjustment in status requested.
func NewClearanceAdjustment(code string, name string) *ClearanceAdjustment {
	return &ClearanceAdjustment{
		Code:         code,
		Name:         name,
		ReorderPoint: 0,
		Locale:       "",
		Score:        0.0,
		Segment:      "",
		BatchSize:    0,
		Budget:       0.0,
		ContactEmail: "",
		Channel:      "",
		Status:       ClearanceAdjustmentStatusRequested,
	}
}

// ClearanceAdjustmentRule is a rule a clearance adjustment must pass. Check returns its problems, or none.
type ClearanceAdjustmentRule interface {
	Check(item *ClearanceAdjustment) []string
}

type ClearanceAdjustmentAllowedContactEmailRule struct {
	Allowed []string
}

var _ ClearanceAdjustmentRule = (*ClearanceAdjustmentAllowedContactEmailRule)(nil)

func (c *ClearanceAdjustmentAllowedContactEmailRule) Check(item *ClearanceAdjustment) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.ContactEmail)) {
		return []string{fmt.Sprintf("contact email %v is not allowed", item.ContactEmail)}
	}
	return []string{}
}

type ClearanceAdjustmentScoreRangeRule struct {
	Min float64
	Max float64
}

var _ ClearanceAdjustmentRule = (*ClearanceAdjustmentScoreRangeRule)(nil)

func (c *ClearanceAdjustmentScoreRangeRule) Check(item *ClearanceAdjustment) []string {
	value := item.Score
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClearanceAdjustmentNameLengthRule struct {
	MaxLength int
}

var _ ClearanceAdjustmentRule = (*ClearanceAdjustmentNameLengthRule)(nil)

func (c *ClearanceAdjustmentNameLengthRule) Check(item *ClearanceAdjustment) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceAdjustmentRequiredSegmentRule struct {
	Message string
}

var _ ClearanceAdjustmentRule = (*ClearanceAdjustmentRequiredSegmentRule)(nil)

func (c *ClearanceAdjustmentRequiredSegmentRule) Check(item *ClearanceAdjustment) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceAdjustmentRequiredLocaleRule struct {
	Message string
}

var _ ClearanceAdjustmentRule = (*ClearanceAdjustmentRequiredLocaleRule)(nil)

func (c *ClearanceAdjustmentRequiredLocaleRule) Check(item *ClearanceAdjustment) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ClearanceAdjustmentValidator runs every rule of a clearance adjustment.
type ClearanceAdjustmentValidator struct {
	Rules []ClearanceAdjustmentRule
}

func (c *ClearanceAdjustmentValidator) Validate(item *ClearanceAdjustment) []string {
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

func (c *ClearanceAdjustmentValidator) RequireValid(item *ClearanceAdjustment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceAdjustmentValidator) ValidateAll(items []*ClearanceAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceAdjustmentValidator() *ClearanceAdjustmentValidator {
	return &ClearanceAdjustmentValidator{
		Rules: []ClearanceAdjustmentRule{
			&ClearanceAdjustmentAllowedContactEmailRule{Allowed: []string{"lenient", "adaptive", "default"}},
			&ClearanceAdjustmentScoreRangeRule{Min: 9.4, Max: 1075.9},
			&ClearanceAdjustmentNameLengthRule{MaxLength: 32},
			&ClearanceAdjustmentRequiredSegmentRule{Message: "clearance adjustment needs an entry"},
			&ClearanceAdjustmentRequiredLocaleRule{Message: "clearance adjustment needs a value"},
		},
	}
}

// ClearanceAdjustmentView how screens and exports show a clearance adjustment.
type ClearanceAdjustmentView struct {
	Code         string
	Name         string
	ReorderPoint string
	Locale       string
	Score        string
	SegmentText  string
	BatchSize    string
	Budget       string
	ContactEmail string
	ChannelText  string
	StatusLabel  string
}

func ToClearanceAdjustmentView(item *ClearanceAdjustment) *ClearanceAdjustmentView {
	return &ClearanceAdjustmentView{
		Code:         item.Code,
		Name:         item.Name,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Locale:       item.Locale,
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		SegmentText:  item.Segment,
		BatchSize:    strconv.Itoa(item.BatchSize),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		ContactEmail: item.ContactEmail,
		ChannelText:  item.Channel,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceAdjustmentViews(items []*ClearanceAdjustment) []*ClearanceAdjustmentView {
	views := []*ClearanceAdjustmentView{}
	for _, item := range items {
		views = append(views, ToClearanceAdjustmentView(item))
	}
	return views
}

func SumClearanceAdjustmentView(view *ClearanceAdjustmentView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedReorderPoint) + parsedScore + float64(parsedBatchSize), nil
}

// ClearanceAdjustmentReport totals of clearance adjustments by locale.
type ClearanceAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceAdjustmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"locale", "count", "total", "share"})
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

func BuildClearanceAdjustmentReport(title string, items []*ClearanceAdjustment, clockValue clock.Clock) *ClearanceAdjustmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &ClearanceAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeClearanceAdjustmentCode puts a clearance adjustment code in its canonical CA- form.
func NormalizeClearanceAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CA-") {
		return clean
	}
	return fmt.Sprintf("CA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClearanceAdjustmentBudgetFit counts how many amounts fit in a budget of 55542.0, in order.
func ClearanceAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55542.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ClearanceAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.54
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
