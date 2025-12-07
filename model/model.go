package model

import (
	"time"
)

type DeviceInfo struct {
	Addr         string
	OnlineStatus bool
	LastCheck    time.Time
	Latency      time.Duration //ms
}

func (d *DeviceInfo) Status() string {
	if d.OnlineStatus {
		return "UP"
	}
	return "DOWN"
}
