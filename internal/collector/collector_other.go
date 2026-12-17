//go:build !darwin

package collector

// Collector is intentionally inert off macOS; the dashboard and Voxt sync remain usable.
type Collector struct {
	sink EventSink
}

func New(sink EventSink) *Collector             { return &Collector{sink: sink} }
func (c *Collector) Start() error               { return nil }
func (c *Collector) Stop()                      {}
func (c *Collector) PermissionRequired() bool   { return false }
func OpenPermissions()                          {}
func (c *Collector) PreflightPermission() bool  { return true }
func (c *Collector) RequestPermission()         {}
func (c *Collector) SetChineseMode(func() bool) {}
