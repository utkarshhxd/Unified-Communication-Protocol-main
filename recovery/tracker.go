package recovery

import (
	"fmt"
	"sync"
	"ucp/protocol"
)

// ChunkTracker tracks file transfer progress for recovery
type ChunkTracker struct {
	// Map of filename -> last received chunk ID
	lastChunkIDs map[string]uint64
	// Map of filename -> total chunks
	totalChunks map[string]int
	// Map of filename -> file size
	fileSizes map[string]int64
	// Map of filename -> username
	fileOwners map[string]string
	// Map of filename -> chunk status (received chunks)
	chunkStatus map[string]map[int]bool
	// Mutex for thread safety
	mutex sync.RWMutex
}

// NewChunkTracker creates a new chunk tracker
func NewChunkTracker() *ChunkTracker {
	return &ChunkTracker{
		lastChunkIDs: make(map[string]uint64),
		totalChunks:  make(map[string]int),
		fileSizes:    make(map[string]int64),
		fileOwners:   make(map[string]string),
		chunkStatus:  make(map[string]map[int]bool),
	}
}

// RegisterFile registers a new file transfer
func (ct *ChunkTracker) RegisterFile(filename, username string, fileSize int64, totalChunks int) {
	ct.mutex.Lock()
	defer ct.mutex.Unlock()

	ct.fileOwners[filename] = username
	ct.fileSizes[filename] = fileSize
	ct.totalChunks[filename] = totalChunks
	ct.lastChunkIDs[filename] = 0
	ct.chunkStatus[filename] = make(map[int]bool)
}

// UpdateChunkID marks a chunk as received
func (ct *ChunkTracker) UpdateChunkID(filename string, chunkID uint64, chunkNum int) error {
	ct.mutex.Lock()
	defer ct.mutex.Unlock()

	// Check if file is registered
	if _, exists := ct.fileOwners[filename]; !exists {
		return fmt.Errorf("file %s not registered", filename)
	}

	// Update last chunk ID
	if chunkID > ct.lastChunkIDs[filename] {
		ct.lastChunkIDs[filename] = chunkID
	}

	// Mark chunk as received
	ct.chunkStatus[filename][chunkNum] = true

	return nil
}

// GetLastChunkID returns the last received chunk ID for a file
func (ct *ChunkTracker) GetLastChunkID(filename string) (uint64, error) {
	ct.mutex.RLock()
	defer ct.mutex.RUnlock()

	lastChunkID, exists := ct.lastChunkIDs[filename]
	if !exists {
		return 0, fmt.Errorf("file %s not found", filename)
	}

	return lastChunkID, nil
}

// GetMissingChunks returns the list of missing chunks for a file
func (ct *ChunkTracker) GetMissingChunks(filename string) ([]int, error) {
	ct.mutex.RLock()
	defer ct.mutex.RUnlock()

	// Check if file is registered
	totalChunks, exists := ct.totalChunks[filename]
	if !exists {
		return nil, fmt.Errorf("file %s not found", filename)
	}

	chunkStatus, exists := ct.chunkStatus[filename]
	if !exists {
		return nil, fmt.Errorf("chunk status for file %s not found", filename)
	}

	var missingChunks []int
	for i := 0; i < totalChunks; i++ {
		if !chunkStatus[i] {
			missingChunks = append(missingChunks, i)
		}
	}

	return missingChunks, nil
}

// IsFileComplete checks if all chunks for a file have been received
func (ct *ChunkTracker) IsFileComplete(filename string) (bool, error) {
	ct.mutex.RLock()
	defer ct.mutex.RUnlock()

	// Check if file is registered
	totalChunks, exists := ct.totalChunks[filename]
	if !exists {
		return false, fmt.Errorf("file %s not found", filename)
	}

	chunkStatus, exists := ct.chunkStatus[filename]
	if !exists {
		return false, fmt.Errorf("chunk status for file %s not found", filename)
	}

	// Check if all chunks are received
	for i := 0; i < totalChunks; i++ {
		if !chunkStatus[i] {
			return false, nil
		}
	}

	return true, nil
}

