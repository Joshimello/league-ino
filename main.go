package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	_ "image/jpeg" // Support JPEG too
	_ "image/png"  // Support PNG
	"log"
	"os"
	"strconv"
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
var txChar bluetooth.DeviceCharacteristic

// BuildItem represents an item from build-path.json
type BuildItem struct {
	Image string `json:"image"`
	Name  string `json:"name"`
	Price int    `json:"price"`
}

// BuildPath holds the current build path state
type BuildPath struct {
	Items []BuildItem
	Index int
}

// Display represents the Arduino display controller
type Display struct {
	txChar    bluetooth.DeviceCharacteristic
	buildPath *BuildPath
}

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
	var rxChar bluetooth.DeviceCharacteristic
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

	// Load build path
	buildPath, err := loadBuildPath("build-path.json")
	if err != nil {
		log.Printf("Warning: Could not load build-path.json: %v", err)
		buildPath = &BuildPath{Items: []BuildItem{}, Index: 0}
	} else {
		fmt.Printf("Loaded %d items from build-path.json\n", len(buildPath.Items))
	}

	// Create display controller
	display := &Display{txChar: txChar, buildPath: buildPath}

	fmt.Println("Connected to Arduino via Bluetooth.")
	fmt.Println("Available commands:")
	fmt.Println("  text <row> <message>  - Set text for row 0-3")
	fmt.Println("  image <file>          - Load and send PNG/JPEG image (48x48)")
	fmt.Println("  quit/exit             - Exit program")
	fmt.Println()

	// Enable notifications if RX characteristic supports it
	if rxCharFound {
		err = rxChar.EnableNotifications(func(buf []byte) {
			if len(buf) > 0 {
				message := strings.TrimSpace(string(buf))
				if message != "" {
					fmt.Printf("\n← Arduino: %s\n> ", message)
					// Handle button press
					if message == "BUTTON" {
						display.NextItem()
					}
				}
			}
		})
		if err != nil {
			fmt.Printf("Warning: Could not enable notifications: %v\n", err)
			fmt.Println("You may need to manually read from the device")
		} else {
			fmt.Println("Notifications enabled for receiving data from Arduino")

			// Handle button presses for cycling through build path
			go func() {
				for {
					// Listen for button press notifications
					time.Sleep(100 * time.Millisecond)
				}
			}()
		}
	}

	// Set initial display content
	if len(buildPath.Items) > 0 {
		display.DisplayCurrentItem()
	} else {
		display.SetTextRow(0, "Go Ready!")
		display.SetTextRow(1, "128x64 Disp")
		display.SetTextRow(2, "64x64 Imgs")
		display.SetTextRow(3, "Simple")
	}

	// Command loop
	fmt.Print("> ")
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		text := scanner.Text()
		if text == "quit" || text == "exit" {
			break
		}

		parts := strings.SplitN(text, " ", 3)
		cmd := strings.ToLower(parts[0])

		switch cmd {
		case "text", "txt":
			if len(parts) < 3 {
				fmt.Println("Usage: text <row> <message>")
				break
			}
			row, err := strconv.Atoi(parts[1])
			if err != nil || row < 0 || row > 3 {
				fmt.Println("Row must be 0-3")
				break
			}
			display.SetTextRow(row, parts[2])
			fmt.Printf("Set row %d to: %s\n", row, parts[2])

		case "image", "img":
			if len(parts) < 2 {
				fmt.Println("Usage: image <filename>")
				fmt.Println("Example: image images/6676.png")
				break
			}
			filename := parts[1]

			imageData, err := LoadAndConvertImage(filename, 128)
			if err != nil {
				fmt.Printf("Failed to load image: %v\n", err)
				break
			}

			err = display.SetImage(imageData)
			if err != nil {
				fmt.Printf("Failed to send image: %v\n", err)
				break
			}
			fmt.Printf("Successfully sent 48x48 image: %s\n", filename)

		case "next", "n":
			display.NextItem()
			fmt.Printf("Showing item %d/%d\n", display.buildPath.Index+1, len(display.buildPath.Items))

		default:
			if text != "" {
				fmt.Printf("Unknown command: %s (type 'help' for commands)\n", text)
			}
		}

		fmt.Print("> ")
	}

	fmt.Println("Disconnecting...")
}

