package main

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"ucp/protocol"
	"ucp/recovery"
	"ucp/transport"
)

const (
	DefaultServerHost = "localhost"
	DefaultServerPort = "8080"
)

func main() {
	// Get server address from command line arguments or use default
	serverHost := DefaultServerHost
	serverPort := DefaultServerPort

	if len(os.Args) > 1 {
		serverHost = os.Args[1]
	}
	if len(os.Args) > 2 {
		serverPort = os.Args[2]
	}

	serverAddr := serverHost + ":" + serverPort

	// Create and start the client
	client := NewClient(serverAddr)
	if err := client.Start(); err != nil {
		log.Fatalf("Failed to start client: %v", err)
	}
}

// Client represents a UCP client
type Client struct {
	serverAddr    string
	conn          *transport.Connection
	username      string
	chunkTracker  *recovery.ChunkTracker
	running       bool
	mu            sync.RWMutex
	fileReceivers map[string]*FileReceiver
}

// FileReceiver handles receiving a file
type FileReceiver struct {
	filename    string
	fileSize    int64
	totalChunks int
	chunks      map[int][]byte
	mu          sync.Mutex
}

// NewClient creates a new client instance
func NewClient(serverAddr string) *Client {
	return &Client{
		serverAddr:    serverAddr,
		chunkTracker:  recovery.NewChunkTracker(),
		fileReceivers: make(map[string]*FileReceiver),
	}
}

// Start starts the client
func (c *Client) Start() error {
	// Connect to the server
	conn, err := net.Dial("tcp", c.serverAddr)
	if err != nil {
		return fmt.Errorf("failed to connect to server %s: %v", c.serverAddr, err)
	}

	c.conn = transport.NewConnection(conn)
	c.running = true

	log.Printf("Connected to server %s", c.serverAddr)

	// Get username from user
	if err := c.getUsername(); err != nil {
		return fmt.Errorf("failed to get username: %v", err)
	}

	// Send join message
	if err := c.join(); err != nil {
		return fmt.Errorf("failed to join: %v", err)
	}

	// Start receiving messages in a goroutine
	go c.receiveMessages()

	// Start input handling in the main goroutine
	c.handleInput()

	return nil
}

// getUsername gets the username from the user
func (c *Client) getUsername() error {
	fmt.Print("Enter your username: ")
	reader := bufio.NewReader(os.Stdin)
	username, err := reader.ReadString('\n')
	if err != nil {
		return err
	}

	c.username = strings.TrimSpace(username)
	if c.username == "" {
		return fmt.Errorf("username cannot be empty")
	}

	return nil
}

// join sends a join message to the server
func (c *Client) join() error {
	joinMsg := &protocol.JoinMessage{
		Type:     protocol.JOIN,
		Username: c.username,
	}

	if err := c.conn.WriteMessage(joinMsg); err != nil {
		return fmt.Errorf("failed to send join message: %v", err)
	}

	// Wait for ACK
	ack, err := c.conn.ReadACK()
	if err != nil {
		return fmt.Errorf("failed to read join ACK: %v", err)
	}

	log.Printf("Joined server successfully (ACK ID: %d)", ack.ID)
	return nil
}

// receiveMessages handles incoming messages from the server
func (c *Client) receiveMessages() {
	for c.running {
		msg, err := c.conn.ReadMessage()
		if err != nil {
			if c.running {
				log.Printf("Failed to read message: %v", err)
			}
			break
		}

		c.handleMessage(msg)
	}
}

// handleMessage processes incoming messages
func (c *Client) handleMessage(msg interface{}) {
	switch m := msg.(type) {
	case *protocol.JoinMessage:
		fmt.Printf(">>> %s joined the chat\n", m.Username)

	case *protocol.LeaveMessage:
		fmt.Printf(">>> %s left the chat\n", m.Username)

	case *protocol.Message:
		if m.Type == protocol.MSG {
			fmt.Printf("[%s]: %s\n", m.Username, m.Content)
		} else if m.Type == protocol.PING {
			// Respond to ping with pong
			c.conn.SendPong()
		} else if m.Type == protocol.PONG {
			log.Printf("Received pong from server")
		}

	case *protocol.FileChunk:
		c.handleFileChunk(m)

	case *protocol.ACKMessage:
		log.Printf("Received ACK for message ID: %d", m.ID)

	default:
		log.Printf("Unknown message type: %T", msg)
	}
}

