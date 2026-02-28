package heuristics

type Option func(*options)

type options struct {
	withHeader          bool
	withFooter          bool
	withTableOfContents bool
}

// WithHeader enables header detection and wrapping with <doc-header> tags.
func WithHeader() Option {
	return func(o *options) {
		o.withHeader = true
	}
}

// WithFooter enables footer detection and wrapping with <doc-footer> tags.
func WithFooter() Option {
	return func(o *options) {
		o.withFooter = true
	}
}

// WithTableOfContents enables TOC detection and wrapping with <doc-toc> tags.
func WithTableOfContents() Option {
	return func(o *options) {
		o.withTableOfContents = true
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
