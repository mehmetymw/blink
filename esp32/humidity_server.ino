// Optional ESP32 Humidity Endpoint for Blink Reminder
// Exposes GET /humidity -> {"humidity": 40.2, "temp": 23.1}
// Libraries: WiFi, WebServer (built into ESP32 Arduino core), DHT sensor library

#include <WiFi.h>
#include <WebServer.h>
#include <DHT.h>

const char* WIFI_SSID = "YOUR_WIFI_SSID";
const char* WIFI_PASS = "YOUR_WIFI_PASSWORD";

#define DHTPIN 4
#define DHTTYPE DHT22

DHT dht(DHTPIN, DHTTYPE);
WebServer server(80);

void handleHumidity() {
  float h = dht.readHumidity();
  float t = dht.readTemperature();

  if (isnan(h)) {
    server.send(503, "application/json", "{\"error\":\"sensor read failed\"}");
    return;
  }

  String json = "{\"humidity\":" + String(h, 1);
  if (!isnan(t)) {
    json += ",\"temp\":" + String(t, 1);
  }
  json += "}";

  server.send(200, "application/json", json);
}

void setup() {
  Serial.begin(115200);
  dht.begin();

  WiFi.begin(WIFI_SSID, WIFI_PASS);
  while (WiFi.status() != WL_CONNECTED) {
    delay(500);
    Serial.print(".");
  }
  Serial.println("\nESP32 IP: " + WiFi.localIP().toString());

  server.on("/humidity", HTTP_GET, handleHumidity);
  server.begin();
}

void loop() {
  server.handleClient();
}
