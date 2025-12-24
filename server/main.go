package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"ucp/handlers"
	"ucp/recovery"
	"ucp/transport"
)

const (
	DefaultPort = "8080"
)

func main() {
	// Get port from command line argument or use default
	port := DefaultPort
	if len(os.Args) > 1 {
		port = os.Args[1]
	}

	// Start the server
	server := NewServer(port)
	if err := server.Start(); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}

	// Wait for shutdown signal
	server.WaitForShutdown()
}

// Server represents the UCP server
type Server struct {
	port     string
	listener net.Listener
	handlers *handlers.ServerHandlers
	running  bool
}

// NewServer creates a new server instance
func NewServer(port string) *Server {
	return &Server{
		port:     port,
		handlers: handlers.NewServerHandlers(),
		running:  false,
	}
}

// Start starts the server
func (s *Server) Start() error {
	// Start listening on all network interfaces (0.0.0.0)
	// This allows access from other devices on the network
	listener, err := net.Listen("tcp", "0.0.0.0:"+s.port)
	if err != nil {
		return fmt.Errorf("failed to listen on port %s: %v", s.port, err)
	}

	s.listener = listener
	s.running = true

	// Get and display server IP addresses
	ipAddresses := s.getLocalIPs()
	
	log.Printf("========================================")
	log.Printf("UCP Server started successfully!")
	log.Printf("Port: %s", s.port)
	log.Printf("Network Access: Enabled (listening on all interfaces)")
	log.Printf("========================================")
	log.Printf("Server IP Addresses:")
	for _, ip := range ipAddresses {
		log.Printf("  - %s:%s", ip, s.port)
	}
	log.Printf("========================================")
	log.Printf("Clients can connect using any of the above IPs")
	log.Printf("Waiting for connections...")
	log.Printf("========================================")

	// Accept connections in a goroutine
	go s.acceptConnections()

	return nil
}

// getLocalIPs returns all local IP addresses
func (s *Server) getLocalIPs() []string {
	var ips []string
	
	// Add localhost
	ips = append(ips, "localhost")
	ips = append(ips, "127.0.0.1")
	
	// Get all network interfaces
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		log.Printf("Warning: Failed to get network interfaces: %v", err)
		return ips
	}
	
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if ok && !ipNet.IP.IsLoopback() && ipNet.IP.To4() != nil {
			ips = append(ips, ipNet.IP.String())
		}
	}
	
	return ips
}

// acceptConnections accepts incoming connections
func (s *Server) acceptConnections() {
	for s.running {
		conn, err := s.listener.Accept()
		if err != nil {
			if s.running {
				log.Printf("Failed to accept connection: %v", err)
			}
			continue
		}

		// Handle each connection in a separate goroutine
		go s.handleConnection(conn)
	}
}

// handleConnection handles a client connection
func (s *Server) handleConnection(conn net.Conn) {
	defer conn.Close()

	// Create a transport connection wrapper
	transportConn := transport.NewConnection(conn)
	
	clientIP := conn.RemoteAddr().String()
	log.Printf("New connection from %s", clientIP)
	
	// Track connection
	if s.handlers.GetTracker() != nil {
		s.handlers.GetTracker().LogConnection(clientIP, true)
	}

	// Handle messages from this connection
	for s.running {
		// Read a message from the connection
		msg, err := transportConn.ReadMessage()
		if err != nil {
			if s.running {
				log.Printf("Failed to read message from %s: %v", clientIP, err)
				if s.handlers.GetTracker() != nil {
					s.handlers.GetTracker().LogError(clientIP, err.Error())
				}
			}
			break
		}

		// Handle the message
		if err := s.handlers.HandleMessageDispatch(transportConn, msg); err != nil {
			log.Printf("Failed to handle message from %s: %v", clientIP, err)
			if s.handlers.GetTracker() != nil {
				s.handlers.GetTracker().LogError(clientIP, err.Error())
			}
			// Continue processing other messages
		}
	}

	log.Printf("Connection from %s closed", clientIP)
	
	// Track disconnection
	if s.handlers.GetTracker() != nil {
		s.handlers.GetTracker().LogConnection(clientIP, false)
	}
}

