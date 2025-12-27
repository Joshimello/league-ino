package main

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg" // Support JPEG
	_ "image/png"  // Support PNG
	"os"
)

// LoadAndConvertImage loads an image file and converts it to 48x48 binary using simple threshold
func LoadAndConvertImage(filename string, threshold uint8) ([48][48]bool, error) {
	var result [48][48]bool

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

	fmt.Printf("Loaded image: %dx%d, converting to 48x48...\n", width, height)

	// Step 1: Downscale to 48x48 with averaging
	grayscale := DownscaleWithAveraging(img, bounds, 48, 48)
	fmt.Printf("Step 1: Downscaled with averaging\n")

	// Step 2: Apply binary threshold (no dithering)
	result = BinaryThreshold(grayscale, threshold)
	fmt.Printf("Step 2: Applied binary threshold (threshold: %d)\n", threshold)

	return result, nil
}

// DownscaleWithAveraging downscales an image using pixel averaging for better quality
func DownscaleWithAveraging(img image.Image, bounds image.Rectangle, targetWidth, targetHeight int) [][]uint8 {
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

// BinaryThreshold applies simple threshold conversion (no dithering) - pure binary mode
func BinaryThreshold(grayscale [][]uint8, threshold uint8) [48][48]bool {
	var result [48][48]bool

	for y := 0; y < 48; y++ {
		for x := 0; x < 48; x++ {
			// Simple threshold: >= threshold = white (true), < threshold = black (false)
			result[y][x] = grayscale[y][x] >= threshold
		}
	}

	return result
}

// GrayscaleToImage converts a grayscale array to an image.Image for saving
func GrayscaleToImage(grayscale [][]uint8) image.Image {
	height := len(grayscale)
	width := len(grayscale[0])

	img := image.NewGray(image.Rect(0, 0, width, height))

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.Gray{Y: grayscale[y][x]})
		}
	}

	return img
}

// BinaryToImage converts a binary array to an image.Image for saving
func BinaryToImage(binary [48][48]bool) image.Image {
	img := image.NewGray(image.Rect(0, 0, 48, 48))

	for y := 0; y < 48; y++ {
		for x := 0; x < 48; x++ {
			if binary[y][x] {
				img.Set(x, y, color.Gray{Y: 255}) // White
			} else {
				img.Set(x, y, color.Gray{Y: 0}) // Black
			}
		}
	}

	return img
}
