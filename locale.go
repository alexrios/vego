package vego

import "github.com/alexrios/vego/internal/format"

// FormatLocale configures d3-format number formatting.
type FormatLocale = format.FormatLocale

// TimeFormatLocale configures d3-time-format date/time formatting and parsing.
type TimeFormatLocale = format.TimeFormatLocale

// Locale bundles both number and time formatting locales.
type Locale = format.Locale

// EnUS returns the standard US English number and time formatting locales.
func EnUS() Locale { return format.EnUS() }

// PtBR returns the Brazilian Portuguese number and time formatting locales.
func PtBR() Locale { return format.PtBR() }

// EnUSFormat returns the standard US English d3-format locale.
func EnUSFormat() FormatLocale { return format.EnUSFormat() }

// EnUSTimeFormat returns the standard US English d3-time-format locale.
func EnUSTimeFormat() TimeFormatLocale { return format.EnUSTimeFormat() }

// PtBRFormat returns the Brazilian Portuguese d3-format locale.
func PtBRFormat() FormatLocale { return format.PtBRFormat() }

// PtBRTimeFormat returns the Brazilian Portuguese d3-time-format locale.
func PtBRTimeFormat() TimeFormatLocale { return format.PtBRTimeFormat() }
