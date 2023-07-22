BIN_DIR=./cmd/fshub
BINARY_NAME=fshub
TEST_SERVER=192.168.1.102
UID=pi
DIR=/home/pi/bin

# TEST_SERVER=192.168.1.124
# UID=netfilter
# DIR=/home/netfilter/bin
 
all: test deploy
 
build:
	(cd ${BIN_DIR}; env GOOS=linux GOARCH=arm go build -o ${BINARY_NAME} *.go)
 
test:
	go test -v ./...
 
deploy:	build
	ssh ${UID}@${TEST_SERVER}  'sudo -S systemctl stop ${BINARY_NAME}'
	scp ${BIN_DIR}/${BINARY_NAME} ${UID}@${TEST_SERVER}:${DIR}/${BINARY_NAME}
	ssh ${UID}@${TEST_SERVER}  'sudo -S systemctl restart ${BINARY_NAME}'
 
clean:
	go clean
	rm ${BINARY_NAME}