package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/healtmonitor/model"
)

var (
	ErrDeviceNotFound = &customError{msg: "device not found"}
)

type customError struct {
	msg string
}

func (e *customError) Error() string {
	return e.msg
}

// MockRegister implements the RegisterService interface for testing
type MockRegister struct {
	devices map[string]model.DeviceInfo
	logger  *log.Logger
	// Track method calls for assertions
	AddDeviceCalls     int
	GetDeviceCalls     int
	GetAllDevicesCalls int
	ProbeCalls         int
}

func NewMockRegister(logger *log.Logger) *MockRegister {
	return &MockRegister{
		devices: make(map[string]model.DeviceInfo),
		logger:  logger,
	}
}

// AddDevice implements RegisterService interface
func (m *MockRegister) AddDevice(device model.DeviceInfo) error {
	m.AddDeviceCalls++
	m.devices[device.Addr] = device
	m.logger.Printf("Mock: AddDevice called for %s", device.Addr)
	return nil
}

// GetDevice implements RegisterService interface
func (m *MockRegister) GetDevice(addr string) (model.DeviceInfo, error) {
	m.GetDeviceCalls++
	if dev, ok := m.devices[addr]; ok {
		m.logger.Printf("Mock: GetDevice found %s", addr)
		return dev, nil
	}
	m.logger.Printf("Mock: GetDevice not found %s", addr)
	return model.DeviceInfo{}, ErrDeviceNotFound
}

// GetAllDevices implements RegisterService interface
func (m *MockRegister) GetAllDevices() ([]model.DeviceInfo, error) {
	m.GetAllDevicesCalls++
	devices := make([]model.DeviceInfo, 0, len(m.devices))
	for _, dev := range m.devices {
		devices = append(devices, dev)
	}
	m.logger.Printf("Mock: GetAllDevices returned %d devices", len(devices))
	return devices, nil
}

// Probe implements RegisterService interface
func (m *MockRegister) Probe(ctx context.Context) {
	m.ProbeCalls++
	m.logger.Println("Mock: Probe called")
	// Mock implementation - do nothing
}

// TestAddDeviceSuccess tests adding a valid device
func TestAddDeviceSuccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := log.New(os.Stdout, "test: ", log.LstdFlags)

	mockRegister := NewMockRegister(logger)
	handler := &Handler{
		reg:    mockRegister,
		logger: logger,
	}

	payload := map[string]string{"address": "192.168.1.100:8080"}
	body, _ := json.Marshal(payload)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/devices", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")

	c, _ := gin.CreateTestContext(w)
	c.Request = req

	handler.AddDevice(c)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	// Verify mock was called
	if mockRegister.AddDeviceCalls != 1 {
		t.Errorf("Expected AddDevice to be called once, got %d calls", mockRegister.AddDeviceCalls)
	}

	// Verify device was stored
	if _, exists := mockRegister.devices["192.168.1.100:8080"]; !exists {
		t.Error("Device was not stored in mock")
	}
}

// TestAddDeviceMissingJSON tests missing JSON payload
func TestAddDeviceMissingJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := log.New(os.Stdout, "test: ", log.LstdFlags)

	mockRegister := NewMockRegister(logger)
	handler := &Handler{
		reg:    mockRegister,
		logger: logger,
	}

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/devices", nil)
	req.Header.Set("Content-Type", "application/json")

	c, _ := gin.CreateTestContext(w)
	c.Request = req

	handler.AddDevice(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 for missing JSON, got %d", w.Code)
	}

	// Verify AddDevice was not called
	if mockRegister.AddDeviceCalls != 0 {
		t.Errorf("Expected AddDevice not to be called, got %d calls", mockRegister.AddDeviceCalls)
	}
}

// TestGetDeviceSuccess tests retrieving a valid device
func TestGetDeviceSuccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := log.New(os.Stdout, "test: ", log.LstdFlags)

	mockRegister := NewMockRegister(logger)
	testDevice := model.DeviceInfo{
		Addr:         "192.168.1.100:8080",
		OnlineStatus: true,
		LastCheck:    time.Now(),
		Latency:      100 * time.Millisecond,
	}

	// Pre-populate mock with test device
	if err := mockRegister.AddDevice(testDevice); err != nil {
		t.Fatalf("Failed to add device: %v", err)
	}

	handler := &Handler{
		reg:    mockRegister,
		logger: logger,
	}

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/devices/192.168.1.100:8080", nil)

	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = append(c.Params, gin.Param{Key: "address", Value: "192.168.1.100:8080"})

	handler.GetDevice(c)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response["status"] != "UP" {
		t.Errorf("Expected status UP, got %v", response["status"])
	}

	// Verify GetDevice was called
	if mockRegister.GetDeviceCalls != 1 {
		t.Errorf("Expected GetDevice to be called once, got %d calls", mockRegister.GetDeviceCalls)
	}
}