// GetFileInfo returns information about a file transfer
func (ct *ChunkTracker) GetFileInfo(filename string) (FileInfo, error) {
	ct.mutex.RLock()
	defer ct.mutex.RUnlock()

	// Check if file is registered
	username, exists := ct.fileOwners[filename]
	if !exists {
		return FileInfo{}, fmt.Errorf("file %s not found", filename)
	}

	fileSize := ct.fileSizes[filename]
	totalChunks := ct.totalChunks[filename]
	lastChunkID := ct.lastChunkIDs[filename]

	// Count received chunks
	chunkStatus, exists := ct.chunkStatus[filename]
	if !exists {
		return FileInfo{}, fmt.Errorf("chunk status for file %s not found", filename)
	}

	receivedChunks := 0
	for _, received := range chunkStatus {
		if received {
			receivedChunks++
		}
	}

	return FileInfo{
		Filename:       filename,
		Username:       username,
		FileSize:       fileSize,
		TotalChunks:    totalChunks,
		ReceivedChunks: receivedChunks,
		LastChunkID:    lastChunkID,
		IsComplete:     receivedChunks == totalChunks,
	}, nil
}

// RemoveFile removes a file from tracking
func (ct *ChunkTracker) RemoveFile(filename string) {
	ct.mutex.Lock()
	defer ct.mutex.Unlock()

	delete(ct.fileOwners, filename)
	delete(ct.fileSizes, filename)
	delete(ct.totalChunks, filename)
	delete(ct.lastChunkIDs, filename)
	delete(ct.chunkStatus, filename)
}

// ListFiles returns a list of all tracked files
func (ct *ChunkTracker) ListFiles() []string {
	ct.mutex.RLock()
	defer ct.mutex.RUnlock()

	var files []string
	for filename := range ct.fileOwners {
		files = append(files, filename)
	}

	return files
}

// GetProgress returns the progress percentage for a file
func (ct *ChunkTracker) GetProgress(filename string) (float64, error) {
	ct.mutex.RLock()
	defer ct.mutex.RUnlock()

	// Check if file is registered
	totalChunks, exists := ct.totalChunks[filename]
	if !exists {
		return 0, fmt.Errorf("file %s not found", filename)
	}

	chunkStatus, exists := ct.chunkStatus[filename]
	if !exists {
		return 0, fmt.Errorf("chunk status for file %s not found", filename)
	}

	// Count received chunks
	receivedChunks := 0
	for _, received := range chunkStatus {
		if received {
			receivedChunks++
		}
	}

	if totalChunks == 0 {
		return 100.0, nil
	}

	return float64(receivedChunks) / float64(totalChunks) * 100.0, nil
}

// FileInfo contains information about a file transfer
type FileInfo struct {
	Filename       string
	Username       string
	FileSize       int64
	TotalChunks    int
	ReceivedChunks int
	LastChunkID    uint64
	IsComplete     bool
}

// GetFileOwner returns the username who owns the file
func (ct *ChunkTracker) GetFileOwner(filename string) (string, error) {
	ct.mutex.RLock()
	defer ct.mutex.RUnlock()

	username, exists := ct.fileOwners[filename]
	if !exists {
		return "", fmt.Errorf("file %s not found", filename)
	}

	return username, nil
}

// GetFileSize returns the size of a file
func (ct *ChunkTracker) GetFileSize(filename string) (int64, error) {
	ct.mutex.RLock()
	defer ct.mutex.RUnlock()

	fileSize, exists := ct.fileSizes[filename]
	if !exists {
		return 0, fmt.Errorf("file %s not found", filename)
	}

	return fileSize, nil
}

// GetTotalChunks returns the total number of chunks for a file
func (ct *ChunkTracker) GetTotalChunks(filename string) (int, error) {
	ct.mutex.RLock()
	defer ct.mutex.RUnlock()

	totalChunks, exists := ct.totalChunks[filename]
	if !exists {
		return 0, fmt.Errorf("file %s not found", filename)
	}

	return totalChunks, nil
}

