package template

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalCatalogFeedCheckpointStatus where a global catalog feed checkpoint is in its life cycle.
type GlobalCatalogFeedCheckpointStatus string

const (
	GlobalCatalogFeedCheckpointStatusOpen     GlobalCatalogFeedCheckpointStatus = "open"
	GlobalCatalogFeedCheckpointStatusInReview GlobalCatalogFeedCheckpointStatus = "in_review"
	GlobalCatalogFeedCheckpointStatusResolved GlobalCatalogFeedCheckpointStatus = "resolved"
	GlobalCatalogFeedCheckpointStatusReopened GlobalCatalogFeedCheckpointStatus = "reopened"
	GlobalCatalogFeedCheckpointStatusArchived GlobalCatalogFeedCheckpointStatus = "archived"
)

// GlobalCatalogFeedCheckpoint is one global catalog feed checkpoint, with what the planners need to act on
// it.
type GlobalCatalogFeedCheckpoint struct {
	Code         string
	Label        string
	Attributes   map[string]string
	Brand        string
	Notes        string
	FloorValue   float64
	SKU          string
	TaxCode      string
	ReorderPoint int
	Status       GlobalCatalogFeedCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalCatalogFeedCheckpoint) IsTerminal() bool {
	switch g.Status {
	case GlobalCatalogFeedCheckpointStatusArchived:
		return true
	}
	return false
}

func (g *GlobalCatalogFeedCheckpoint) CanMoveTo(next GlobalCatalogFeedCheckpointStatus) bool {
	switch g.Status {
	case GlobalCatalogFeedCheckpointStatusOpen:
		switch next {
		case GlobalCatalogFeedCheckpointStatusReopened:
			return true
		}
		return false
	case GlobalCatalogFeedCheckpointStatusInReview:
		switch next {
		case GlobalCatalogFeedCheckpointStatusReopened:
			return true
		}
		return false
	case GlobalCatalogFeedCheckpointStatusResolved:
		switch next {
		case GlobalCatalogFeedCheckpointStatusArchived:
			return true
		}
		return false
	case GlobalCatalogFeedCheckpointStatusReopened:
		return next == GlobalCatalogFeedCheckpointStatusArchived
	}
	return false
}

func (g *GlobalCatalogFeedCheckpoint) MoveTo(next GlobalCatalogFeedCheckpointStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global catalog feed checkpoint %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalCatalogFeedCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "global catalog feed checkpoint", g.Code)
}

