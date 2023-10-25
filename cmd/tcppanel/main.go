package main

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strings"
)

const panelName = "TestPanel"
const panelProtocol = "serial-1.0.1"
const panelVersion = "1.0.0"
const ON = "0"
const OFF = "1"
const VoidChecksum = "0"

func readMsg(conn net.Conn) (fields []string, err error) {
	r := bufio.NewReader(conn)
	msg, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	reader := csv.NewReader(strings.NewReader(msg))
	return reader.Read()
}

func writeMsg(conn net.Conn, msg []string) error {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	writer.UseCRLF = false

	if err := writer.Write(msg); err != nil {
		return err
	}
	writer.Flush()
	_, err := conn.Write(buffer.Bytes())
	return err
}

func processMsg(conn net.Conn) error {
	for {
		fields, err := readMsg(conn)
		if err != nil {
			return err
		}
		switch fields[0] {
		case "panel":
			writeMsg(conn, []string{"panel", panelName, panelProtocol, panelVersion, "0"})
		default:
			slog.Info("Unknown message", slog.String("msg", fields[0]))
		}
	}
}

func getUserInput(prompt string) string {
	fmt.Print(prompt)
	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')
	return strings.TrimSpace(input)
}

func main() {
	conn, err := net.Dial("tcp", ":8080")
	if err != nil {
		return
	}

	go processMsg(conn)

	fmt.Println("Enter a valid msg :")
	fmt.Println("  switch,<pin>,<value>")
	fmt.Println("  pot,<pin>,<value>")
	fmt.Println("  rotary,<pin>,<value>")
	fmt.Println("0. Exit")
	for {
		choice := getUserInput("Enter your choice: ")

		if choice == "0" {
			os.Exit(0)
		}

		// writeMsg(conn, []string{choice + "," + VoidChecksum})

		if _, err := conn.Write([]byte(choice + "," + VoidChecksum + "\n")); err != nil {
			slog.Error("Error writing to socket", slog.String("err", err.Error()))
			conn.Close()
			conn, err = net.Dial("tcp", ":8080")
		}
	}
}
