package main

import (
	"bufio"
	"fmt"
	"image"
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

// Display represents the Arduino display controller
type Display struct {
	txChar bluetooth.DeviceCharacteristic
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

	// Create display controller
	display := &Display{txChar: txChar}

	fmt.Println("Connected to Arduino via Bluetooth.")
	fmt.Println("Available commands:")
	fmt.Println("  text <row> <message>  - Set text for row 0-3")
	fmt.Println("  image <file>          - Load and send PNG/JPEG image (64x64)")
	fmt.Println("  quit/exit             - Exit program")
	fmt.Println()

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

	// Set initial display content
	display.SetTextRow(0, "Go Ready!")
	display.SetTextRow(1, "128x64 Disp")
	display.SetTextRow(2, "64x64 Imgs")
	display.SetTextRow(3, "Simple")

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

			imageData, err := loadAndConvertImage(filename, 128)
			if err != nil {
				fmt.Printf("Failed to load image: %v\n", err)
				break
			}

			err = display.SetImage(imageData)
			if err != nil {
				fmt.Printf("Failed to send image: %v\n", err)
				break
			}
			fmt.Printf("Successfully sent 64x64 image: %s\n", filename)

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

// SetImage sends a 64x64 black and white image to the Arduino row by row
func (d *Display) SetImage(imageData [64][64]bool) error {
	// First, send the start command
	_, err := d.txChar.WriteWithoutResponse([]byte("IMG_START\n"))
	if err != nil {
		return fmt.Errorf("failed to send image start command: %v", err)
	}

	// Wait for Arduino to be ready
	time.Sleep(100 * time.Millisecond)

	// Send image row by row (8 bytes per row for 64x64)
	for y := 0; y < 64; y++ {
		var rowData [8]byte

		// Pack 64 bits into 8 bytes for this row
		for x := 0; x < 64; x++ {
			byteIndex := x / 8
			bitPos := 7 - (x % 8)

			if imageData[y][x] {
				rowData[byteIndex] |= (1 << bitPos)
			}
		}

		// Send the 8 bytes for this row
		_, err := d.txChar.WriteWithoutResponse(rowData[:])
		if err != nil {
			return fmt.Errorf("failed to send image row %d: %v", y, err)
		}

		// Small delay between rows
		time.Sleep(5 * time.Millisecond)
	}

	fmt.Printf("Sent 64x64 image (%d rows)\n", 64)
	return nil
}

// loadAndConvertImage loads an image file and converts it to 64x64 binary using simple threshold
func loadAndConvertImage(filename string, threshold uint8) ([64][64]bool, error) {
	var result [64][64]bool

	// Open the image file
	file, err := os.Open(filename)
	if err != nil {
		return result, fmt.Errorf("failed to open image: %v", err)
	}
	defer file.Close()

	// Decode the image
	img, _, err := image.Decode(file)
	if err != nil {
		return result, fmt.Errorf("failed to decode image: %v", err)
	}

	// Get image bounds
	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	fmt.Printf("Loaded image: %dx%d, converting to 64x64...\n", width, height)

	// Step 1: Downscale to 64x64 with averaging
	grayscale := downscaleWithAveraging(img, bounds, 64, 64)
	fmt.Printf("Step 1: Downscaled with averaging\n")

	// Step 2: Apply binary threshold (no dithering)
	result = binaryThreshold(grayscale, threshold)
	fmt.Printf("Step 2: Applied binary threshold (threshold: %d)\n", threshold)

	return result, nil
}

// downscaleWithAveraging downscales an image using pixel averaging for better quality
func downscaleWithAveraging(img image.Image, bounds image.Rectangle, targetWidth, targetHeight int) [][]uint8 {
	result := make([][]uint8, targetHeight)
	for i := range result {
		result[i] = make([]uint8, targetWidth)
	}

	scaleX := float64(bounds.Dx()) / float64(targetWidth)
	scaleY := float64(bounds.Dy()) / float64(targetHeight)

	for y := 0; y < targetHeight; y++ {
		for x := 0; x < targetWidth; x++ {
			// Calculate source region to average
			srcX1 := int(float64(x) * scaleX)
			srcY1 := int(float64(y) * scaleY)
			srcX2 := int(float64(x+1) * scaleX)
			srcY2 := int(float64(y+1) * scaleY)

			// Ensure bounds
			if srcX2 >= bounds.Dx() {
				srcX2 = bounds.Dx() - 1
			}
			if srcY2 >= bounds.Dy() {
				srcY2 = bounds.Dy() - 1
			}

			// Average all pixels in the source region
			var totalR, totalG, totalB, totalA uint32
			var count uint32

			for srcY := srcY1; srcY <= srcY2; srcY++ {
				for srcX := srcX1; srcX <= srcX2; srcX++ {
					r, g, b, a := img.At(bounds.Min.X+srcX, bounds.Min.Y+srcY).RGBA()
					totalR += r >> 8
					totalG += g >> 8
					totalB += b >> 8
					totalA += a >> 8
					count++
				}
			}

			if count > 0 {
				avgR := uint8(totalR / count)
				avgG := uint8(totalG / count)
				avgB := uint8(totalB / count)
				avgA := uint8(totalA / count)

				// Calculate luminance
				brightness := uint8(0.299*float64(avgR) + 0.587*float64(avgG) + 0.114*float64(avgB))

				// Apply alpha
				if avgA < 255 {
					brightness = uint8(float64(brightness) * float64(avgA) / 255.0)
				}

				result[y][x] = brightness
			}
		}
	}

	return result
}

// binaryThreshold applies simple threshold conversion (no dithering) - pure binary mode
func binaryThreshold(grayscale [][]uint8, threshold uint8) [64][64]bool {
	var result [64][64]bool

	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			// Simple threshold: >= threshold = white (true), < threshold = black (false)
			result[y][x] = grayscale[y][x] >= threshold
		}
	}

	return result
}

func must(action string, err error) {
	if err != nil {
		log.Fatalf("Failed to %s: %v", action, err)
	}
}
