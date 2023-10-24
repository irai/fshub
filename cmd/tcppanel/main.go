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

	for {
		fmt.Println("Select an option:")
		fmt.Println("1. flaps full")
		fmt.Println("2. Option 2")
		fmt.Println("3. Option 3")
		fmt.Println("0. Exit")

		choice := getUserInput("Enter your choice: ")

		switch choice {
		case "1":
			fmt.Println("You selected Option 1.")
			writeMsg(conn, []string{"switch", "1", "0", "0"})
		case "2":
			fmt.Println("You selected Option 2.")
			writeMsg(conn, []string{"switch", "10", "1", "0"})
		case "0":
			fmt.Println("Exiting program.")
			os.Exit(0)
		default:
			fmt.Println("Invalid choice. Please select a valid option.")
		}
	}
}
