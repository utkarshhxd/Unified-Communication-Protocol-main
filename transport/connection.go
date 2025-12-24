package transport

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"time"
	"ucp/protocol"
)

// Connection wraps a TCP connection with UCP protocol handling
type Connection struct {
	conn   net.Conn
	reader *bufio.Reader
	writer *bufio.Writer
}

// NewConnection creates a new UCP connection wrapper
func NewConnection(conn net.Conn) *Connection {
	return &Connection{
		conn:   conn,
		reader: bufio.NewReader(conn),
		writer: bufio.NewWriter(conn),
	}
}

// ReadMessage reads and parses a UCP message from the connection
func (c *Connection) ReadMessage() (interface{}, error) {
	// Read the message header (first line)
	line, err := c.reader.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("failed to read message header: %v", err)
	}

	// Remove newline character
	if len(line) > 0 && line[len(line)-1] == '\n' {
		line = line[:len(line)-1]
	}

	// Parse the message
	msg, err := protocol.ParseMessage(line)
	if err != nil {
		return nil, fmt.Errorf("failed to parse message: %v", err)
	}

	// If it's a FILE message, we need to read the binary data
	if fileChunk, ok := msg.(*protocol.FileChunk); ok {
		// Read the file data
		data, err := c.readFileData()
		if err != nil {
			return nil, fmt.Errorf("failed to read file data: %v", err)
		}
		fileChunk.Data = data
	}

	return msg, nil
}

// WriteMessage serializes and sends a UCP message
func (c *Connection) WriteMessage(msg interface{}) error {
	// Serialize the message
	msgStr, err := protocol.SerializeMessage(msg)
	if err != nil {
		return fmt.Errorf("failed to serialize message: %v", err)
	}

	// Write the message header
	_, err = c.writer.WriteString(msgStr + "\n")
	if err != nil {
		return fmt.Errorf("failed to write message header: %v", err)
	}

	// If it's a FILE message, write the binary data
	if fileChunk, ok := msg.(*protocol.FileChunk); ok {
		err = c.writeFileData(fileChunk.Data)
		if err != nil {
			return fmt.Errorf("failed to write file data: %v", err)
		}
	}

	// Flush the writer to ensure data is sent
	return c.writer.Flush()
}

// readFileData reads binary file data from the connection
func (c *Connection) readFileData() ([]byte, error) {
	// Read the data length first (4 bytes)
	lengthBytes := make([]byte, 4)
	_, err := io.ReadFull(c.reader, lengthBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to read data length: %v", err)
	}

	// Convert bytes to length
	dataLength := binary.BigEndian.Uint32(lengthBytes)

	// Read the actual data
	data := make([]byte, dataLength)
	_, err = io.ReadFull(c.reader, data)
	if err != nil {
		return nil, fmt.Errorf("failed to read file data: %v", err)
	}

	return data, nil
}

// writeFileData writes binary file data to the connection
func (c *Connection) writeFileData(data []byte) error {
	// Write the data length first (4 bytes)
	lengthBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(lengthBytes, uint32(len(data)))

	_, err := c.writer.Write(lengthBytes)
	if err != nil {
		return fmt.Errorf("failed to write data length: %v", err)
	}

	// Write the actual data
	_, err = c.writer.Write(data)
	if err != nil {
		return fmt.Errorf("failed to write file data: %v", err)
	}

	return nil
}

// Close closes the connection
func (c *Connection) Close() error {
	return c.conn.Close()
}

// RemoteAddr returns the remote address of the connection
func (c *Connection) RemoteAddr() net.Addr {
	return c.conn.RemoteAddr()
}

// LocalAddr returns the local address of the connection
func (c *Connection) LocalAddr() net.Addr {
	return c.conn.LocalAddr()
}

// SetReadDeadline sets the read deadline
func (c *Connection) SetReadDeadline(deadline int64) error {
	return c.conn.SetReadDeadline(time.Unix(deadline, 0))
}

// SetWriteDeadline sets the write deadline
func (c *Connection) SetWriteDeadline(deadline int64) error {
	return c.conn.SetWriteDeadline(time.Unix(deadline, 0))
}

// IsConnected checks if the connection is still alive
func (c *Connection) IsConnected() bool {
	// Try to read a byte without consuming it
	_, err := c.reader.Peek(1)
	return err == nil
}

