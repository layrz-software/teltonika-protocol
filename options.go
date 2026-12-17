package teltonika

// options are the settings of one Decode call.
type options struct {
	model Model
}

// Option changes how Decode interprets a frame.
type Option func(*options)

// WithModel tells Decode which device model sent the frame, so the IO elements
// are converted with that model's table. Without it the model is
// ModelGeneric. The library never detects the model: the caller knows it, for
// example from the device registry or from a getver response (see
// DeviceInfo.Model).
func WithModel(m Model) Option {
	return func(o *options) { o.model = m }
}

// newOptions applies opts over the defaults.
func newOptions(opts []Option) options {
	var o options
	for _, f := range opts {
		if f != nil {
			f(&o)
		}
	}
	return o
}
