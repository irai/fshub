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
	"time"
)

const panelName = "TestPanel"
const panelProtocol = "serial-1.0.1"
const panelVersion = "1.0.0"
const ON = "0"
const OFF = "1"
const VoidChecksum = "0"

type connection struct {
	conn    net.Conn
	reader  *bufio.Reader
	closing bool
}

func NewConnection() *connection {
	conn := &connection{}
	go func(conn *connection) {
		for {
			if conn.closing {
				return
			}
			c, err := net.Dial("tcp", ":8080")
			if err != nil {
				slog.Info("Error connecting to fshub..", slog.String("err", err.Error()))
				time.Sleep(time.Second * 10)
				continue
			}

			slog.Info("Connected to fshub..")
			if conn.conn != nil {
				conn.conn.Close()
			}
			conn.conn = c
			conn.reader = bufio.NewReader(c)
			if err := conn.processMsg(); err != nil && !conn.closing {
				slog.Error("Error processing message", slog.String("err", err.Error()))
			}
			conn.conn.Close()
			conn.conn = nil
			conn.reader = nil
			if conn.closing {
				return
			}
			time.Sleep(time.Second * 10)
		}
	}(conn)
	time.Sleep(time.Second * 1)
	return conn
}

func (h *connection) ReadMsg() (fields []string, err error) {
	msg, err := h.reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	reader := csv.NewReader(strings.NewReader(msg))
	return reader.Read()
}

func (h *connection) WriteMsg(msg []string) error {
	if len(msg) == 0 || h.conn == nil {
		return nil
	}
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	writer.UseCRLF = false
	// msg = append(msg, VoidChecksum)

	if err := writer.Write(msg); err != nil {
		return err
	}
	writer.Flush()
	_, err := h.conn.Write(buffer.Bytes())
	return err
}

func (h *connection) Close() {
	h.closing = true
	h.conn.Close()
}

func (h *connection) processMsg() error {
	for {
		fields, err := h.ReadMsg()
		if err != nil {
			return err
		}
		switch fields[0] {
		case "panel":
			h.WriteMsg([]string{"panel", panelName, panelProtocol, panelVersion, "0"})
			h.WriteMsg([]string{"notification", "CORE_INSTRUMENTS"})
			h.WriteMsg([]string{"notification", "RADIO"})

		case "notification":
			slog.Info("Notification", slog.Any("msg", fields))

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

	conn := NewConnection()

	fmt.Println("Enter a valid msg :")
	// fmt.Println("  switch,<pin>,<value>")
	// fmt.Println("  pot,<pin>,<value>")
	// fmt.Println("  rotary,<pin>,<value>")
	fmt.Println("  set,<variable>,<value>")
	fmt.Println("  inc,<variable>,<value>")
	fmt.Println("  set_n,<variable>,<index>,<value>")
	fmt.Println("0. Exit")
	for {
		choice := getUserInput("Enter your choice: ")

		if choice == "0" {
			os.Exit(0)
		}

		reader := csv.NewReader(strings.NewReader(choice))
		fields, _ := reader.Read()
		if err := conn.WriteMsg(fields); err != nil {
			slog.Error("Error writing to socket", slog.String("err", err.Error()))
		}
	}
}
