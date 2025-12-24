package tracking

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"sync"
	"time"
)

// ActivityType represents the type of activity
type ActivityType string

const (
	ActivityConnection ActivityType = "CONNECTION"
	ActivityJoin       ActivityType = "JOIN"
	ActivityLeave      ActivityType = "LEAVE"
	ActivityMessage    ActivityType = "MESSAGE"
	ActivityFile       ActivityType = "FILE"
	ActivityResume     ActivityType = "RESUME"
	ActivityError      ActivityType = "ERROR"
)

// Activity represents a tracked activity
type Activity struct {
	Timestamp time.Time   `json:"timestamp"`
	Type      ActivityType `json:"type"`
	Username  string      `json:"username,omitempty"`
	IP        string      `json:"ip"`
	Data      interface{} `json:"data,omitempty"`
}

// Tracker tracks all server activities
type Tracker struct {
	file        *os.File
	encoder     *json.Encoder
	activities  []Activity
	mutex       sync.RWMutex
	maxStored   int // Maximum activities to keep in memory
	logFilePath string
}

// NewTracker creates a new activity tracker
func NewTracker(logFilePath string) (*Tracker, error) {
	// Create logs directory if it doesn't exist
	if err := os.MkdirAll("logs", 0755); err != nil {
		return nil, fmt.Errorf("failed to create logs directory: %v", err)
	}

	// Open or create log file
	fullPath := "logs/" + logFilePath
	if logFilePath == "" {
		fullPath = "logs/activity.log"
	}

	file, err := os.OpenFile(fullPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return nil, fmt.Errorf("failed to open log file: %v", err)
	}

	tracker := &Tracker{
		file:        file,
		encoder:     json.NewEncoder(file),
		activities:  make([]Activity, 0),
		maxStored:   1000, // Keep last 1000 activities in memory
		logFilePath: fullPath,
	}

	log.Printf("Activity tracking started: %s", fullPath)
	return tracker, nil
}

// Log logs an activity
func (t *Tracker) Log(activityType ActivityType, username, ip string, data interface{}) {
	activity := Activity{
		Timestamp: time.Now(),
		Type:      activityType,
		Username:  username,
		IP:        ip,
		Data:      data,
	}

	// Write to file
	t.mutex.Lock()
	if err := t.encoder.Encode(activity); err != nil {
		log.Printf("Failed to write activity to log: %v", err)
	}
	t.file.Sync() // Ensure data is written

	// Store in memory (with limit)
	t.activities = append(t.activities, activity)
	if len(t.activities) > t.maxStored {
		t.activities = t.activities[1:] // Remove oldest
	}
	t.mutex.Unlock()

	// Also log to console
	log.Printf("[TRACK] %s | %s | %s | %s", activityType, username, ip, formatData(data))
}

// formatData formats data for console output
func formatData(data interface{}) string {
	if data == nil {
		return ""
	}
	switch v := data.(type) {
	case string:
		return v
	case map[string]interface{}:
		result := ""
		for k, val := range v {
			result += fmt.Sprintf("%s=%v ", k, val)
		}
		return result
	default:
		return fmt.Sprintf("%v", v)
	}
}

// LogConnection logs a connection event
func (t *Tracker) LogConnection(ip string, connected bool) {
	status := "CONNECTED"
	if !connected {
		status = "DISCONNECTED"
	}
	t.Log(ActivityConnection, "", ip, map[string]interface{}{
		"status": status,
	})
}

// LogJoin logs a join event
func (t *Tracker) LogJoin(username, ip string) {
	t.Log(ActivityJoin, username, ip, map[string]interface{}{
		"action": "joined",
	})
}

// LogLeave logs a leave event
func (t *Tracker) LogLeave(username, ip string) {
	t.Log(ActivityLeave, username, ip, map[string]interface{}{
		"action": "left",
	})
}

// LogMessage logs a message event
func (t *Tracker) LogMessage(username, ip, message string) {
	t.Log(ActivityMessage, username, ip, map[string]interface{}{
		"content": message,
	})
}

// LogFile logs a file transfer event
func (t *Tracker) LogFile(username, ip, filename string, chunkNum, totalChunks int, fileSize int64) {
	t.Log(ActivityFile, username, ip, map[string]interface{}{
		"filename":    filename,
		"chunk":       chunkNum,
		"total_chunks": totalChunks,
		"file_size":   fileSize,
	})
}

// LogFileComplete logs a completed file transfer
func (t *Tracker) LogFileComplete(username, ip, filename string, fileSize int64) {
	t.Log(ActivityFile, username, ip, map[string]interface{}{
		"filename":  filename,
		"file_size": fileSize,
		"status":    "completed",
	})
}

// LogError logs an error event
func (t *Tracker) LogError(ip, errorMsg string) {
	t.Log(ActivityError, "", ip, map[string]interface{}{
		"error": errorMsg,
	})
}

// GetRecentActivities returns recent activities
func (t *Tracker) GetRecentActivities(limit int) []Activity {
	t.mutex.RLock()
	defer t.mutex.RUnlock()

	if limit > len(t.activities) {
		limit = len(t.activities)
	}

	// Return most recent activities
	start := len(t.activities) - limit
	if start < 0 {
		start = 0
	}
	
	recent := make([]Activity, limit)
	copy(recent, t.activities[start:])
	return recent
}

// GetActivitiesByUsername returns activities for a specific username
func (t *Tracker) GetActivitiesByUsername(username string) []Activity {
	t.mutex.RLock()
	defer t.mutex.RUnlock()

	var filtered []Activity
	for _, activity := range t.activities {
		if activity.Username == username {
			filtered = append(filtered, activity)
		}
	}
	return filtered
}

// GetActivitiesByIP returns activities for a specific IP
func (t *Tracker) GetActivitiesByIP(ip string) []Activity {
	t.mutex.RLock()
	defer t.mutex.RUnlock()

	var filtered []Activity
	for _, activity := range t.activities {
		if activity.IP == ip {
			filtered = append(filtered, activity)
		}
	}
	return filtered
}

// Close closes the tracker and log file
func (t *Tracker) Close() error {
	t.mutex.Lock()
	defer t.mutex.Unlock()

	if t.file != nil {
		return t.file.Close()
	}
	return nil
}

// ExtractIP extracts IP address from net.Addr
func ExtractIP(addr net.Addr) string {
	if addr == nil {
		return "unknown"
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return addr.String()
	}
	return host
}



