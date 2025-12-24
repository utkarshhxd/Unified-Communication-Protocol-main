#!/bin/bash

echo "Building UCP Protocol..."

echo "Building server..."
cd server
go build -o ../ucp-server main.go
cd ..

echo "Building client..."
cd client
go build -o ../ucp-client main.go
cd ..

echo "Build complete!"
echo ""
echo "To run the server: ./ucp-server [port]"
echo "To run the client: ./ucp-client [host] [port]"
echo ""
echo "Example:"
echo "  ./ucp-server 8080"
echo "  ./ucp-client localhost 8080"
