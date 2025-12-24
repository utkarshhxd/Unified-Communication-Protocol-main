@echo off
echo Building UCP Protocol...

echo Building server...
cd server
go build -o ../ucp-server.exe main.go
cd ..

echo Building client...
cd client
go build -o ../ucp-client.exe main.go
cd ..

echo Build complete!
echo.
echo To run the server: ucp-server.exe [port]
echo To run the client: ucp-client.exe [host] [port]
echo.
echo Example:
echo   ucp-server.exe 8080
echo   ucp-client.exe localhost 8080
