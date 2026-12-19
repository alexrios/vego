package scale

// IsContinuous reports whether t is a continuous numeric scale type.
func IsContinuous(t Type) bool {
	switch t {
	case TypeLinear, TypeLog, TypeSqrt, TypePow, TypeSymlog:
		return true
	default:
		return false
	}
}

// IsTemporal reports whether t is a time or utc scale type.
func IsTemporal(t Type) bool {
	return t == TypeTime || t == TypeUTC
}

// IsDiscrete reports whether t is a discrete positional or ordinal scale type.
func IsDiscrete(t Type) bool {
	return t == TypeBand || t == TypePoint || t == TypeOrdinal
}

// IsDiscretizing reports whether t is a quantize, quantile, or threshold scale type.
func IsDiscretizing(t Type) bool {
	return t == TypeQuantize || t == TypeQuantile || t == TypeThreshold
}
