package handlers

import (
	"fmt"
	"log"
	"sync"
	"time"
	"ucp/protocol"
	"ucp/recovery"
	"ucp/tracking"
	"ucp/transport"
)

// Client represents a connected client
type Client struct {
	Username    string
	Connection  *transport.Connection
	IP          string
	ConnectedAt time.Time
}

// ServerHandlers handles all server-side message processing
type ServerHandlers struct {
	clients      map[string]*Client
	chunkTracker *recovery.ChunkTracker
	tracker      *tracking.Tracker
	mutex        sync.RWMutex
}

// NewServerHandlers creates a new server handlers instance
func NewServerHandlers() *ServerHandlers {
	tracker, err := tracking.NewTracker("activity.log")
	if err != nil {
		log.Printf("Warning: Failed to initialize activity tracker: %v", err)
		// Continue without tracker if it fails
	}

	return &ServerHandlers{
		clients:      make(map[string]*Client),
		chunkTracker: recovery.NewChunkTracker(),
		tracker:      tracker,
	}
}

// HandleJoin handles a client joining the server
func (sh *ServerHandlers) HandleJoin(conn *transport.Connection, joinMsg *protocol.JoinMessage) error {
	sh.mutex.Lock()
	defer sh.mutex.Unlock()

	username := joinMsg.Username
	ip := tracking.ExtractIP(conn.RemoteAddr())

	// Check if username is already taken
	if _, exists := sh.clients[username]; exists {
		if sh.tracker != nil {
			sh.tracker.LogError(ip, fmt.Sprintf("username %s already taken", username))
		}
		return fmt.Errorf("username %s is already taken", username)
	}

	// Register the client
	client := &Client{
		Username:    username,
		Connection:  conn,
		IP:          ip,
		ConnectedAt: time.Now(),
	}
	sh.clients[username] = client

	// Send acknowledgment
	ackMsg := &protocol.ACKMessage{
		Type: protocol.ACK,
		ID:   protocol.GenerateID(),
	}
	if err := conn.WriteMessage(ackMsg); err != nil {
		return fmt.Errorf("failed to send join ACK: %v", err)
	}

	// Broadcast join notification to other clients
	sh.broadcastToOthers(username, joinMsg)

	log.Printf("Client %s joined from %s", username, ip)
	if sh.tracker != nil {
		sh.tracker.LogJoin(username, ip)
	}
	return nil
}

// HandleLeave handles a client leaving the server
func (sh *ServerHandlers) HandleLeave(conn *transport.Connection, leaveMsg *protocol.LeaveMessage) error {
	sh.mutex.Lock()
	defer sh.mutex.Unlock()

	username := leaveMsg.Username
	ip := tracking.ExtractIP(conn.RemoteAddr())

	// Get client info before removing
	client, exists := sh.clients[username]
	if exists {
		ip = client.IP
	}

	// Remove the client
	delete(sh.clients, username)

	// Broadcast leave notification to other clients
	sh.broadcastToOthers(username, leaveMsg)

	log.Printf("Client %s left from %s", username, ip)
	if sh.tracker != nil {
		sh.tracker.LogLeave(username, ip)
	}
	return nil
}

// HandleMessage handles a chat message
func (sh *ServerHandlers) HandleMessage(conn *transport.Connection, msg *protocol.Message) error {
	sh.mutex.RLock()
	defer sh.mutex.RUnlock()

	username := msg.Username

	// Verify the client exists
	client, exists := sh.clients[username]
	if !exists {
		ip := tracking.ExtractIP(conn.RemoteAddr())
		if sh.tracker != nil {
			sh.tracker.LogError(ip, fmt.Sprintf("client %s not found", username))
		}
		return fmt.Errorf("client %s not found", username)
	}

	ip := client.IP

	// Broadcast message to all other clients
	sh.broadcastToOthers(username, msg)

	log.Printf("Message from %s (%s): %s", username, ip, msg.Content)
	if sh.tracker != nil {
		sh.tracker.LogMessage(username, ip, msg.Content)
	}
	return nil
}

