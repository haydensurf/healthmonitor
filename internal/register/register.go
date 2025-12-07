package register

import (
	"context"
	"log"
	"net"
	"sync"
	"time"

	dbstore "github.com/healtmonitor/internal/database"
	"github.com/healtmonitor/model"
)

type RegisterService interface {
	AddDevice(device model.DeviceInfo) error
	GetDevice(addr string) (model.DeviceInfo, error)
	GetAllDevices() ([]model.DeviceInfo, error)
	Probe(ctx context.Context)
}

type Register struct {
	store       dbstore.Store
	interval    time.Duration
	logger      *log.Logger
	workerCount int
}

func NewRegister(ctx context.Context, interval time.Duration, redisAddr string, logger *log.Logger, workerCount int) (*Register, error) {
	store, err := dbstore.NewRedisStore(ctx, redisAddr)
	if err != nil {
		return nil, err
	}
	return &Register{
		store:       store,
		interval:    interval,
		logger:      logger,
		workerCount: workerCount,
	}, nil
}

func (r *Register) AddDevice(device model.DeviceInfo) error {
	return r.store.AddDevice(device)
}

func (r *Register) GetDevice(addr string) (model.DeviceInfo, error) {
	return r.store.GetDevice(addr)
}

func (r *Register) GetAllDevices() ([]model.DeviceInfo, error) {
	return r.store.GetAllDevices()
}

// should be called once per register instance
func (r *Register) Probe(ctx context.Context) {
	ticker := time.NewTicker(r.interval)
	go func() {
		for {
			select {
			case <-ticker.C:
				lastCheck := time.Now()
				devices, err := r.store.GetAllDevices()
				if err != nil {
					r.logger.Printf("Error fetching devices for probe: %s", err.Error())
					continue
				}
				if len(devices) == 0 {
					continue
				}

				// Bounded worker pool
				jobs := make(chan string, len(devices))
				results := make(chan model.DeviceInfo, len(devices))

				// Decide concurrency level
				workerCount := r.workerCount
				if len(devices) < workerCount {
					workerCount = len(devices)
				}

				var wg sync.WaitGroup
				wg.Add(workerCount)

				// Workers
				for i := 0; i < workerCount; i++ {
					go func() {
						defer wg.Done()
						for addr := range jobs {
							select {
							case <-ctx.Done():
								return
							default:
							}
							info := r.healthCheck(ctx, addr, lastCheck)
							results <- info
						}
					}()
				}

				go func() {
					wg.Wait()
					close(results)
				}()

				go func() {
					for _, d := range devices {
						jobs <- d.Addr
					}
					close(jobs)
				}()

				for info := range results {
					if err := r.store.UpdateDeviceStatus(info.Addr, info.OnlineStatus, info.LastCheck, info.Latency); err != nil {
						r.logger.Printf("Error updating device status: %s", err.Error())
					}
				}

			case <-ctx.Done():
				ticker.Stop()
				r.logger.Println("Stopping device probe")
				return
			}
		}
	}()
}

func (r *Register) healthCheck(ctx context.Context, addr string, lastCheck time.Time) model.DeviceInfo {
	start := time.Now()
	dCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	conn, err := (&net.Dialer{}).DialContext(dCtx, "tcp", addr)
	if conn != nil {
		if closeErr := conn.Close(); closeErr != nil {
			r.logger.Printf("Error closing connection: %v", closeErr)
		}
	}
	latency := time.Since(start)

	online := err == nil
	return model.DeviceInfo{
		Addr:         addr,
		OnlineStatus: online,
		LastCheck:    lastCheck,
		Latency:      latency,
	}
}
