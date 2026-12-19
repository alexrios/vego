package format

// FormatLocale configures d3-format number formatting.
type FormatLocale struct {
	Decimal   string    `json:"decimal"`
	Thousands string    `json:"thousands"`
	Grouping  []int     `json:"grouping"`
	Currency  [2]string `json:"currency"`
	Minus     string    `json:"minus,omitempty"`
	Percent   string    `json:"percent,omitempty"`
	NaN       string    `json:"nan,omitempty"`
}

// TimeFormatLocale configures d3-time-format date/time formatting and parsing.
type TimeFormatLocale struct {
	DateTime    string     `json:"dateTime"`
	Date        string     `json:"date"`
	Time        string     `json:"time"`
	Periods     [2]string  `json:"periods"`
	Days        [7]string  `json:"days"`
	ShortDays   [7]string  `json:"shortDays"`
	Months      [12]string `json:"months"`
	ShortMonths [12]string `json:"shortMonths"`
}

// Locale bundles both number and time formatting locales.
type Locale struct {
	Format FormatLocale     `json:"format"`
	Time   TimeFormatLocale `json:"time"`
}

// EnUSFormat returns the standard US English d3-format locale.
func EnUSFormat() FormatLocale {
	return FormatLocale{
		Decimal:   ".",
		Thousands: ",",
		Grouping:  []int{3},
		Currency:  [2]string{"$", ""},
		Minus:     "-",
		Percent:   "%",
		NaN:       "NaN",
	}
}

// EnUSTimeFormat returns the standard US English d3-time-format locale.
func EnUSTimeFormat() TimeFormatLocale {
	return TimeFormatLocale{
		DateTime:    "%x, %X",
		Date:        "%-m/%-d/%Y",
		Time:        "%-I:%M:%S %p",
		Periods:     [2]string{"AM", "PM"},
		Days:        [7]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
		ShortDays:   [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
		Months:      [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
		ShortMonths: [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	}
}

// EnUS returns the standard US English number and time formatting locales.
func EnUS() Locale {
	return Locale{
		Format: EnUSFormat(),
		Time:   EnUSTimeFormat(),
	}
}

// PtBRFormat returns the Brazilian Portuguese d3-format locale.
func PtBRFormat() FormatLocale {
	return FormatLocale{
		Decimal:   ",",
		Thousands: ".",
		Grouping:  []int{3},
		Currency:  [2]string{"R$ ", ""},
		Minus:     "-",
		Percent:   "%",
		NaN:       "NaN",
	}
}

// PtBRTimeFormat returns the Brazilian Portuguese d3-time-format locale.
func PtBRTimeFormat() TimeFormatLocale {
	return TimeFormatLocale{
		DateTime:    "%A, %e de %B de %Y. %X",
		Date:        "%d/%m/%Y",
		Time:        "%H:%M:%S",
		Periods:     [2]string{"AM", "PM"},
		Days:        [7]string{"domingo", "segunda", "terça", "quarta", "quinta", "sexta", "sábado"},
		ShortDays:   [7]string{"dom", "seg", "ter", "qua", "qui", "sex", "sáb"},
		Months:      [12]string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"},
		ShortMonths: [12]string{"jan", "fev", "mar", "abr", "mai", "jun", "jul", "ago", "set", "out", "nov", "dez"},
	}
}

// PtBR returns the Brazilian Portuguese number and time formatting locales.
func PtBR() Locale {
	return Locale{
		Format: PtBRFormat(),
		Time:   PtBRTimeFormat(),
	}
}

func (l FormatLocale) normalized() FormatLocale {
	if l.Decimal == "" {
		l.Decimal = "."
	}
	if l.Minus == "" {
		l.Minus = "-"
	}
	if l.Percent == "" {
		l.Percent = "%"
	}
	if l.NaN == "" {
		l.NaN = "NaN"
	}
	return l
}

func (l TimeFormatLocale) normalized() TimeFormatLocale {
	if l.Months[0] == "" {
		return EnUSTimeFormat()
	}
	if l.DateTime == "" {
		l.DateTime = "%x, %X"
	}
	if l.Date == "" {
		l.Date = "%Y-%m-%d"
	}
	if l.Time == "" {
		l.Time = "%H:%M:%S"
	}
	return l
}