// HandleFile handles a file transfer chunk
func (sh *ServerHandlers) HandleFile(conn *transport.Connection, chunk *protocol.FileChunk) error {
	sh.mutex.RLock()
	defer sh.mutex.RUnlock()

	username := chunk.Username
	filename := chunk.Filename

	// Verify the client exists
	if _, exists := sh.clients[username]; !exists {
		return fmt.Errorf("client %s not found", username)
	}

	// Register file if it's the first chunk
	if chunk.ChunkNum == 0 {
		sh.chunkTracker.RegisterFile(filename, username, chunk.FileSize, chunk.TotalChunks)
		// Skip validation for the first chunk since it's being registered
	} else {
		// Validate the chunk for subsequent chunks
		if err := sh.chunkTracker.ValidateChunk(chunk); err != nil {
			return fmt.Errorf("invalid chunk: %v", err)
		}
	}

	// Update chunk tracking
	if err := sh.chunkTracker.UpdateChunkID(filename, chunk.ID, chunk.ChunkNum); err != nil {
		return fmt.Errorf("failed to update chunk tracking: %v", err)
	}

	// Get client IP
	client, exists := sh.clients[username]
	ip := "unknown"
	if exists {
		ip = client.IP
	}

	// Broadcast chunk to all other clients
	sh.broadcastToOthers(username, chunk)

	log.Printf("File chunk %d/%d for %s from %s (%s)", chunk.ChunkNum+1, chunk.TotalChunks, filename, username, ip)
	if sh.tracker != nil {
		sh.tracker.LogFile(username, ip, filename, chunk.ChunkNum, chunk.TotalChunks, chunk.FileSize)
	}

	// Check if file transfer is complete
	complete, err := sh.chunkTracker.IsFileComplete(filename)
	if err != nil {
		return fmt.Errorf("failed to check file completion: %v", err)
	}

	if complete {
		log.Printf("File transfer complete: %s from %s", filename, username)
		if sh.tracker != nil {
			sh.tracker.LogFileComplete(username, ip, filename, chunk.FileSize)
		}
		// Optionally clean up tracking data after some time
		// sh.chunkTracker.RemoveFile(filename)
	}

	return nil
}

// HandleResume handles a resume request
func (sh *ServerHandlers) HandleResume(conn *transport.Connection, resumeMsg *protocol.ResumeMessage) error {
	sh.mutex.RLock()
	defer sh.mutex.RUnlock()

	username := resumeMsg.Username
	filename := resumeMsg.Filename
	_ = resumeMsg.LastChunkID // Acknowledge but don't use yet

	// Verify the client exists
	if _, exists := sh.clients[username]; !exists {
		return fmt.Errorf("client %s not found", username)
	}

	// Get missing chunks
	missingChunks, err := sh.chunkTracker.GetMissingChunks(filename)
	if err != nil {
		return fmt.Errorf("failed to get missing chunks: %v", err)
	}

	// Send resume response with missing chunks
	// For now, we'll send a simple ACK and let the client request specific chunks
	ackMsg := &protocol.ACKMessage{
		Type: protocol.ACK,
		ID:   protocol.GenerateID(),
	}
	if err := conn.WriteMessage(ackMsg); err != nil {
		return fmt.Errorf("failed to send resume ACK: %v", err)
	}

	log.Printf("Resume request from %s for file %s, missing chunks: %v", username, filename, missingChunks)
	return nil
}

// HandleACK handles an acknowledgment message
func (sh *ServerHandlers) HandleACK(conn *transport.Connection, ackMsg *protocol.ACKMessage) error {
	// ACK messages are typically handled by the client side
	// Server doesn't need to do anything special with them
	log.Printf("Received ACK for message ID: %d", ackMsg.ID)
	return nil
}

// HandlePing handles a ping message
func (sh *ServerHandlers) HandlePing(conn *transport.Connection, pingMsg *protocol.Message) error {
	// Send pong response
	pongMsg := &protocol.Message{
		Type: protocol.PONG,
	}
	if err := conn.WriteMessage(pongMsg); err != nil {
		return fmt.Errorf("failed to send pong: %v", err)
	}

	return nil
}

// HandlePong handles a pong message
func (sh *ServerHandlers) HandlePong(conn *transport.Connection, pongMsg *protocol.Message) error {
	// Pong messages are typically handled by the client side
	// Server doesn't need to do anything special with them
	log.Printf("Received pong from %s", conn.RemoteAddr())
	return nil
}

