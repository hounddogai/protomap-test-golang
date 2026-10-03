// Package score holds the curbside score records of omnichannel's curbside work, and the rules, stores, and
// calculations around them.
package score

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CurbsideScoreStatus where a curbside score is in its life cycle.
type CurbsideScoreStatus string

const (
	CurbsideScoreStatusOpen     CurbsideScoreStatus = "open"
	CurbsideScoreStatusInReview CurbsideScoreStatus = "in_review"
	CurbsideScoreStatusResolved CurbsideScoreStatus = "resolved"
	CurbsideScoreStatusReopened CurbsideScoreStatus = "reopened"
	CurbsideScoreStatusArchived CurbsideScoreStatus = "archived"
)

// CurbsideScore is a curbside score. Its code is unique within a tenant.
type CurbsideScore struct {
	Code         string
	Title        string
	Minimum      float64
	VendorID     string
	ExpiresAt    int
	ContactEmail string
	Pinned       bool
	Category     string
	ShelfCode    string
	Channel      string
	Status       CurbsideScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideScore) IsTerminal() bool {
	switch c.Status {
	case CurbsideScoreStatusArchived:
		return true
	}
	return false
}

func (c *CurbsideScore) CanMoveTo(next CurbsideScoreStatus) bool {
	switch c.Status {
	case CurbsideScoreStatusOpen:
		return next == CurbsideScoreStatusReopened || next == CurbsideScoreStatusArchived
	case CurbsideScoreStatusInReview:
		return next == CurbsideScoreStatusReopened || next == CurbsideScoreStatusArchived
	case CurbsideScoreStatusResolved:
		return next == CurbsideScoreStatusReopened
	case CurbsideScoreStatusReopened:
		switch next {
		case CurbsideScoreStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *CurbsideScore) MoveTo(next CurbsideScoreStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside score %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *CurbsideScore) Label() string {
	return fmt.Sprintf("%v %v", "curbside score", c.Code)
}

func (c *CurbsideScore) NetVolume() float64 {
	return math.Round((float64(c.ExpiresAt)-c.Minimum)*100) / 100
}

func (c *CurbsideScore) Copy() *CurbsideScore {
	return &CurbsideScore{
		Code:         c.Code,
		Title:        c.Title,
		Minimum:      c.Minimum,
		VendorID:     c.VendorID,
		ExpiresAt:    c.ExpiresAt,
		ContactEmail: c.ContactEmail,
		Pinned:       c.Pinned,
		Category:     c.Category,
		ShelfCode:    c.ShelfCode,
		Channel:      c.Channel,
		Status:       c.Status,
	}
}

func (c *CurbsideScore) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewCurbsideScore starts a curbside score in status open.
func NewCurbsideScore(code string, title string) *CurbsideScore {
	return &CurbsideScore{
		Code:         code,
		Title:        title,
		Minimum:      0.0,
		VendorID:     "",
		ExpiresAt:    0,
		ContactEmail: "",
		Pinned:       false,
		Category:     "",
		ShelfCode:    "",
		Channel:      "",
		Status:       CurbsideScoreStatusOpen,
	}
}

// CurbsideScoreRule is a rule a curbside score must pass. Check returns its problems, or none.
type CurbsideScoreRule interface {
	Check(item *CurbsideScore) []string
}

type CurbsideScoreRequiredVendorIDRule struct {
	Message string
}

var _ CurbsideScoreRule = (*CurbsideScoreRequiredVendorIDRule)(nil)

func (c *CurbsideScoreRequiredVendorIDRule) Check(item *CurbsideScore) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideScoreVendorIDLengthRule struct {
	MaxLength int
}

var _ CurbsideScoreRule = (*CurbsideScoreVendorIDLengthRule)(nil)

func (c *CurbsideScoreVendorIDLengthRule) Check(item *CurbsideScore) []string {
	size := len(item.VendorID)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideScoreCodePrefixRule struct {
	Prefix string
}

var _ CurbsideScoreRule = (*CurbsideScoreCodePrefixRule)(nil)

func (c *CurbsideScoreCodePrefixRule) Check(item *CurbsideScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// CurbsideScoreValidator runs every rule of a curbside score.
type CurbsideScoreValidator struct {
	Rules []CurbsideScoreRule
}

func (c *CurbsideScoreValidator) Validate(item *CurbsideScore) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CurbsideScoreValidator) RequireValid(item *CurbsideScore) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideScoreValidator) ValidateAll(items []*CurbsideScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideScoreValidator() *CurbsideScoreValidator {
	return &CurbsideScoreValidator{
		Rules: []CurbsideScoreRule{
			&CurbsideScoreRequiredVendorIDRule{Message: "curbside score needs a value"},
			&CurbsideScoreVendorIDLengthRule{MaxLength: 80},
			&CurbsideScoreCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// CurbsideScoreAdjuster is one step of the curbside score calculation.
type CurbsideScoreAdjuster interface {
	Describe() string
	Adjust(item *CurbsideScore, value float64) float64
}

type TieredCurbsideScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CurbsideScoreAdjuster = (*TieredCurbsideScoreAdjuster)(nil)

func (tcsa *TieredCurbsideScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcsa.Bounds))
}

func (tcsa *TieredCurbsideScoreAdjuster) Adjust(item *CurbsideScore, value float64) float64 {
	for index := range len(tcsa.Bounds) {
		if value <= tcsa.Bounds[index] && index < len(tcsa.Rates) {
			return value * tcsa.Rates[index]
		}
	}
	return value
}

type CurbsideScoreMinimumOffsetAdjuster struct {
	Weight float64
}

var _ CurbsideScoreAdjuster = (*CurbsideScoreMinimumOffsetAdjuster)(nil)

func (c *CurbsideScoreMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", c.Weight)
}

func (c *CurbsideScoreMinimumOffsetAdjuster) Adjust(item *CurbsideScore, value float64) float64 {
	return value + item.Minimum*c.Weight
}

type MinimumCurbsideScoreAdjuster struct {
	Minimum float64
}

var _ CurbsideScoreAdjuster = (*MinimumCurbsideScoreAdjuster)(nil)

func (m *MinimumCurbsideScoreAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCurbsideScoreAdjuster) Adjust(item *CurbsideScore, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedCurbsideScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CurbsideScoreAdjuster = (*FlaggedCurbsideScoreAdjuster)(nil)

func (f *FlaggedCurbsideScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCurbsideScoreAdjuster) Adjust(item *CurbsideScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapCurbsideScoreAdjuster struct {
	Cap float64
}

var _ CurbsideScoreAdjuster = (*CapCurbsideScoreAdjuster)(nil)

func (c *CapCurbsideScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCurbsideScoreAdjuster) Adjust(item *CurbsideScore, value float64) float64 {
	return min(value, c.Cap)
}

// CurbsideScoreEngine runs the curbside score steps in order and keeps a trace of each.
type CurbsideScoreEngine struct {
	Steps   []CurbsideScoreAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CurbsideScoreEngine) Price(item *CurbsideScore) float64 {
	current := item.NetVolume()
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

func (c *CurbsideScoreEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CurbsideScoreEngine) EvaluateAll(items []*CurbsideScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCurbsideScoreEngine(flagsValue *flags.Registry) *CurbsideScoreEngine {
	return &CurbsideScoreEngine{
		Steps: []CurbsideScoreAdjuster{
			&TieredCurbsideScoreAdjuster{
				Bounds: []float64{2062.0, 4412.0, 8380.0},
				Rates:  []float64{0.85, 1.03, 0.88},
			},
			&CurbsideScoreMinimumOffsetAdjuster{Weight: 1.84},
			&MinimumCurbsideScoreAdjuster{Minimum: 18.0},
			&FlaggedCurbsideScoreAdjuster{Flags: flagsValue, Flag: "curbside-score-strict", Percent: -3.3},
			&CapCurbsideScoreAdjuster{Cap: 48840.0},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 62347.7,
	}
}

// CurbsideScoreView how screens and exports show a curbside score.
type CurbsideScoreView struct {
	CodeText         string
	TitleText        string
	MinimumText      string
	VendorID         string
	ExpiresAt        string
	ContactEmailText string
	Pinned           string
	CategoryText     string
	ShelfCode        string
	ChannelText      string
	StatusLabel      string
}

func ToCurbsideScoreView(item *CurbsideScore) *CurbsideScoreView {
	return &CurbsideScoreView{
		CodeText:         item.Code,
		TitleText:        item.Title,
		MinimumText:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		VendorID:         text.Truncate(item.VendorID, 40),
		ExpiresAt:        strconv.Itoa(item.ExpiresAt),
		ContactEmailText: item.ContactEmail,
		Pinned:           fmt.Sprintf("%v", item.Pinned),
		CategoryText:     item.Category,
		ShelfCode:        item.ShelfCode,
		ChannelText:      text.Truncate(item.Channel, 80),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideScoreViews(items []*CurbsideScore) []*CurbsideScoreView {
	views := []*CurbsideScoreView{}
	for _, item := range items {
		views = append(views, ToCurbsideScoreView(item))
	}
	return views
}

func SumCurbsideScoreView(view *CurbsideScoreView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return parsedMinimum + float64(parsedExpiresAt), nil
}

func CurbsideScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyCurbsideScore names the band a curbside score score falls in.
func ClassifyCurbsideScore(scoreValue float64) string {
	if scoreValue < 12.6 {
		return "elevated"
	}
	if scoreValue < 71.1 {
		return "watch"
	}
	return "low"
}

func CurbsideScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
