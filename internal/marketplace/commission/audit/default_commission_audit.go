// Package audit holds the default commission audit records of marketplace's commission work, and the rules,
// stores, and calculations around them.
package audit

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

// DefaultCommissionAuditStatus where a default commission audit is in its life cycle.
type DefaultCommissionAuditStatus string

const (
	DefaultCommissionAuditStatusRequested DefaultCommissionAuditStatus = "requested"
	DefaultCommissionAuditStatusGranted   DefaultCommissionAuditStatus = "granted"
	DefaultCommissionAuditStatusRevoked   DefaultCommissionAuditStatus = "revoked"
	DefaultCommissionAuditStatusExpired   DefaultCommissionAuditStatus = "expired"
)

// DefaultCommissionAudit is a default commission audit. Its code is unique within a tenant.
type DefaultCommissionAudit struct {
	Code         string
	Name         string
	Checksum     string
	ReorderPoint int
	GraceDays    int
	Archived     bool
	Limit        int
	Region       string
	Revision     int
	Status       DefaultCommissionAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultCommissionAudit) IsTerminal() bool {
	switch d.Status {
	case DefaultCommissionAuditStatusExpired:
		return true
	}
	return false
}

func (d *DefaultCommissionAudit) CanMoveTo(next DefaultCommissionAuditStatus) bool {
	switch d.Status {
	case DefaultCommissionAuditStatusRequested:
		switch next {
		case DefaultCommissionAuditStatusRevoked:
			return true
		}
		return false
	case DefaultCommissionAuditStatusGranted:
		switch next {
		case DefaultCommissionAuditStatusRevoked, DefaultCommissionAuditStatusExpired:
			return true
		}
		return false
	case DefaultCommissionAuditStatusRevoked:
		return next == DefaultCommissionAuditStatusExpired
	}
	return false
}

func (d *DefaultCommissionAudit) MoveTo(next DefaultCommissionAuditStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default commission audit %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Revision += 1
	return nil
}

func (d *DefaultCommissionAudit) Label() string {
	return fmt.Sprintf("%v %v", "default commission audit", d.Code)
}

func (d *DefaultCommissionAudit) ProjectedValue() float64 {
	return math.Round((float64(d.Limit)-float64(d.GraceDays))*100) / 100
}

func (d *DefaultCommissionAudit) Copy() *DefaultCommissionAudit {
	return &DefaultCommissionAudit{
		Code:         d.Code,
		Name:         d.Name,
		Checksum:     d.Checksum,
		ReorderPoint: d.ReorderPoint,
		GraceDays:    d.GraceDays,
		Archived:     d.Archived,
		Limit:        d.Limit,
		Region:       d.Region,
		Revision:     d.Revision,
		Status:       d.Status,
	}
}

func (d *DefaultCommissionAudit) GroupKey() string {
	return text.Normalize(d.Region)
}

// NewDefaultCommissionAudit starts a default commission audit in status requested.
func NewDefaultCommissionAudit(code string, name string) *DefaultCommissionAudit {
	return &DefaultCommissionAudit{
		Code:         code,
		Name:         name,
		Checksum:     "",
		ReorderPoint: 0,
		GraceDays:    0,
		Archived:     false,
		Limit:        0,
		Region:       "",
		Revision:     0,
		Status:       DefaultCommissionAuditStatusRequested,
	}
}

// DefaultCommissionAuditRule is a rule a default commission audit must pass. Check returns its problems, or
// none.
type DefaultCommissionAuditRule interface {
	Check(item *DefaultCommissionAudit) []string
}

type DefaultCommissionAuditRequiredRegionRule struct {
	Message string
}

var _ DefaultCommissionAuditRule = (*DefaultCommissionAuditRequiredRegionRule)(nil)

func (d *DefaultCommissionAuditRequiredRegionRule) Check(item *DefaultCommissionAudit) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultCommissionAuditCodeLengthRule struct {
	MaxLength int
}

var _ DefaultCommissionAuditRule = (*DefaultCommissionAuditCodeLengthRule)(nil)

func (d *DefaultCommissionAuditCodeLengthRule) Check(item *DefaultCommissionAudit) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultCommissionAuditRequiredNameRule struct {
	Message string
}

var _ DefaultCommissionAuditRule = (*DefaultCommissionAuditRequiredNameRule)(nil)

func (d *DefaultCommissionAuditRequiredNameRule) Check(item *DefaultCommissionAudit) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultCommissionAuditChecksumLengthRule struct {
	MaxLength int
}

var _ DefaultCommissionAuditRule = (*DefaultCommissionAuditChecksumLengthRule)(nil)

func (d *DefaultCommissionAuditChecksumLengthRule) Check(item *DefaultCommissionAudit) []string {
	size := len(item.Checksum)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DefaultCommissionAuditValidator runs every rule of a default commission audit.
type DefaultCommissionAuditValidator struct {
	Rules []DefaultCommissionAuditRule
}

func (d *DefaultCommissionAuditValidator) Validate(item *DefaultCommissionAudit) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultCommissionAuditValidator) RequireValid(item *DefaultCommissionAudit) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultCommissionAuditValidator) ValidateAll(items []*DefaultCommissionAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultCommissionAuditValidator() *DefaultCommissionAuditValidator {
	return &DefaultCommissionAuditValidator{
		Rules: []DefaultCommissionAuditRule{
			&DefaultCommissionAuditRequiredRegionRule{Message: "default commission audit needs this field"},
			&DefaultCommissionAuditCodeLengthRule{MaxLength: 80},
			&DefaultCommissionAuditRequiredNameRule{Message: "default commission audit needs a value"},
			&DefaultCommissionAuditChecksumLengthRule{MaxLength: 1000},
		},
	}
}

// DefaultCommissionAuditView how screens and exports show a default commission audit.
type DefaultCommissionAuditView struct {
	CodeText         string
	Name             string
	ChecksumText     string
	ReorderPointText string
	GraceDays        string
	Archived         string
	Limit            string
	RegionText       string
	Revision         string
	StatusLabel      string
}

func ToDefaultCommissionAuditView(item *DefaultCommissionAudit) *DefaultCommissionAuditView {
	return &DefaultCommissionAuditView{
		CodeText:         item.Code,
		Name:             item.Name,
		ChecksumText:     item.Checksum,
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		GraceDays:        strconv.Itoa(item.GraceDays),
		Archived:         fmt.Sprintf("%v", item.Archived),
		Limit:            strconv.Itoa(item.Limit),
		RegionText:       text.Truncate(item.Region, 120),
		Revision:         strconv.Itoa(item.Revision),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultCommissionAuditViews(items []*DefaultCommissionAudit) []*DefaultCommissionAuditView {
	views := []*DefaultCommissionAuditView{}
	for _, item := range items {
		views = append(views, ToDefaultCommissionAuditView(item))
	}
	return views
}

func SumDefaultCommissionAuditView(view *DefaultCommissionAuditView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedReorderPoint) + float64(parsedGraceDays) + float64(parsedLimit), nil
}

// DefaultCommissionAuditReport totals of default commission audits by region.
type DefaultCommissionAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultCommissionAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultCommissionAuditReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultCommissionAuditReport(title string, items []*DefaultCommissionAudit, clockValue clock.Clock) *DefaultCommissionAuditReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &DefaultCommissionAuditReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyDefaultCommissionAudit names the band a default commission audit score falls in.
func ClassifyDefaultCommissionAudit(score float64) string {
	if score < 12.2 {
		return "medium"
	}
	if score < 13.6 {
		return "critical"
	}
	if score < 49.6 {
		return "elevated"
	}
	return "ok"
}

func DefaultCommissionAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