// handleFileChunk handles incoming file chunks
func (c *Client) handleFileChunk(chunk *protocol.FileChunk) {
	c.mu.Lock()
	defer c.mu.Unlock()

	filename := chunk.Filename
	username := chunk.Username

	// Get or create file receiver
	receiver, exists := c.fileReceivers[filename]
	if !exists {
		receiver = &FileReceiver{
			filename:    filename,
			fileSize:    chunk.FileSize,
			totalChunks: chunk.TotalChunks,
			chunks:      make(map[int][]byte),
		}
		c.fileReceivers[filename] = receiver
	}

	// Store the chunk
	receiver.mu.Lock()
	receiver.chunks[chunk.ChunkNum] = chunk.Data
	receiver.mu.Unlock()

	fmt.Printf(">>> Received file chunk %d/%d for %s from %s\n",
		chunk.ChunkNum+1, chunk.TotalChunks, filename, username)

	// Check if file is complete
	if len(receiver.chunks) == receiver.totalChunks {
		c.saveFile(receiver)
		delete(c.fileReceivers, filename)
	}
}

// saveFile saves a complete file
func (c *Client) saveFile(receiver *FileReceiver) {
	// Create downloads directory if it doesn't exist
	downloadsDir := "downloads"
	if err := os.MkdirAll(downloadsDir, 0755); err != nil {
		log.Printf("Failed to create downloads directory: %v", err)
		return
	}

	// Create the file
	filePath := filepath.Join(downloadsDir, receiver.filename)
	file, err := os.Create(filePath)
	if err != nil {
		log.Printf("Failed to create file %s: %v", filePath, err)
		return
	}
	defer file.Close()

	// Write chunks in order
	for i := 0; i < receiver.totalChunks; i++ {
		chunkData, exists := receiver.chunks[i]
		if !exists {
			log.Printf("Missing chunk %d for file %s", i, receiver.filename)
			return
		}

		if _, err := file.Write(chunkData); err != nil {
			log.Printf("Failed to write chunk %d for file %s: %v", i, receiver.filename, err)
			return
		}
	}

	fmt.Printf(">>> File %s saved successfully (%d bytes)\n", receiver.filename, receiver.fileSize)
}

// handleInput handles user input
func (c *Client) handleInput() {
	reader := bufio.NewReader(os.Stdin)

	fmt.Println("UCP Client started. Type '/help' for commands.")
	fmt.Println("Type your message and press Enter to send.")

	for c.running {
		fmt.Print("> ")
		input, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				break
			}
			log.Printf("Failed to read input: %v", err)
			continue
		}

		input = strings.TrimSpace(input)
		if input == "" {
			continue
		}

		// Handle commands
		if strings.HasPrefix(input, "/") {
			if err := c.handleCommand(input); err != nil {
				fmt.Printf("Error: %v\n", err)
			}
		} else {
			// Send as chat message
			if err := c.sendMessage(input); err != nil {
				fmt.Printf("Error sending message: %v\n", err)
			}
		}
	}
}

// handleCommand handles client commands
func (c *Client) handleCommand(cmd string) error {
	parts := strings.Fields(cmd)
	if len(parts) == 0 {
		return fmt.Errorf("empty command")
	}

	command := parts[0]

	switch command {
	case "/help":
		c.showHelp()

	case "/quit", "/exit":
		c.quit()

	case "/file":
		if len(parts) < 2 {
			return fmt.Errorf("usage: /file <filename>")
		}
		return c.sendFile(parts[1])

	case "/status":
		c.showStatus()

	case "/clients":
		c.showClients()

	case "/files":
		c.showFiles()

	case "/ping":
		return c.ping()

	default:
		return fmt.Errorf("unknown command: %s. Type /help for available commands", command)
	}

	return nil
}

