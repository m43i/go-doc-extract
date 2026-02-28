package doc

type Option func(*options)

type options struct {
	withImages   bool
	withTables   bool
	withMarkdown bool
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
