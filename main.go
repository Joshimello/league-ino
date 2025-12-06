package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"tinygo.org/x/bluetooth"
)

const (
	targetDeviceName = "uwuowo"
	// Nordic UART Service UUID (commonly used for serial communication over BLE)
	uartServiceUUID = "6e400001-b5a3-f393-e0a9-e50e24dcca9e"
	uartTxUUID      = "6e400002-b5a3-f393-e0a9-e50e24dcca9e" // TX characteristic (write to device)
	uartRxUUID      = "6e400003-b5a3-f393-e0a9-e50e24dcca9e" // RX characteristic (notifications from device)
)

var adapter = bluetooth.DefaultAdapter

func main() {
	fmt.Println("Initializing Bluetooth...")

	// Enable BLE interface
	must("enable BLE stack", adapter.Enable())

	fmt.Printf("Looking for device with name: %s\n", targetDeviceName)

	var targetDevice bluetooth.ScanResult
	var found bool

	// Start scanning for devices
	fmt.Println("Scanning for Bluetooth devices...")
	err := adapter.Scan(func(adapter *bluetooth.Adapter, result bluetooth.ScanResult) {
		fmt.Printf("Found device: %s (%s) RSSI:%d\n", result.Address.String(), result.LocalName(), result.RSSI)

		if result.LocalName() == targetDeviceName {
			fmt.Printf("Found target device: %s (%s)\n", result.Address.String(), result.LocalName())
			targetDevice = result
			found = true
			// Stop scanning
			adapter.StopScan()
		}
	})

	if err != nil {
		log.Fatal("Failed to start scan:", err)
	}

	// Wait for device to be found or timeout
	timeout := time.After(30 * time.Second)
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for !found {
		select {
		case <-timeout:
			log.Fatal("Device not found within 30 seconds")
		case <-ticker.C:
			// Keep waiting
		}
	}

	fmt.Printf("Connecting to device %s...\n", targetDeviceName)

	// Create a device object and connect
	device, err := adapter.Connect(targetDevice.Address, bluetooth.ConnectionParams{})
	if err != nil {
		log.Fatal("Failed to connect to device:", err)
	}
	defer device.Disconnect()

	fmt.Println("Connected! Discovering services...")

	// Discover services
	services, err := device.DiscoverServices(nil)
	if err != nil {
		log.Fatal("Failed to discover services:", err)
	}

	var uartService bluetooth.DeviceService
	var txChar, rxChar bluetooth.DeviceCharacteristic
	serviceFound := false

	// Look for UART service or any available service
	for _, service := range services {
		fmt.Printf("Found service: %s\n", service.UUID().String())

		// Check for Nordic UART Service
		if service.UUID().String() == uartServiceUUID {
			uartService = service
			serviceFound = true
			fmt.Println("Found Nordic UART Service!")
			break
		}
	}

	if !serviceFound {
		// Try to use the first available service if UART service not found
		if len(services) > 0 {
			uartService = services[0]
			fmt.Printf("UART Service not found, using first available service: %s\n", services[0].UUID().String())
		} else {
			log.Fatal("No services found on device")
		}
	}

	// Discover characteristics
	chars, err := uartService.DiscoverCharacteristics(nil)
	if err != nil {
		log.Fatal("Failed to discover characteristics:", err)
	}

	if len(chars) == 0 {
		log.Fatal("No characteristics found")
	}

	// Initialize flags to track if we found characteristics
	var txCharFound, rxCharFound bool

	// Find TX and RX characteristics
	for _, char := range chars {
		fmt.Printf("Found characteristic: %s\n", char.UUID().String())

		if char.UUID().String() == uartTxUUID {
			txChar = char
			txCharFound = true
			fmt.Println("Found TX characteristic (write)")
		} else if char.UUID().String() == uartRxUUID {
			rxChar = char
			rxCharFound = true
			fmt.Println("Found RX characteristic (notifications)")
		}
	}

	// If we didn't find specific UART characteristics, use the first available ones
	if !txCharFound && len(chars) > 0 {
		txChar = chars[0]
		txCharFound = true
		fmt.Printf("Using first characteristic for TX: %s\n", txChar.UUID().String())
	}

	if !rxCharFound && len(chars) > 1 {
		rxChar = chars[1]
		rxCharFound = true
		fmt.Printf("Using second characteristic for RX: %s\n", rxChar.UUID().String())
	} else if !rxCharFound && len(chars) == 1 {
		rxChar = txChar // Use same characteristic for both if only one available
		rxCharFound = true
	}

	fmt.Println("Connected to Arduino via Bluetooth. Type messages and press Enter.")
	fmt.Println("Press the button on the Arduino to see 'Hello World' here too.\n")

	// Enable notifications if RX characteristic supports it
	if rxCharFound {
		err = rxChar.EnableNotifications(func(buf []byte) {
			if len(buf) > 0 {
				message := strings.TrimSpace(string(buf))
				if message != "" {
					fmt.Printf("\n← Arduino: %s\n> ", message)
				}
			}
		})
		if err != nil {
			fmt.Printf("Warning: Could not enable notifications: %v\n", err)
			fmt.Println("You may need to manually read from the device")
		} else {
			fmt.Println("Notifications enabled for receiving data from Arduino")
		}
	}

	// Writer from stdin
	fmt.Print("> ")
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		text := scanner.Text()
		if text == "quit" || text == "exit" {
			break
		}
		if text != "" {
			msg := text + "\n"
			_, err := txChar.WriteWithoutResponse([]byte(msg))
			if err != nil {
				log.Printf("Write error: %v\n", err)
			}
			fmt.Print("> ")
		}
	}

	fmt.Println("Disconnecting...")
}

func must(action string, err error) {
	if err != nil {
		log.Fatalf("Failed to %s: %v", action, err)
	}
}
