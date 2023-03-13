BINARY_NAME=fshub
TEST_SERVER=192.168.1.116
UID=pi
DIR=/home/pi/bin
 
all: test deploy
 
build:
	env GOOS=linux GOARCH=arm go build -o ${BINARY_NAME} *.go
 
test:
	go test -v ./...
 
deploy:	build
	scp ${BINARY_NAME} ${UID}@${TEST_SERVER}:${DIR}/${BINARY_NAME}
	#ssh pi@${TEST_SERVER}  'sudo -S systemctl restart netfilter'
 
clean:
	go clean
	rm ${BINARY_NAME}