// Stop stops the server
func (s *Server) Stop() error {
	if !s.running {
		return nil
	}

	s.running = false

	// Close the listener
	if s.listener != nil {
		if err := s.listener.Close(); err != nil {
			return fmt.Errorf("failed to close listener: %v", err)
		}
	}

	// Shutdown handlers
	s.handlers.Shutdown()

	log.Println("Server stopped")
	return nil
}

// WaitForShutdown waits for a shutdown signal
func (s *Server) WaitForShutdown() {
	// Create a channel to receive OS signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Wait for a signal
	sig := <-sigChan
	log.Printf("Received signal: %v", sig)

	// Stop the server
	if err := s.Stop(); err != nil {
		log.Printf("Error stopping server: %v", err)
	}
}

// GetStatus returns the current server status
func (s *Server) GetStatus() map[string]interface{} {
	return map[string]interface{}{
		"running":      s.running,
		"port":         s.port,
		"client_count": s.handlers.GetClientCount(),
		"clients":      s.handlers.GetClients(),
		"files":        s.handlers.ListFiles(),
	}
}

// GetClientCount returns the number of connected clients
func (s *Server) GetClientCount() int {
	return s.handlers.GetClientCount()
}

// GetClients returns a list of connected client usernames
func (s *Server) GetClients() []string {
	return s.handlers.GetClients()
}

// GetFileInfo returns information about a file transfer
func (s *Server) GetFileInfo(filename string) (recovery.FileInfo, error) {
	return s.handlers.GetFileInfo(filename)
}

// ListFiles returns a list of all tracked files
func (s *Server) ListFiles() []string {
	return s.handlers.ListFiles()
}

// IsRunning returns whether the server is running
func (s *Server) IsRunning() bool {
	return s.running
}

// GetPort returns the server port
func (s *Server) GetPort() string {
	return s.port
}

// GetHandlers returns the server handlers
func (s *Server) GetHandlers() *handlers.ServerHandlers {
	return s.handlers
}

// SetPort sets the server port (only if not running)
func (s *Server) SetPort(port string) error {
	if s.running {
		return fmt.Errorf("cannot change port while server is running")
	}
	s.port = port
	return nil
}

// Restart restarts the server
func (s *Server) Restart() error {
	if s.running {
		if err := s.Stop(); err != nil {
			return fmt.Errorf("failed to stop server: %v", err)
		}
	}

	return s.Start()
}

// GetServerInfo returns detailed server information
func (s *Server) GetServerInfo() map[string]interface{} {
	status := s.GetStatus()

	// Add additional information
	status["server_info"] = map[string]interface{}{
		"version":     "UCP/1.0",
		"protocol":    "TCP",
		"chunk_size":  65536, // 64KB
		"max_clients": 1000,  // Configurable limit
	}

	return status
}

// LogStatus logs the current server status
func (s *Server) LogStatus() {
	status := s.GetStatus()
	log.Printf("Server Status: %+v", status)
}

// LogClients logs information about connected clients
func (s *Server) LogClients() {
	clients := s.GetClients()
	log.Printf("Connected clients (%d): %v", len(clients), clients)
}

// LogFiles logs information about tracked files
func (s *Server) LogFiles() {
	files := s.ListFiles()
	log.Printf("Tracked files (%d): %v", len(files), files)

	for _, filename := range files {
		fileInfo, err := s.GetFileInfo(filename)
		if err != nil {
			log.Printf("  %s: Error getting info: %v", filename, err)
		} else {
			log.Printf("  %s: %s (%d/%d chunks, %.1f%%)",
				filename, fileInfo.Username, fileInfo.ReceivedChunks,
				fileInfo.TotalChunks, float64(fileInfo.ReceivedChunks)/float64(fileInfo.TotalChunks)*100)
		}
	}
}
