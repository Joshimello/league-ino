#include <Adafruit_GFX.h>
#include <Adafruit_SSD1306.h>
#include <SoftwareSerial.h>
#include <Wire.h>

// OLED Configuration (128x64)
#define SCREEN_WIDTH 128
#define SCREEN_HEIGHT 64
#define OLED_RESET -1

Adafruit_SSD1306 display(SCREEN_WIDTH, SCREEN_HEIGHT, &Wire, OLED_RESET);

// Bluetooth
SoftwareSerial BT(10, 11);

// Button
const int buttonPin = 2;
bool lastButtonState = HIGH;

// Display Layout - 64x64 image at top-left, text unchanged
const int IMAGE_WIDTH = 64;
const int IMAGE_HEIGHT = 64;
const int TEXT_AREA_X = 68; // Keep text position unchanged
const int TEXT_ROW_HEIGHT = 13;
const int TEXT_ROW_GAP = 4;
const int MAX_TEXT_ROWS = 4;
const int MAX_TEXT_LENGTH = 10;

// Simple image streaming - 64x64 at top-left
bool hasImage = false;
bool streamingImage = false;
int imageRow = 0;
uint8_t rowBuffer[8]; // 64 bits = 8 bytes per row
int rowPos = 0;

// Text storage
char textRows[MAX_TEXT_ROWS][MAX_TEXT_LENGTH + 1];
char commandBuffer[32];
uint8_t commandPos = 0;

void setup() {
  Serial.begin(115200);
  delay(1000);
  Serial.println(F("128x64 Display"));

  pinMode(buttonPin, INPUT_PULLUP);

  // Initialize text
  strcpy(textRows[0], "");
  strcpy(textRows[1], "");
  strcpy(textRows[2], "");
  strcpy(textRows[3], "");

  Wire.begin();

  // Initialize display
  if (display.begin(SSD1306_SWITCHCAPVCC, 0x3C)) {
    Serial.println(F("OLED OK"));
  } else if (display.begin(SSD1306_SWITCHCAPVCC, 0x3D)) {
    Serial.println(F("OLED OK 0x3D"));
  } else {
    Serial.println(F("OLED FAIL"));
  }

  display.clearDisplay();
  display.setTextSize(1);
  display.setTextColor(SSD1306_WHITE);
  updateDisplay();

  BT.begin(115200);
  Serial.println(F("Ready"));
}

void loop() {
  // Handle Bluetooth
  if (BT.available()) {
    if (streamingImage) {
      // Receive row data (8 bytes per row for 64x64)
      while (BT.available() && rowPos < 8) {
        rowBuffer[rowPos] = BT.read();
        rowPos++;
      }

      if (rowPos >= 8) {
        // Draw this row (upscaled 2x)
        renderRow(imageRow, rowBuffer);
        imageRow++;
        rowPos = 0;

        if (imageRow >= 64) {
          // Image complete
          streamingImage = false;
          hasImage = true;
          display.display();
          BT.println(F("IMG_OK"));
          imageRow = 0;
        }
      }
    } else {
      // Text commands
      char c = BT.read();
      if (c == '\n' || c == '\r') {
        if (commandPos > 0) {
          commandBuffer[commandPos] = '\0';
          processCommand();
          commandPos = 0;
        }
      } else if (c >= 32 && c <= 126 && commandPos < 31) {
        commandBuffer[commandPos++] = c;
      }
    }
  }

  // Handle button
  bool btn = digitalRead(buttonPin);
  if (lastButtonState == HIGH && btn == LOW) {
    BT.println(F("BUTTON"));
    delay(300);
  }
  lastButtonState = btn;
}

void processCommand() {
  if (strncmp(commandBuffer, "TXT0:", 5) == 0) {
    strncpy(textRows[0], commandBuffer + 5, MAX_TEXT_LENGTH);
    textRows[0][MAX_TEXT_LENGTH] = '\0';
    updateDisplay();
    BT.println(F("TXT0_OK"));
  } else if (strncmp(commandBuffer, "TXT1:", 5) == 0) {
    strncpy(textRows[1], commandBuffer + 5, MAX_TEXT_LENGTH);
    textRows[1][MAX_TEXT_LENGTH] = '\0';
    updateDisplay();
    BT.println(F("TXT1_OK"));
  } else if (strncmp(commandBuffer, "TXT2:", 5) == 0) {
    strncpy(textRows[2], commandBuffer + 5, MAX_TEXT_LENGTH);
    textRows[2][MAX_TEXT_LENGTH] = '\0';
    updateDisplay();
    BT.println(F("TXT2_OK"));
  } else if (strncmp(commandBuffer, "TXT3:", 5) == 0) {
    strncpy(textRows[3], commandBuffer + 5, MAX_TEXT_LENGTH);
    textRows[3][MAX_TEXT_LENGTH] = '\0';
    updateDisplay();
    BT.println(F("TXT3_OK"));
  } else if (strcmp(commandBuffer, "IMG_START") == 0) {
    streamingImage = true;
    hasImage = false;
    imageRow = 0;
    rowPos = 0;
    display.fillRect(0, 0, IMAGE_WIDTH, IMAGE_HEIGHT, SSD1306_BLACK);
    BT.println(F("IMG_READY"));
  } else {
    BT.println(F("ERROR"));
  }
}

void updateDisplay() {
  display.clearDisplay();
  drawTextArea();
  display.display();
}

void renderRow(int row, uint8_t *data) {
  // Draw one row of 64x64 image at top-left corner
  for (int x = 0; x < 64; x++) {
    int byteIndex = x / 8;
    int bitPos = 7 - (x % 8);
    bool pixelOn = (data[byteIndex] >> bitPos) & 1;

    if (pixelOn) {
      display.drawPixel(x, row, SSD1306_WHITE);
    }
  }
}

void drawTextArea() {
  display.setTextSize(1);
  display.setTextColor(SSD1306_WHITE);

  for (int i = 0; i < MAX_TEXT_ROWS; i++) {
    int yPos = i * (TEXT_ROW_HEIGHT + TEXT_ROW_GAP);
    if (yPos + TEXT_ROW_HEIGHT <= SCREEN_HEIGHT) {
      display.setCursor(TEXT_AREA_X, yPos + 2);
      display.print(textRows[i]);
    }
  }
}
