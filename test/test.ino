#include <SoftwareSerial.h>

SoftwareSerial hm10(10, 11);

void setup() {
  Serial.begin(9600);
  hm10.begin(9600);
  Serial.println("HM-10 AT Command Mode");
  Serial.println("Enter AT commands:");
}

void loop() {
  if (hm10.available()) {
    Serial.write(hm10.read());
  }
  if (Serial.available()) {
    hm10.write(Serial.read());
  }
}