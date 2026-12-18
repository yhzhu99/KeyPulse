//go:build !darwin

package collector

// Collector is intentionally inert off macOS; the dashboard and Voxt sync remain usable.
type Collector struct {
	sink  EventSink
	words *WordCounter
}

func New(sink EventSink) *Collector             { return &Collector{sink: sink, words: NewWordCounter()} }
func (c *Collector) Start() error               { return nil }
func (c *Collector) Stop()                      {}
func (c *Collector) PermissionRequired() bool   { return false }
func (c *Collector) StalePermission() bool      { return false }
func (c *Collector) MarkRimeActivity()          {}
func OpenPermissions()                          {}
func (c *Collector) PreflightPermission() bool  { return true }
func (c *Collector) RequestPermission()         {}
func (c *Collector) SetChineseMode(func() bool) {}
func (c *Collector) ResetWords() {
	if c != nil && c.words != nil {
		c.words.Reset()
	}
}