// SendACK sends an acknowledgment for a message
func (c *Connection) SendACK(messageID uint64) error {
	ackMsg := &protocol.ACKMessage{
		Type: protocol.ACK,
		ID:   messageID,
	}
	return c.WriteMessage(ackMsg)
}

// SendPing sends a ping message
func (c *Connection) SendPing() error {
	pingMsg := &protocol.Message{
		Type: protocol.PING,
	}
	return c.WriteMessage(pingMsg)
}

// SendPong sends a pong response
func (c *Connection) SendPong() error {
	pongMsg := &protocol.Message{
		Type: protocol.PONG,
	}
	return c.WriteMessage(pongMsg)
}

// SendJoin sends a join message
func (c *Connection) SendJoin(username string) error {
	joinMsg := &protocol.JoinMessage{
		Type:     protocol.JOIN,
		Username: username,
	}
	return c.WriteMessage(joinMsg)
}

// SendLeave sends a leave message
func (c *Connection) SendLeave(username string) error {
	leaveMsg := &protocol.LeaveMessage{
		Type:     protocol.LEAVE,
		Username: username,
	}
	return c.WriteMessage(leaveMsg)
}

// SendMessage sends a chat message
func (c *Connection) SendMessage(username, content string) error {
	msg := &protocol.Message{
		Type:     protocol.MSG,
		Username: username,
		Content:  content,
	}
	return c.WriteMessage(msg)
}

// SendFileChunk sends a file chunk
func (c *Connection) SendFileChunk(chunk *protocol.FileChunk) error {
	return c.WriteMessage(chunk)
}

// SendResume sends a resume request
func (c *Connection) SendResume(username, filename string, lastChunkID uint64) error {
	resumeMsg := &protocol.ResumeMessage{
		Type:        protocol.RESUME,
		Username:    username,
		Filename:    filename,
		LastChunkID: lastChunkID,
	}
	return c.WriteMessage(resumeMsg)
}

// ReadFileChunk reads a complete file chunk with data
func (c *Connection) ReadFileChunk() (*protocol.FileChunk, error) {
	msg, err := c.ReadMessage()
	if err != nil {
		return nil, err
	}

	chunk, ok := msg.(*protocol.FileChunk)
	if !ok {
		return nil, fmt.Errorf("expected file chunk message")
	}

	return chunk, nil
}

// ReadACK reads an acknowledgment message
func (c *Connection) ReadACK() (*protocol.ACKMessage, error) {
	msg, err := c.ReadMessage()
	if err != nil {
		return nil, err
	}

	ack, ok := msg.(*protocol.ACKMessage)
	if !ok {
		return nil, fmt.Errorf("expected ACK message")
	}

	return ack, nil
}

// ReadJoin reads a join message
func (c *Connection) ReadJoin() (*protocol.JoinMessage, error) {
	msg, err := c.ReadMessage()
	if err != nil {
		return nil, err
	}

	join, ok := msg.(*protocol.JoinMessage)
	if !ok {
		return nil, fmt.Errorf("expected join message")
	}

	return join, nil
}

// ReadLeave reads a leave message
func (c *Connection) ReadLeave() (*protocol.LeaveMessage, error) {
	msg, err := c.ReadMessage()
	if err != nil {
		return nil, err
	}

	leave, ok := msg.(*protocol.LeaveMessage)
	if !ok {
		return nil, fmt.Errorf("expected leave message")
	}

	return leave, nil
}

// ReadChatMessage reads a chat message
func (c *Connection) ReadChatMessage() (*protocol.Message, error) {
	msg, err := c.ReadMessage()
	if err != nil {
		return nil, err
	}

	chatMsg, ok := msg.(*protocol.Message)
	if !ok || chatMsg.Type != protocol.MSG {
		return nil, fmt.Errorf("expected chat message")
	}

	return chatMsg, nil
}

// ReadResume reads a resume message
func (c *Connection) ReadResume() (*protocol.ResumeMessage, error) {
	msg, err := c.ReadMessage()
	if err != nil {
		return nil, err
	}

	resume, ok := msg.(*protocol.ResumeMessage)
	if !ok {
		return nil, fmt.Errorf("expected resume message")
	}

	return resume, nil
}