// ResetFile resets the tracking for a file (useful for retry)
func (ct *ChunkTracker) ResetFile(filename string) error {
	ct.mutex.Lock()
	defer ct.mutex.Unlock()

	// Check if file is registered
	if _, exists := ct.fileOwners[filename]; !exists {
		return fmt.Errorf("file %s not found", filename)
	}

	// Reset tracking
	ct.lastChunkIDs[filename] = 0
	ct.chunkStatus[filename] = make(map[int]bool)

	return nil
}

// ValidateChunk validates a file chunk against the tracker
func (ct *ChunkTracker) ValidateChunk(chunk *protocol.FileChunk) error {
	ct.mutex.RLock()
	defer ct.mutex.RUnlock()

	// Check if file is registered
	if _, exists := ct.fileOwners[chunk.Filename]; !exists {
		// If it's the first chunk (chunk 0), allow it to be registered
		if chunk.ChunkNum == 0 {
			return nil
		}
		return fmt.Errorf("file %s not registered", chunk.Filename)
	}

	// Get the total chunks for this file
	totalChunks, exists := ct.totalChunks[chunk.Filename]
	if !exists {
		return fmt.Errorf("file %s not found in totalChunks", chunk.Filename)
	}

	// Validate chunk number
	if chunk.ChunkNum < 0 || chunk.ChunkNum >= totalChunks {
		return fmt.Errorf("invalid chunk number %d for file %s (total chunks: %d)", chunk.ChunkNum, chunk.Filename, totalChunks)
	}

	// Validate total chunks
	if chunk.TotalChunks != totalChunks {
		return fmt.Errorf("total chunks mismatch for file %s (expected: %d, got: %d)", chunk.Filename, totalChunks, chunk.TotalChunks)
	}

	// Validate file size
	fileSize, exists := ct.fileSizes[chunk.Filename]
	if !exists {
		return fmt.Errorf("file %s not found in fileSizes", chunk.Filename)
	}
	if chunk.FileSize != fileSize {
		return fmt.Errorf("file size mismatch for file %s (expected: %d, got: %d)", chunk.Filename, fileSize, chunk.FileSize)
	}

	return nil
}

// GetNextChunkToSend returns the next chunk that should be sent for a file
func (ct *ChunkTracker) GetNextChunkToSend(filename string) (int, error) {
	ct.mutex.RLock()
	defer ct.mutex.RUnlock()

	// Check if file is registered
	totalChunks, exists := ct.totalChunks[filename]
	if !exists {
		return -1, fmt.Errorf("file %s not found", filename)
	}

	chunkStatus, exists := ct.chunkStatus[filename]
	if !exists {
		return -1, fmt.Errorf("chunk status for file %s not found", filename)
	}

	// Find the first missing chunk
	for i := 0; i < totalChunks; i++ {
		if !chunkStatus[i] {
			return i, nil
		}
	}

	// All chunks are present
	return -1, nil
}

// GetChunkRange returns a range of chunks that need to be sent
func (ct *ChunkTracker) GetChunkRange(filename string, startChunk, endChunk int) ([]int, error) {
	ct.mutex.RLock()
	defer ct.mutex.RUnlock()

	// Check if file is registered
	totalChunks, exists := ct.totalChunks[filename]
	if !exists {
		return nil, fmt.Errorf("file %s not found", filename)
	}

	chunkStatus, exists := ct.chunkStatus[filename]
	if !exists {
		return nil, fmt.Errorf("chunk status for file %s not found", filename)
	}

	// Validate range
	if startChunk < 0 || endChunk >= totalChunks || startChunk > endChunk {
		return nil, fmt.Errorf("invalid chunk range %d-%d for file %s", startChunk, endChunk, filename)
	}

	var missingChunks []int
	for i := startChunk; i <= endChunk; i++ {
		if !chunkStatus[i] {
			missingChunks = append(missingChunks, i)
		}
	}

	return missingChunks, nil
}
