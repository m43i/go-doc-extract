package chunking

import "strings"

const (
	defaultMaxLength = 500
	defaultOverLimit = 1.0
)

// Chunk splits text into chunks according to the selected mode.
func Chunk(text string, params Params) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}

	params = normalizeParams(params)
	if params.CustomChunker != nil {
		return cleanChunks(params.CustomChunker(text, params))
	}

	switch params.Mode {
	case ModeSimple:
		return simpleChunk(text, params)
	case ModeSemantic:
		return semanticChunk(text, params)
	case "", ModeSmart:
		return smartChunk(text, params)
	default:
		return smartChunk(text, params)
	}
}

// DefaultSmartLimiters returns default limiter values for smart chunking.
func DefaultSmartLimiters() Limiters {
	return Limiters{
		MaxLength: defaultMaxLength,
		OverLimit: defaultOverLimit,
	}
}

// DefaultSmartSignals returns the default smart-chunking fallback hierarchy.
func DefaultSmartSignals() []Signal {
	return []Signal{
		{
			Name:       SignalDoubleEmptyLine,
			Delimiters: []string{"\n\n", "\r\n\r\n"},
		},
		{
			Name:       SignalMarkdownHeading,
			Delimiters: []string{"#", "##", "###", "####", "#####", "######"},
		},
		{
			Name:       SignalSentenceEnd,
			Delimiters: []string{".", "!", "?"},
		},
	}
}

func normalizeParams(params Params) Params {
	if params.Mode == "" {
		params.Mode = ModeSmart
	}
	params.Limit = normalizeLimit(params)

	switch params.Simple.Strategy {
	case "", SimpleByWord:
		params.Simple.Strategy = SimpleByWord
	case SimpleBySentence:
	default:
		params.Simple.Strategy = SimpleByWord
	}

	params.Limiters = normalizeLimiters(params.Limiters)
	params.Signals = nil
	return params
}

func normalizeLimit(params Params) int {
	if params.Limit > 0 {
		return params.Limit
	}
	limiters := normalizeLimiters(params.Limiters)
	if limiters.MaxLength > 0 {
		return limiters.MaxLength
	}
	return defaultMaxLength
}

func normalizeLimiters(limiters Limiters) Limiters {
	out := DefaultSmartLimiters()
	if limiters.MaxLength > 0 {
		out.MaxLength = limiters.MaxLength
	}

	overLimit := limiters.OverLimit
	if overLimit < 1 && limiters.MassiveOverLimitRatio >= 1 {
		overLimit = limiters.MassiveOverLimitRatio
	}
	if overLimit >= 1 {
		out.OverLimit = overLimit
	}

	return out
}
