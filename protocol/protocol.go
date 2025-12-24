package protocol

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// MessageType represents the type of UCP message
type MessageType string

const (
	// Message types
	MSG    MessageType = "MSG"
	FILE   MessageType = "FILE"
	JOIN   MessageType = "JOIN"
	LEAVE  MessageType = "LEAVE"
	PING   MessageType = "PING"
	PONG   MessageType = "PONG"
	ACK    MessageType = "ACK"
	RESUME MessageType = "RESUME"
)

const (
	// Fixed chunk size for file transfers (64KB)
	ChunkSize = 65536
)

// Message represents a basic UCP message
type Message struct {
	Type     MessageType
	ID       uint64
	Username string
	Content  string
}

// FileChunk represents a file transfer chunk
type FileChunk struct {
	ID          uint64
	Username    string
	Filename    string
	FileSize    int64
	ChunkNum    int
	TotalChunks int
	Data        []byte
}

// JoinMessage represents a client joining
type JoinMessage struct {
	Type     MessageType
	Username string
}

// LeaveMessage represents a client leaving
type LeaveMessage struct {
	Type     MessageType
	Username string
}

// ResumeMessage represents a resume request
type ResumeMessage struct {
	Type        MessageType
	Username    string
	Filename    string
	LastChunkID uint64
}

// ACKMessage represents an acknowledgment
type ACKMessage struct {
	Type MessageType
	ID   uint64
}