// broadcastToOthers broadcasts a message to all clients except the sender
func (sh *ServerHandlers) broadcastToOthers(senderUsername string, msg interface{}) {
	for username, client := range sh.clients {
		if username != senderUsername {
			if err := client.Connection.WriteMessage(msg); err != nil {
				log.Printf("Failed to send message to client %s: %v", username, err)
				// Optionally remove the client if connection is broken
				delete(sh.clients, username)
			}
		}
	}
}

// broadcastToAll broadcasts a message to all clients including the sender
func (sh *ServerHandlers) broadcastToAll(msg interface{}) {
	sh.mutex.RLock()
	defer sh.mutex.RUnlock()

	for username, client := range sh.clients {
		if err := client.Connection.WriteMessage(msg); err != nil {
			log.Printf("Failed to send message to client %s: %v", username, err)
			// Optionally remove the client if connection is broken
			delete(sh.clients, username)
		}
	}
}

// GetClientCount returns the number of connected clients
func (sh *ServerHandlers) GetClientCount() int {
	sh.mutex.RLock()
	defer sh.mutex.RUnlock()

	return len(sh.clients)
}

// GetClients returns a list of connected client usernames
func (sh *ServerHandlers) GetClients() []string {
	sh.mutex.RLock()
	defer sh.mutex.RUnlock()

	var clients []string
	for username := range sh.clients {
		clients = append(clients, username)
	}

	return clients
}

// GetClient returns a client by username
func (sh *ServerHandlers) GetClient(username string) (*Client, bool) {
	sh.mutex.RLock()
	defer sh.mutex.RUnlock()

	client, exists := sh.clients[username]
	return client, exists
}

// RemoveClient removes a client from the server
func (sh *ServerHandlers) RemoveClient(username string) {
	sh.mutex.Lock()
	defer sh.mutex.Unlock()

	delete(sh.clients, username)
	log.Printf("Removed client %s", username)
}

// GetFileInfo returns information about a file transfer
func (sh *ServerHandlers) GetFileInfo(filename string) (recovery.FileInfo, error) {
	return sh.chunkTracker.GetFileInfo(filename)
}

// ListFiles returns a list of all tracked files
func (sh *ServerHandlers) ListFiles() []string {
	return sh.chunkTracker.ListFiles()
}

// GetChunkTracker returns the chunk tracker instance
func (sh *ServerHandlers) GetChunkTracker() *recovery.ChunkTracker {
	return sh.chunkTracker
}

// HandleMessageDispatch dispatches a message to the appropriate handler
func (sh *ServerHandlers) HandleMessageDispatch(conn *transport.Connection, msg interface{}) error {
	switch m := msg.(type) {
	case *protocol.JoinMessage:
		return sh.HandleJoin(conn, m)
	case *protocol.LeaveMessage:
		return sh.HandleLeave(conn, m)
	case *protocol.Message:
		if m.Type == protocol.MSG {
			return sh.HandleMessage(conn, m)
		} else if m.Type == protocol.PING {
			return sh.HandlePing(conn, m)
		} else if m.Type == protocol.PONG {
			return sh.HandlePong(conn, m)
		}
	case *protocol.FileChunk:
		return sh.HandleFile(conn, m)
	case *protocol.ResumeMessage:
		return sh.HandleResume(conn, m)
	case *protocol.ACKMessage:
		return sh.HandleACK(conn, m)
	default:
		return fmt.Errorf("unknown message type: %T", msg)
	}

	return nil
}

// GetTracker returns the activity tracker
func (sh *ServerHandlers) GetTracker() *tracking.Tracker {
	return sh.tracker
}

// Shutdown gracefully shuts down the server
func (sh *ServerHandlers) Shutdown() {
	sh.mutex.Lock()
	defer sh.mutex.Unlock()

	// Send leave message to all clients
	for username, client := range sh.clients {
		leaveMsg := &protocol.LeaveMessage{
			Type:     protocol.LEAVE,
			Username: username,
		}
		client.Connection.WriteMessage(leaveMsg)
		client.Connection.Close()
	}

	// Clear clients
	sh.clients = make(map[string]*Client)

	// Close tracker
	if sh.tracker != nil {
		sh.tracker.Close()
	}

	log.Println("Server shutdown complete")
}