// SetTextRow sets the text for a specific row (0-3)
func (d *Display) SetTextRow(row int, text string) error {
	if row < 0 || row > 3 {
		return fmt.Errorf("row must be 0-3, got %d", row)
	}

	cmd := fmt.Sprintf("TXT%d:%s\n", row, text)
	_, err := d.txChar.WriteWithoutResponse([]byte(cmd))
	if err != nil {
		log.Printf("Failed to set text row %d: %v", row, err)
		return err
	}

	// Small delay to prevent overwhelming the Arduino
	time.Sleep(50 * time.Millisecond)
	return nil
}

// NextItem cycles to the next item in the build path
func (d *Display) NextItem() {
	if len(d.buildPath.Items) == 0 {
		return
	}

	d.buildPath.Index = (d.buildPath.Index + 1) % len(d.buildPath.Items)
	d.DisplayCurrentItem()
}

// DisplayCurrentItem shows the current build path item
func (d *Display) DisplayCurrentItem() {
	if len(d.buildPath.Items) == 0 {
		return
	}

	item := d.buildPath.Items[d.buildPath.Index]

	// Row 0: Index (0-based display as 1-based for user)
	d.SetTextRow(0, fmt.Sprintf("%d/%d", d.buildPath.Index+1, len(d.buildPath.Items)))

	// Row 1: Item name
	d.SetTextRow(1, item.Name)

	// Row 2: Item price
	d.SetTextRow(2, fmt.Sprintf("%d gold", item.Price))

	// Row 3: Clear
	d.SetTextRow(3, "")

	// Load and display image
	imageData, err := LoadAndConvertImage(item.Image, 128)
	if err != nil {
		log.Printf("Failed to load image %s: %v", item.Image, err)
		return
	}

	err = d.SetImage(imageData)
	if err != nil {
		log.Printf("Failed to send image: %v", err)
	}

	fmt.Printf("Displaying: %s (%d gold) [%d/%d]\n",
		item.Name, item.Price, d.buildPath.Index+1, len(d.buildPath.Items))
}

// loadBuildPath loads the build path from JSON file
func loadBuildPath(filename string) (*BuildPath, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var items []BuildItem
	decoder := json.NewDecoder(file)
	err = decoder.Decode(&items)
	if err != nil {
		return nil, err
	}

	return &BuildPath{
		Items: items,
		Index: 0,
	}, nil
}

// SetImage sends 48x48 black and white image to the Arduino in 4 chunks of 12 rows each
func (d *Display) SetImage(imageData [48][48]bool) error {
	// Send start command
	_, err := d.txChar.WriteWithoutResponse([]byte("IMG_START\n"))
	if err != nil {
		return fmt.Errorf("failed to send image start command: %v", err)
	}

	// Wait for Arduino to be ready
	time.Sleep(100 * time.Millisecond)

	// Send image in 4 chunks of 12 rows each
	const rowsPerChunk = 12
	const bytesPerRow = 6
	const chunkBytes = rowsPerChunk * bytesPerRow // 72 bytes per chunk
	const totalChunks = 4

	for chunk := 0; chunk < totalChunks; chunk++ {
		startRow := chunk * rowsPerChunk
		endRow := startRow + rowsPerChunk

		// Prepare chunk data (12 rows * 6 bytes = 72 bytes)
		chunkData := make([]byte, chunkBytes)

		for y := startRow; y < endRow; y++ {
			rowOffset := (y - startRow) * bytesPerRow

			// Pack 48 bits into 6 bytes for this row
			for x := 0; x < 48; x++ {
				byteIndex := x / 8
				bitPos := 7 - (x % 8)

				if imageData[y][x] {
					chunkData[rowOffset+byteIndex] |= (1 << bitPos)
				}
			}
		}

		// Send the chunk
		_, err := d.txChar.WriteWithoutResponse(chunkData)
		if err != nil {
			return fmt.Errorf("failed to send chunk %d: %v", chunk, err)
		}

		fmt.Printf("Sent chunk %d/%d (%d-%d rows, %d bytes)\n",
			chunk+1, totalChunks, startRow, endRow-1, chunkBytes)

		// Small delay between chunks
		time.Sleep(50 * time.Millisecond)
	}

	fmt.Printf("Successfully sent 48x48 image in %d chunks\n", totalChunks)
	return nil
}

func must(action string, err error) {
	if err != nil {
		log.Fatalf("Failed to %s: %v", action, err)
	}
}
