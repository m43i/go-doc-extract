package chunking

// Mode configures how text is chunked.
type Mode string

const (
	// ModeSimple chunks text with a single low-level strategy.
	ModeSimple Mode = "simple"
	// ModeSemantic chunks text on semantic markers only.
	ModeSemantic Mode = "semantic"
	// ModeSmart uses recursive semantic fallback levels.
	ModeSmart Mode = "smart"
)

const (
	// SignalDoubleEmptyLine splits by double or more empty lines.
	SignalDoubleEmptyLine = "double_empty_line"
	// SignalMarkdownHeading splits at markdown heading lines.
	SignalMarkdownHeading = "markdown_heading"
	// SignalLineBreak splits by single line breaks.
	SignalLineBreak = "line_break"
	// SignalSentenceEnd splits by sentence punctuation.
	SignalSentenceEnd = "sentence_end"
	// SignalWordBreak is the final word-level fallback split.
	SignalWordBreak = "word_break"
)

// Params configures text chunking behavior.
type Params struct {
	Mode Mode
	// Limit is the maximum number of words per chunk.
	// If zero, Limiters.MaxLength is used for backward compatibility.
	Limit  int
	Simple SimpleParams
	Smart  SmartParams
	// CustomChunker overrides built-in modes when provided.
	CustomChunker ChunkFunc

	// Limiters is deprecated. Use Limit.
	Limiters Limiters
	// Signals is deprecated and ignored.
	Signals []Signal
}

// ChunkFunc allows providing a custom chunking implementation.
type ChunkFunc func(text string, params Params) []string

// SimpleStrategy selects the simple-mode splitting strategy.
type SimpleStrategy string

const (
	SimpleByWord     SimpleStrategy = "word"
	SimpleBySentence SimpleStrategy = "sentence"
)

// SimpleParams configures simple chunking behavior.
type SimpleParams struct {
	Strategy SimpleStrategy
}

// SmartParams configures smart chunking behavior.
type SmartParams struct {
	DisableHardCut bool
}

// Signal defines one fallback split level.
// Delimiters are applied in order from coarse to fine.
type Signal struct {
	Name       string
	Delimiters []string
}

// Limiters define chunk size constraints.
type Limiters struct {
	// MaxLength is the target number of words for each chunk.
	MaxLength int
	// OverLimit defines allowed overfill before forcing deeper fallback splitting.
	// Example: 1.15 allows chunks up to 115% of MaxLength words.
	OverLimit float64
	// MassiveOverLimitRatio is deprecated. Use OverLimit.
	MassiveOverLimitRatio float64
}
