package dbstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/healtmonitor/model"
)

// abstracts Redis operations for device storage
type Store interface {
	AddDevice(device model.DeviceInfo) error
	GetDevice(addr string) (model.DeviceInfo, error)
	UpdateDeviceStatus(addr string, online bool, lastCheck time.Time, latency time.Duration) error
	GetAllDevices() ([]model.DeviceInfo, error)
	Close() error
}

type RedisStore struct {
	mu     sync.RWMutex
	client *redis.Client
	ctx    context.Context
}

func NewRedisStore(ctx context.Context, addr string) (*RedisStore, error) {
	client := redis.NewClient(&redis.Options{
		Addr: addr,
	})

	// Test connection
	_, err := client.Ping(ctx).Result()
	if err != nil {
		return nil, fmt.Errorf("failed to connect to Redis: %w", err)
	}

	return &RedisStore{
		client: client,
		ctx:    ctx,
	}, nil
}

// deviceKey returns the Redis key for a device
func deviceKey(addr string) string {
	return fmt.Sprintf("device:%s", addr)
}

// AddDevice adds or updates a device in Redis
func (rs *RedisStore) AddDevice(device model.DeviceInfo) error {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	host, _, err := net.SplitHostPort(device.Addr)
	if err != nil {
		return errors.New("invalid address - " + device.Addr)
	}

	ip := net.ParseIP(host)
	if ip == nil {
		return errors.New("invalid address - " + device.Addr)
	}

	// Check if device already exists
	key := deviceKey(device.Addr)
	exists, err := rs.client.Exists(rs.ctx, key).Result()
	if err != nil {
		return err
	}
	if exists > 0 {
		return errors.New("device already exists")
	}

	// Store device as JSON
	data, err := json.Marshal(device)
	if err != nil {
		return err
	}

	if err := rs.client.Set(rs.ctx, key, data, 0).Err(); err != nil {
		return err
	}

	// Add to devices set for listing
	if err := rs.client.SAdd(rs.ctx, "devices", key).Err(); err != nil {
		return err
	}

	return nil
}

// GetDevice retrieves a device from Redis
func (rs *RedisStore) GetDevice(addr string) (model.DeviceInfo, error) {
	rs.mu.RLock()
	defer rs.mu.RUnlock()
	key := deviceKey(addr)
	data, err := rs.client.Get(rs.ctx, key).Result()
	if err == redis.Nil {
		return model.DeviceInfo{}, errors.New("device not found")
	}
	if err != nil {
		return model.DeviceInfo{}, err
	}

	var device model.DeviceInfo
	if err := json.Unmarshal([]byte(data), &device); err != nil {
		return model.DeviceInfo{}, err
	}

	return device, nil
}

// UpdateDeviceStatus updates the status of a device in Redis
func (rs *RedisStore) UpdateDeviceStatus(addr string, online bool, lastCheck time.Time, latency time.Duration) error {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	key := deviceKey(addr)

	// Get existing device
	data, err := rs.client.Get(rs.ctx, key).Result()
	if err == redis.Nil {
		return errors.New("device not found")
	}
	if err != nil {
		return err
	}

	var device model.DeviceInfo
	if err := json.Unmarshal([]byte(data), &device); err != nil {
		return err
	}

	// Update status fields
	device.OnlineStatus = online
	device.LastCheck = lastCheck
	device.Latency = latency

	// Save back to Redis
	updatedData, err := json.Marshal(device)
	if err != nil {
		return err
	}

	return rs.client.Set(rs.ctx, key, updatedData, 0).Err()
}

// GetAllDevices retrieves all devices from Redis
func (rs *RedisStore) GetAllDevices() ([]model.DeviceInfo, error) {
	rs.mu.RLock()
	defer rs.mu.RUnlock()
	keys, err := rs.client.SMembers(rs.ctx, "devices").Result()
	if err != nil {
		return nil, err
	}

	var devices []model.DeviceInfo
	for _, key := range keys {
		data, err := rs.client.Get(rs.ctx, key).Result()
		if err != nil {
			continue // Skip devices that can't be read
		}

		var device model.DeviceInfo
		if err := json.Unmarshal([]byte(data), &device); err != nil {
			continue // Skip devices that can't be unmarshaled
		}

		devices = append(devices, device)
	}

	return devices, nil
}

// Close closes the Redis connection
func (rs *RedisStore) Close() error {
	return rs.client.Close()
}