// showHelp shows available commands
func (c *Client) showHelp() {
	fmt.Println("Available commands:")
	fmt.Println("  /help          - Show this help message")
	fmt.Println("  /quit, /exit   - Quit the client")
	fmt.Println("  /file <path>   - Send a file")
	fmt.Println("  /status        - Show client status")
	fmt.Println("  /clients       - Show connected clients")
	fmt.Println("  /files         - Show tracked files")
	fmt.Println("  /ping          - Ping the server")
	fmt.Println("  <message>      - Send a chat message")
}

// sendMessage sends a chat message
func (c *Client) sendMessage(content string) error {
	msg := &protocol.Message{
		Type:     protocol.MSG,
		Username: c.username,
		Content:  content,
	}

	return c.conn.WriteMessage(msg)
}

// sendFile sends a file to the server
func (c *Client) sendFile(filename string) error {
	// Check if file exists
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		return fmt.Errorf("file %s does not exist", filename)
	}

	// Read file
	data, err := os.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("failed to read file %s: %v", filename, err)
	}

	// Split file into chunks
	chunks, err := protocol.SplitFileIntoChunks(data, c.username, filepath.Base(filename))
	if err != nil {
		return fmt.Errorf("failed to split file into chunks: %v", err)
	}

	fmt.Printf("Sending file %s (%d bytes, %d chunks)...\n", filename, len(data), len(chunks))

	// Send each chunk
	for i, chunk := range chunks {
		if err := c.conn.WriteMessage(chunk); err != nil {
			return fmt.Errorf("failed to send chunk %d: %v", i, err)
		}

		fmt.Printf("Sent chunk %d/%d\n", i+1, len(chunks))
	}

	fmt.Printf("File %s sent successfully\n", filename)
	return nil
}

// quit quits the client
func (c *Client) quit() {
	c.running = false

	// Send leave message
	leaveMsg := &protocol.LeaveMessage{
		Type:     protocol.LEAVE,
		Username: c.username,
	}
	c.conn.WriteMessage(leaveMsg)

	// Close connection
	c.conn.Close()

	fmt.Println("Goodbye!")
	os.Exit(0)
}

// showStatus shows client status
func (c *Client) showStatus() {
	fmt.Printf("Client Status:\n")
	fmt.Printf("  Username: %s\n", c.username)
	fmt.Printf("  Server: %s\n", c.serverAddr)
	fmt.Printf("  Connected: %t\n", c.running)
	fmt.Printf("  Active file transfers: %d\n", len(c.fileReceivers))
}

// showClients shows connected clients (placeholder)
func (c *Client) showClients() {
	fmt.Println("Connected clients: (This feature requires server support)")
}

// showFiles shows tracked files
func (c *Client) showFiles() {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if len(c.fileReceivers) == 0 {
		fmt.Println("No active file transfers")
		return
	}

	fmt.Println("Active file transfers:")
	for filename, receiver := range c.fileReceivers {
		receiver.mu.Lock()
		receivedChunks := len(receiver.chunks)
		receiver.mu.Unlock()

		fmt.Printf("  %s: %d/%d chunks (%.1f%%)\n",
			filename, receivedChunks, receiver.totalChunks,
			float64(receivedChunks)/float64(receiver.totalChunks)*100)
	}
}

// ping pings the server
func (c *Client) ping() error {
	return c.conn.SendPing()
}

// Stop stops the client
func (c *Client) Stop() {
	c.running = false
	if c.conn != nil {
		c.conn.Close()
	}
}

// IsRunning returns whether the client is running
func (c *Client) IsRunning() bool {
	return c.running
}

// GetUsername returns the client's username
func (c *Client) GetUsername() string {
	return c.username
}

// GetServerAddr returns the server address
func (c *Client) GetServerAddr() string {
	return c.serverAddr
}
