// Package inventory holds the domain model for tracking stock, demi-glace and
// mirepoix vegetables. It has no CLI or SQL code so any front end can use it.
package inventory

import (
	"errors"
	"time"
)

// Kind distinguishes products you make from ingredients you buy.
type Kind string

const (
	KindProduct    Kind = "product"
	KindIngredient Kind = "ingredient"
	KindHerb       Kind = "herb" // have (OnHand 1) or out (OnHand 0); every batch needs each herb
)

// Item is something tracked on hand. Unit "" means a plain count.
type Item struct {
	Name   string
	Kind   Kind
	Unit   string
	OnHand float64
	Min    *float64
}

// Qty is an amount of a named item.
type Qty struct {
	Item   string
	Amount float64
}

// BatchDef describes one batch of a product: what it yields and what it uses.
type BatchDef struct {
	Product string
	Yield   float64
	Inputs  []Qty
}

// Recipe is a dish and the products it uses.
type Recipe struct {
	Name string
	Uses []Qty
}

// EntryKind is the kind of change recorded in the log.
type EntryKind string

const (
	EntryBatch  EntryKind = "batch"
	EntryCook   EntryKind = "cook"
	EntryAdjust EntryKind = "adjust"
)

// LogEntry is one recorded inventory change.
type LogEntry struct {
	ID          int64
	At          time.Time
	Kind        EntryKind
	Description string
	Deltas      []Qty
	Undone      bool
}

var (
	ErrNotFound      = errors.New("not found")
	ErrNothingToUndo = errors.New("nothing to undo")
	ErrInvalid       = errors.New("invalid")
)