// ParseMessage parses a raw message string into appropriate message type
func ParseMessage(rawMsg string) (interface{}, error) {
	parts := strings.Fields(rawMsg)
	if len(parts) < 1 {
		return nil, fmt.Errorf("invalid message format")
	}

	msgType := MessageType(parts[0])

	switch msgType {
	case JOIN:
		if len(parts) < 2 {
			return nil, fmt.Errorf("JOIN message requires username")
		}
		return &JoinMessage{
			Type:     JOIN,
			Username: parts[1],
		}, nil

	case LEAVE:
		if len(parts) < 2 {
			return nil, fmt.Errorf("LEAVE message requires username")
		}
		return &LeaveMessage{
			Type:     LEAVE,
			Username: parts[1],
		}, nil

	case MSG:
		if len(parts) < 4 {
			return nil, fmt.Errorf("MSG message requires username_length, username, message_length, message")
		}

		_, err := strconv.Atoi(parts[1])
		if err != nil {
			return nil, fmt.Errorf("invalid username length: %v", err)
		}

		_, err = strconv.Atoi(parts[3])
		if err != nil {
			return nil, fmt.Errorf("invalid message length: %v", err)
		}

		if len(parts) < 4 {
			return nil, fmt.Errorf("message content too short")
		}

		username := parts[2]
		// Reconstruct the message from the remaining parts
		message := strings.Join(parts[4:], " ")

		return &Message{
			Type:     MSG,
			Username: username,
			Content:  message,
		}, nil

	case FILE:
		if len(parts) < 8 {
			return nil, fmt.Errorf("FILE message requires username_length, username, filename_length, filename, filesize, chunk_num, total_chunks")
		}

		_, err := strconv.Atoi(parts[1])
		if err != nil {
			return nil, fmt.Errorf("invalid username length: %v", err)
		}

		_, err = strconv.Atoi(parts[3])
		if err != nil {
			return nil, fmt.Errorf("invalid filename length: %v", err)
		}

		fileSize, err := strconv.ParseInt(parts[5], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid file size: %v", err)
		}

		chunkNum, err := strconv.Atoi(parts[6])
		if err != nil {
			return nil, fmt.Errorf("invalid chunk number: %v", err)
		}

		totalChunks, err := strconv.Atoi(parts[7])
		if err != nil {
			return nil, fmt.Errorf("invalid total chunks: %v", err)
		}

		username := parts[2]
		filename := parts[4]

		// For FILE messages, we expect additional data after the header
		// This will be handled by the transport layer
		return &FileChunk{
			Username:    username,
			Filename:    filename,
			FileSize:    fileSize,
			ChunkNum:    chunkNum,
			TotalChunks: totalChunks,
		}, nil

	case ACK:
		if len(parts) < 2 {
			return nil, fmt.Errorf("ACK message requires ID")
		}

		id, err := strconv.ParseUint(parts[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid ACK ID: %v", err)
		}

		return &ACKMessage{
			Type: ACK,
			ID:   id,
		}, nil

	case RESUME:
		if len(parts) < 4 {
			return nil, fmt.Errorf("RESUME message requires username, filename, last_chunk_id")
		}

		lastChunkID, err := strconv.ParseUint(parts[3], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid last chunk ID: %v", err)
		}

		return &ResumeMessage{
			Type:        RESUME,
			Username:    parts[1],
			Filename:    parts[2],
			LastChunkID: lastChunkID,
		}, nil

	case PING, PONG:
		return &Message{
			Type: msgType,
		}, nil

	default:
		return nil, fmt.Errorf("unknown message type: %s", msgType)
	}
}

// SerializeMessage converts a message to its string representation
func SerializeMessage(msg interface{}) (string, error) {
	switch m := msg.(type) {
	case *JoinMessage:
		return fmt.Sprintf("JOIN %s", m.Username), nil

	case *LeaveMessage:
		return fmt.Sprintf("LEAVE %s", m.Username), nil

	case *Message:
		if m.Type == MSG {
			return fmt.Sprintf("MSG %d %s %d %s", len(m.Username), m.Username, len(m.Content), m.Content), nil
		}
		return string(m.Type), nil

	case *FileChunk:
		return fmt.Sprintf("FILE %d %s %d %s %d %d %d",
			len(m.Username), m.Username, len(m.Filename), m.Filename,
			m.FileSize, m.ChunkNum, m.TotalChunks), nil

	case *ACKMessage:
		return fmt.Sprintf("ACK %d", m.ID), nil

	case *ResumeMessage:
		return fmt.Sprintf("RESUME %s %s %d", m.Username, m.Filename, m.LastChunkID), nil

	default:
		return "", fmt.Errorf("unknown message type for serialization")
	}
}

// GenerateID generates a unique message ID (simple implementation)
func GenerateID() uint64 {
	// Use a simple timestamp-based approach
	return uint64(time.Now().UnixNano())
}

// CalculateChunks calculates the number of chunks needed for a file
func CalculateChunks(fileSize int64) int {
	chunks := int(fileSize / ChunkSize)
	if fileSize%ChunkSize != 0 {
		chunks++
	}
	return chunks
}

// IsValidMessageType checks if a message type is valid
func IsValidMessageType(msgType string) bool {
	validTypes := []MessageType{MSG, FILE, JOIN, LEAVE, PING, PONG, ACK, RESUME}
	for _, validType := range validTypes {
		if MessageType(msgType) == validType {
			return true
		}
	}
	return false
}

// ReadFileChunkData reads the binary data portion of a FILE message
func ReadFileChunkData(data []byte) ([]byte, error) {
	// The data should contain the actual file chunk bytes
	// This is a simple implementation - in practice, you might want to validate the data
	return data, nil
}

// WriteFileChunkData writes binary data for a FILE message
func WriteFileChunkData(data []byte) []byte {
	// Simply return the data as-is for now
	// In a more sophisticated implementation, you might add compression or encryption
	return data
}

// ValidateFileChunk validates a file chunk
func ValidateFileChunk(chunk *FileChunk) error {
	if chunk.Username == "" {
		return fmt.Errorf("username cannot be empty")
	}
	if chunk.Filename == "" {
		return fmt.Errorf("filename cannot be empty")
	}
	if chunk.FileSize < 0 {
		return fmt.Errorf("file size cannot be negative")
	}
	if chunk.ChunkNum < 0 {
		return fmt.Errorf("chunk number cannot be negative")
	}
	if chunk.TotalChunks <= 0 {
		return fmt.Errorf("total chunks must be positive")
	}
	if chunk.ChunkNum >= chunk.TotalChunks {
		return fmt.Errorf("chunk number must be less than total chunks")
	}
	if len(chunk.Data) > ChunkSize {
		return fmt.Errorf("chunk data exceeds maximum chunk size")
	}
	return nil
}

// CreateFileChunk creates a new file chunk with validation
func CreateFileChunk(username, filename string, fileSize int64, chunkNum, totalChunks int, data []byte) (*FileChunk, error) {
	chunk := &FileChunk{
		ID:          GenerateID(),
		Username:    username,
		Filename:    filename,
		FileSize:    fileSize,
		ChunkNum:    chunkNum,
		TotalChunks: totalChunks,
		Data:        data,
	}

	if err := ValidateFileChunk(chunk); err != nil {
		return nil, err
	}

	return chunk, nil
}

// SplitFileIntoChunks splits a file into chunks of the specified size
func SplitFileIntoChunks(data []byte, username, filename string) ([]*FileChunk, error) {
	fileSize := int64(len(data))
	totalChunks := CalculateChunks(fileSize)
	chunks := make([]*FileChunk, 0, totalChunks)

	for i := 0; i < totalChunks; i++ {
		start := i * ChunkSize
		end := start + ChunkSize
		if end > len(data) {
			end = len(data)
		}

		chunkData := data[start:end]
		chunk, err := CreateFileChunk(username, filename, fileSize, i, totalChunks, chunkData)
		if err != nil {
			return nil, err
		}

		chunks = append(chunks, chunk)
	}

	return chunks, nil
}

// CombineChunks combines file chunks back into the original file data
func CombineChunks(chunks []*FileChunk) ([]byte, error) {
	if len(chunks) == 0 {
		return nil, fmt.Errorf("no chunks to combine")
	}

	// Sort chunks by chunk number
	for i := 0; i < len(chunks)-1; i++ {
		for j := i + 1; j < len(chunks); j++ {
			if chunks[i].ChunkNum > chunks[j].ChunkNum {
				chunks[i], chunks[j] = chunks[j], chunks[i]
			}
		}
	}

	// Validate chunk sequence
	for i, chunk := range chunks {
		if chunk.ChunkNum != i {
			return nil, fmt.Errorf("missing chunk %d", i)
		}
	}

	// Combine data
	var result bytes.Buffer
	for _, chunk := range chunks {
		result.Write(chunk.Data)
	}

	return result.Bytes(), nil
}