// TestGetDeviceNotFound tests retrieving non-existent device
func TestGetDeviceNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := log.New(os.Stdout, "test: ", log.LstdFlags)

	mockRegister := NewMockRegister(logger)
	handler := &Handler{
		reg:    mockRegister,
		logger: logger,
	}

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/devices/nonexistent", nil)

	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = append(c.Params, gin.Param{Key: "address", Value: "nonexistent"})

	handler.GetDevice(c)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}

	// Verify GetDevice was called
	if mockRegister.GetDeviceCalls != 1 {
		t.Errorf("Expected GetDevice to be called once, got %d calls", mockRegister.GetDeviceCalls)
	}
}

// TestGetDeviceOfflineStatus tests retrieving a device that is offline
func TestGetDeviceOfflineStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := log.New(os.Stdout, "test: ", log.LstdFlags)

	mockRegister := NewMockRegister(logger)
	testDevice := model.DeviceInfo{
		Addr:         "192.168.1.100:9000",
		OnlineStatus: false,
		LastCheck:    time.Now(),
		Latency:      5000 * time.Millisecond,
	}

	if err := mockRegister.AddDevice(testDevice); err != nil {
		t.Fatalf("Failed to add device: %v", err)
	}

	handler := &Handler{
		reg:    mockRegister,
		logger: logger,
	}

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/devices/192.168.1.100:9000", nil)

	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = append(c.Params, gin.Param{Key: "address", Value: "192.168.1.100:9000"})

	handler.GetDevice(c)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response["status"] != "DOWN" {
		t.Errorf("Expected status DOWN, got %v", response["status"])
	}
}

// TestHealthCheckLogic tests the health check logic
func TestHealthCheckLogic(t *testing.T) {
	testCases := []struct {
		name     string
		online   bool
		expected string
	}{
		{"DeviceOnline", true, "UP"},
		{"DeviceOffline", false, "DOWN"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			device := model.DeviceInfo{
				Addr:         "test:8080",
				OnlineStatus: tc.online,
				LastCheck:    time.Now(),
				Latency:      50 * time.Millisecond,
			}

			if device.Status() != tc.expected {
				t.Errorf("Expected status %s, got %s", tc.expected, device.Status())
			}
		})
	}
}

// TestMultipleDevices tests adding and retrieving multiple devices
func TestMultipleDevices(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := log.New(os.Stdout, "test: ", log.LstdFlags)

	mockRegister := NewMockRegister(logger)
	handler := &Handler{
		reg:    mockRegister,
		logger: logger,
	}

	// Add multiple devices
	devices := []string{
		"192.168.1.100:8080",
		"192.168.1.101:8080",
		"192.168.1.102:8080",
	}

	for _, addr := range devices {
		payload := map[string]string{"address": addr}
		body, _ := json.Marshal(payload)

		w := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "/devices", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")

		c, _ := gin.CreateTestContext(w)
		c.Request = req

		handler.AddDevice(c)

		if w.Code != http.StatusOK {
			t.Errorf("Failed to add device %s, status %d", addr, w.Code)
		}
	}

	// Verify all devices were added
	if mockRegister.AddDeviceCalls != 3 {
		t.Errorf("Expected 3 AddDevice calls, got %d", mockRegister.AddDeviceCalls)
	}

	if len(mockRegister.devices) != 3 {
		t.Errorf("Expected 3 devices in mock, got %d", len(mockRegister.devices))
	}
}

// TestGetAllDevices tests retrieving all devices
func TestGetAllDevices(t *testing.T) {
	logger := log.New(os.Stdout, "test: ", log.LstdFlags)

	mockRegister := NewMockRegister(logger)

	// Add test devices
	devices := []model.DeviceInfo{
		{Addr: "192.168.1.100:8080", OnlineStatus: true},
		{Addr: "192.168.1.101:8080", OnlineStatus: false},
		{Addr: "192.168.1.102:8080", OnlineStatus: true},
	}

	for _, dev := range devices {
		err := mockRegister.AddDevice(dev)
		if err != nil {
			logger.Printf("Error adding device %s: %v", dev.Addr, err)
		}
	}

	// Call GetAllDevices
	allDevices, err := mockRegister.GetAllDevices()

	if err != nil {
		t.Errorf("GetAllDevices returned error: %v", err)
	}

	if len(allDevices) != 3 {
		t.Errorf("Expected 3 devices, got %d", len(allDevices))
	}

	if mockRegister.GetAllDevicesCalls != 1 {
		t.Errorf("Expected GetAllDevices to be called once, got %d calls", mockRegister.GetAllDevicesCalls)
	}
}
