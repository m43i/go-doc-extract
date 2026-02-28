package pdf

type Option func(*options)

type options struct {
	withImages   bool
	withTables   bool
	withMath     bool
	withMarkdown bool
	tableMinRows *int
	tableMinCols *int
}

// WithImages enables image extraction and text placeholders.
func WithImages() Option {
	return func(o *options) {
		o.withImages = true
	}
}

// WithTables enables table extraction into inline <table> markup.
func WithTables() Option {
	return func(o *options) {
		o.withTables = true
	}
}

// WithTableMinRows sets the minimum number of rows required for table output.
// Requires WithTables to be enabled.
func WithTableMinRows(rows int) Option {
	return func(o *options) {
		o.tableMinRows = &rows
	}
}

// WithTableMinCols sets the minimum number of columns required for table output.
// Requires WithTables to be enabled.
func WithTableMinCols(cols int) Option {
	return func(o *options) {
		o.tableMinCols = &cols
	}
}

// WithMath enables math-region detection and inline <math id="..." /> placeholders.
func WithMath() Option {
	return func(o *options) {
		o.withMath = true
	}
}

// WithMarkdown enables markdown-style heading/list rendering in extracted text.
func WithMarkdown() Option {
	return func(o *options) {
		o.withMarkdown = true
	}
}

func buildOptions(opts []Option) options {
	o := options{}
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	return o
}
