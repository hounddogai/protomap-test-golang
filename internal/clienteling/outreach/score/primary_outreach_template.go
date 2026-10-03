package score

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryOutreachTemplateStatus where a primary outreach template is in its life cycle.
type PrimaryOutreachTemplateStatus string

const (
	PrimaryOutreachTemplateStatusCreated   PrimaryOutreachTemplateStatus = "created"
	PrimaryOutreachTemplateStatusValidated PrimaryOutreachTemplateStatus = "validated"
	PrimaryOutreachTemplateStatusPublished PrimaryOutreachTemplateStatus = "published"
	PrimaryOutreachTemplateStatusRetired   PrimaryOutreachTemplateStatus = "retired"
)

// PrimaryOutreachTemplate is one primary outreach template, with what the planners need to act on it.
type PrimaryOutreachTemplate struct {
	Code         string
	Name         string
	Active       bool
	Country      string
	ReorderPoint int
	Status       PrimaryOutreachTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryOutreachTemplate) IsTerminal() bool {
	switch p.Status {
	case PrimaryOutreachTemplateStatusRetired:
		return true
	}
	return false
}

func (p *PrimaryOutreachTemplate) CanMoveTo(next PrimaryOutreachTemplateStatus) bool {
	switch p.Status {
	case PrimaryOutreachTemplateStatusCreated:
		switch next {
		case PrimaryOutreachTemplateStatusValidated, PrimaryOutreachTemplateStatusRetired:
			return true
		}
		return false
	case PrimaryOutreachTemplateStatusValidated:
		return next == PrimaryOutreachTemplateStatusPublished || next == PrimaryOutreachTemplateStatusRetired
	case PrimaryOutreachTemplateStatusPublished:
		switch next {
		case PrimaryOutreachTemplateStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryOutreachTemplate) MoveTo(next PrimaryOutreachTemplateStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary outreach template %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryOutreachTemplate) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Name)
}

func (p *PrimaryOutreachTemplate) MeasuredValue() float64 {
	return float64(p.ReorderPoint)
}

func (p *PrimaryOutreachTemplate) Copy() *PrimaryOutreachTemplate {
	return &PrimaryOutreachTemplate{
		Code:         p.Code,
		Name:         p.Name,
		Active:       p.Active,
		Country:      p.Country,
		ReorderPoint: p.ReorderPoint,
		Status:       p.Status,
	}
}

func (p *PrimaryOutreachTemplate) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPrimaryOutreachTemplate starts a primary outreach template in status created.
func NewPrimaryOutreachTemplate(code string, name string) *PrimaryOutreachTemplate {
	return &PrimaryOutreachTemplate{
		Code:         code,
		Name:         name,
		Active:       false,
		Country:      "",
		ReorderPoint: 0,
		Status:       PrimaryOutreachTemplateStatusCreated,
	}
}

// PrimaryOutreachTemplateRule is a rule a primary outreach template must pass. Check returns its problems, or
// none.
type PrimaryOutreachTemplateRule interface {
	Check(item *PrimaryOutreachTemplate) []string
}

type PrimaryOutreachTemplateCountryLengthRule struct {
	MaxLength int
}

var _ PrimaryOutreachTemplateRule = (*PrimaryOutreachTemplateCountryLengthRule)(nil)

func (p *PrimaryOutreachTemplateCountryLengthRule) Check(item *PrimaryOutreachTemplate) []string {
	size := len(item.Country)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryOutreachTemplateNameLengthRule struct {
	MaxLength int
}

var _ PrimaryOutreachTemplateRule = (*PrimaryOutreachTemplateNameLengthRule)(nil)

func (p *PrimaryOutreachTemplateNameLengthRule) Check(item *PrimaryOutreachTemplate) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryOutreachTemplateReorderPointRangeRule struct {
	Min int
	Max int
}

var _ PrimaryOutreachTemplateRule = (*PrimaryOutreachTemplateReorderPointRangeRule)(nil)

func (p *PrimaryOutreachTemplateReorderPointRangeRule) Check(item *PrimaryOutreachTemplate) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryOutreachTemplateRequiredNameRule struct {
	Message string
}

var _ PrimaryOutreachTemplateRule = (*PrimaryOutreachTemplateRequiredNameRule)(nil)

func (p *PrimaryOutreachTemplateRequiredNameRule) Check(item *PrimaryOutreachTemplate) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PrimaryOutreachTemplateValidator runs every rule of a primary outreach template.
type PrimaryOutreachTemplateValidator struct {
	Rules []PrimaryOutreachTemplateRule
}

func (p *PrimaryOutreachTemplateValidator) Validate(item *PrimaryOutreachTemplate) []string {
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

func (p *PrimaryOutreachTemplateValidator) RequireValid(item *PrimaryOutreachTemplate) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryOutreachTemplateValidator) ValidateAll(items []*PrimaryOutreachTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryOutreachTemplateValidator() *PrimaryOutreachTemplateValidator {
	return &PrimaryOutreachTemplateValidator{
		Rules: []PrimaryOutreachTemplateRule{
			&PrimaryOutreachTemplateCountryLengthRule{MaxLength: 120},
			&PrimaryOutreachTemplateNameLengthRule{MaxLength: 64},
			&PrimaryOutreachTemplateReorderPointRangeRule{Min: 16, Max: 255},
			&PrimaryOutreachTemplateRequiredNameRule{Message: "primary outreach template needs a value"},
		},
	}
}

// PrimaryOutreachTemplateReport totals of primary outreach templates by country.
type PrimaryOutreachTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryOutreachTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryOutreachTemplateReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"country", "count", "total", "share"})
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

func BuildPrimaryOutreachTemplateReport(title string, items []*PrimaryOutreachTemplate, clockValue clock.Clock) *PrimaryOutreachTemplateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &PrimaryOutreachTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizePrimaryOutreachTemplateCode puts a primary outreach template code in its canonical POT- form.
func NormalizePrimaryOutreachTemplateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "POT-") {
		return clean
	}
	return fmt.Sprintf("POT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergePrimaryOutreachTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
