#include <Adafruit_GFX.h>
#include <Adafruit_SSD1306.h>
#include <SoftwareSerial.h>
#include <Wire.h>

// -----------------------------
// OLED Configuration (128x32)
// -----------------------------
#define SCREEN_WIDTH 128
#define SCREEN_HEIGHT 32
#define OLED_RESET -1
#define SCREEN_ADDRESS 0x3C

Adafruit_SSD1306 display(SCREEN_WIDTH, SCREEN_HEIGHT, &Wire, OLED_RESET);

// -----------------------------
// Bluetooth (HC-05/HC-06)
// -----------------------------
SoftwareSerial BT(10, 11); // RX=10, TX=11 (connect BT TX→10, BT RX→11)

// -----------------------------
// Button
// -----------------------------
const int buttonPin = 2;
bool lastButtonState = HIGH;

// -----------------------------
// Display buffer (4 lines for 128x32)
// -----------------------------
const int MAX_LINES = 4;
const int MAX_CHARS = 21; // 128px / 6px per char ≈ 21 chars per line
String lines[MAX_LINES] = {"", "", "", ""};

void setup() {
  Serial.begin(9600);
  BT.begin(9600);
  Serial.println("Starting BT Display...");

  pinMode(buttonPin, INPUT_PULLUP);

  // Initialize I2C and OLED
  Wire.begin();

  if (!display.begin(SSD1306_SWITCHCAPVCC, SCREEN_ADDRESS)) {
    Serial.println("OLED initialization failed!");
    // Try alternate address
    if (!display.begin(SSD1306_SWITCHCAPVCC, 0x3D)) {
      Serial.println("OLED failed at both addresses! Check wiring.");
      for (;;)
        ;
    }
  }

  Serial.println("OLED initialized successfully");

  // Initial display setup
  display.clearDisplay();
  display.setTextSize(1);
  display.setTextColor(SSD1306_WHITE);

  // Welcome message
  addLine("BT Display Ready");
  addLine("128x32 - 4 lines");
  addLine("Waiting...");
  updateDisplay();

  Serial.println("Setup complete");
}

void loop() {
  // --- Receive from Go app ---
  if (BT.available()) {
    String incoming = BT.readStringUntil('\n');
    incoming.trim();

    if (incoming.length() > 0) {
      Serial.print("Received: ");
      Serial.println(incoming);

      addLine(incoming);
      updateDisplay();

      // Send confirmation back to Go app
      BT.print("OK: ");
      BT.println(incoming);
    }
  }

  // --- Button Press ---
  bool btn = digitalRead(buttonPin);
  if (lastButtonState == HIGH && btn == LOW) {
    addLine("Hello World");
    updateDisplay();

    BT.println("BUTTON: Hello World");
    Serial.println("Button pressed");
    delay(300); // debounce
  }
  lastButtonState = btn;
}

// Add new line and shift old ones up (scrolling)
void addLine(String text) {
  // Shift all lines up
  for (int i = 0; i < MAX_LINES - 1; i++) {
    lines[i] = lines[i + 1];
  }

  // Add new line at bottom, truncate if too long
  lines[MAX_LINES - 1] = text.substring(0, MAX_CHARS);
}

// Update the entire display
void updateDisplay() {
  display.clearDisplay();
  display.setTextSize(1);
  display.setTextColor(SSD1306_WHITE);

  // Draw each line (8 pixels per line)
  for (int i = 0; i < MAX_LINES; i++) {
    if (lines[i].length() > 0) {
      display.setCursor(0, i * 8);
      display.println(lines[i]);
    }
  }

  display.display();
}