func (g *GlobalCatalogFeedCheckpoint) Attribute(key string, fallback string) string {
	found, ok := g.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (g *GlobalCatalogFeedCheckpoint) EffectiveVolume() float64 {
	return math.Round((float64(g.ReorderPoint)-g.FloorValue)*100) / 100
}

func (g *GlobalCatalogFeedCheckpoint) Copy() *GlobalCatalogFeedCheckpoint {
	return &GlobalCatalogFeedCheckpoint{
		Code:         g.Code,
		Label:        g.Label,
		Attributes:   g.Attributes,
		Brand:        g.Brand,
		Notes:        g.Notes,
		FloorValue:   g.FloorValue,
		SKU:          g.SKU,
		TaxCode:      g.TaxCode,
		ReorderPoint: g.ReorderPoint,
		Status:       g.Status,
	}
}

func (g *GlobalCatalogFeedCheckpoint) GroupKey() string {
	return text.Normalize(g.Label)
}

// NewGlobalCatalogFeedCheckpoint starts a global catalog feed checkpoint in status open.
func NewGlobalCatalogFeedCheckpoint(code string, label string) *GlobalCatalogFeedCheckpoint {
	return &GlobalCatalogFeedCheckpoint{
		Code:         code,
		Label:        label,
		Attributes:   map[string]string{},
		Brand:        "",
		Notes:        "",
		FloorValue:   0.0,
		SKU:          "",
		TaxCode:      "",
		ReorderPoint: 0,
		Status:       GlobalCatalogFeedCheckpointStatusOpen,
	}
}

// GlobalCatalogFeedCheckpointRule is a rule a global catalog feed checkpoint must pass. Check returns its
// problems, or none.
type GlobalCatalogFeedCheckpointRule interface {
	Check(item *GlobalCatalogFeedCheckpoint) []string
}

type GlobalCatalogFeedCheckpointRequiredCodeRule struct {
	Message string
}

var _ GlobalCatalogFeedCheckpointRule = (*GlobalCatalogFeedCheckpointRequiredCodeRule)(nil)

func (g *GlobalCatalogFeedCheckpointRequiredCodeRule) Check(item *GlobalCatalogFeedCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalCatalogFeedCheckpointAllowedLabelRule struct {
	Allowed []string
}

var _ GlobalCatalogFeedCheckpointRule = (*GlobalCatalogFeedCheckpointAllowedLabelRule)(nil)

func (g *GlobalCatalogFeedCheckpointAllowedLabelRule) Check(item *GlobalCatalogFeedCheckpoint) []string {
	if len(g.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(g.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is expired", item.Label)}
	}
	return []string{}
}

type GlobalCatalogFeedCheckpointBrandLengthRule struct {
	MaxLength int
}

var _ GlobalCatalogFeedCheckpointRule = (*GlobalCatalogFeedCheckpointBrandLengthRule)(nil)

func (g *GlobalCatalogFeedCheckpointBrandLengthRule) Check(item *GlobalCatalogFeedCheckpoint) []string {
	size := len(item.Brand)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalCatalogFeedCheckpointValidator runs every rule of a global catalog feed checkpoint.
type GlobalCatalogFeedCheckpointValidator struct {
	Rules []GlobalCatalogFeedCheckpointRule
}

func (g *GlobalCatalogFeedCheckpointValidator) Validate(item *GlobalCatalogFeedCheckpoint) []string {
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

func (g *GlobalCatalogFeedCheckpointValidator) RequireValid(item *GlobalCatalogFeedCheckpoint) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalCatalogFeedCheckpointValidator) ValidateAll(items []*GlobalCatalogFeedCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalCatalogFeedCheckpointValidator() *GlobalCatalogFeedCheckpointValidator {
	return &GlobalCatalogFeedCheckpointValidator{
		Rules: []GlobalCatalogFeedCheckpointRule{
			&GlobalCatalogFeedCheckpointRequiredCodeRule{
				Message: "global catalog feed checkpoint needs this field",
			},
			&GlobalCatalogFeedCheckpointAllowedLabelRule{Allowed: []string{}},
			&GlobalCatalogFeedCheckpointBrandLengthRule{MaxLength: 64},
		},
	}
}

// GlobalCatalogFeedCheckpointView how screens and exports show a global catalog feed checkpoint.
type GlobalCatalogFeedCheckpointView struct {
	CodeText       string
	Label          string
	Brand          string
	NotesText      string
	FloorValueText string
	SKU            string
	TaxCode        string
	ReorderPoint   string
	StatusLabel    string
}

func ToGlobalCatalogFeedCheckpointView(item *GlobalCatalogFeedCheckpoint) *GlobalCatalogFeedCheckpointView {
	return &GlobalCatalogFeedCheckpointView{
		CodeText:       item.Code,
		Label:          item.Label,
		Brand:          text.Truncate(item.Brand, 40),
		NotesText:      item.Notes,
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		SKU:            text.Truncate(item.SKU, 80),
		TaxCode:        text.Truncate(item.TaxCode, 80),
		ReorderPoint:   strconv.Itoa(item.ReorderPoint),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalCatalogFeedCheckpointViews(items []*GlobalCatalogFeedCheckpoint) []*GlobalCatalogFeedCheckpointView {
	views := []*GlobalCatalogFeedCheckpointView{}
	for _, item := range items {
		views = append(views, ToGlobalCatalogFeedCheckpointView(item))
	}
	return views
}

func SumGlobalCatalogFeedCheckpointView(view *GlobalCatalogFeedCheckpointView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedFloorValue + float64(parsedReorderPoint), nil
}

func MergeGlobalCatalogFeedCheckpointLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeGlobalCatalogFeedCheckpointCode puts a global catalog feed checkpoint code in its canonical GCFC-
// form.
func NormalizeGlobalCatalogFeedCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GCFC-") {
		return clean
	}
	return fmt.Sprintf("GCFC-%v", strings.ReplaceAll(clean, " ", "-"))
}
